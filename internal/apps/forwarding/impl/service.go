package impl

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/apps/forwarding/impl/normalize"
	emailnotifier "alert-forwarder/internal/apps/forwarding/impl/notifier/email"
	feishunotifier "alert-forwarder/internal/apps/forwarding/impl/notifier/feishu"
	"alert-forwarder/internal/apps/forwarding/impl/renderer"
	"alert-forwarder/internal/apps/inspection"
	inspectionimpl "alert-forwarder/internal/apps/inspection/impl"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/metrics"
	"alert-forwarder/internal/redact"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/storage"
)

type FeishuSender interface {
	Send(ctx context.Context, receiver config.ReceiverConfig, payload map[string]any) error
}

type EmailSender interface {
	Send(ctx context.Context, receiver config.ReceiverConfig, payload map[string]any) error
}

type Option func(*Service)

type Service struct {
	cfg              *config.Config
	logger           *logging.Logger
	metrics          *metrics.Registry
	feishu           FeishuSender
	email            EmailSender
	runtimeSettings  runtimecfg.Provider
	alertsRepo       *storage.AlertsRepo
	storageOpTimeout time.Duration
}

type alertConfigSelection struct {
	ID        string
	Name      string
	Enabled   bool
	IsDefault bool
	Profile   runtimecfg.RuntimeProfile
}

var errAllSelectedDeliveriesFailed = errors.New("all selected downstream deliveries failed")
var errNoEnabledReceiver = errors.New("未配置可用的通知接收器")

const defaultStorageOpTimeout = 3 * time.Second

func New(cfg *config.Config, opts ...Option) *Service {
	defaultRuntimeSettings := runtimecfg.DefaultRuntimeSettings(cfg)
	s := &Service{
		cfg:              cfg,
		logger:           logging.Default(),
		runtimeSettings:  runtimecfg.NewManager("", defaultRuntimeSettings),
		storageOpTimeout: defaultStorageOpTimeout,
	}

	var runtimeSettingsLoadErr error
	var alertHistoryInitErr error
	if cfg != nil {
		s.feishu = feishunotifier.NewClient(nil, parseTimeout(cfg.Providers.Feishu.Timeout), feishunotifier.TLSOptions{
			InsecureSkipVerify: cfg.Providers.Feishu.InsecureSkipVerify,
			CAFile:             cfg.Providers.Feishu.CAFile,
		})
		s.email = emailnotifier.NewClient(cfg.Providers.Email.SMTP, parseTimeout(cfg.Providers.Email.Timeout))
		s.runtimeSettings, runtimeSettingsLoadErr = newRuntimeSettingsProvider(cfg)
		s.alertsRepo, alertHistoryInitErr = newAlertsRepo(cfg)
	}

	for _, opt := range opts {
		opt(s)
	}

	if s.logger == nil {
		s.logger = logging.Default()
	}
	if s.feishu == nil {
		s.feishu = feishunotifier.NewClient(nil, parseTimeout(cfg.Providers.Feishu.Timeout), feishunotifier.TLSOptions{
			InsecureSkipVerify: cfg.Providers.Feishu.InsecureSkipVerify,
			CAFile:             cfg.Providers.Feishu.CAFile,
		})
	}
	if s.email == nil && cfg != nil {
		s.email = emailnotifier.NewClient(cfg.Providers.Email.SMTP, parseTimeout(cfg.Providers.Email.Timeout))
	}
	if s.runtimeSettings == nil {
		s.runtimeSettings = runtimecfg.NewManager("", defaultRuntimeSettings)
	}
	if s.storageOpTimeout <= 0 {
		s.storageOpTimeout = defaultStorageOpTimeout
	}
	if runtimeSettingsLoadErr != nil {
		s.logger.Warn("runtime settings load failed; using defaults", map[string]any{
			"sqlite_path": cfg.Storage.SQLitePath,
			"error":       runtimeSettingsLoadErr.Error(),
		})
	}
	if alertHistoryInitErr != nil {
		s.logger.Warn("alert history storage unavailable; continuing without persistence", map[string]any{
			"sqlite_path": cfg.Storage.SQLitePath,
			"error":       alertHistoryInitErr.Error(),
		})
	}

	return s
}

func WithLogger(logger *logging.Logger) Option {
	return func(s *Service) {
		s.logger = logger
	}
}

func WithMetrics(registry *metrics.Registry) Option {
	return func(s *Service) {
		s.metrics = registry
	}
}

func WithFeishuSender(sender FeishuSender) Option {
	return func(s *Service) {
		s.feishu = sender
	}
}

func WithEmailSender(sender EmailSender) Option {
	return func(s *Service) {
		s.email = sender
	}
}

func WithRuntimeSettingsProvider(provider runtimecfg.Provider) Option {
	return func(s *Service) {
		s.runtimeSettings = provider
	}
}

// RefreshRuntimeSettings 触发一次运行时配置快照刷新，供后续 Web 保存流程调用。
func (s *Service) RefreshRuntimeSettings(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("service is required")
	}

	reloader, ok := s.runtimeSettings.(runtimecfg.ReloadableProvider)
	if !ok {
		return fmt.Errorf("runtime settings provider does not support reload")
	}

	return reloader.Reload(ctx)
}

// UpdateRuntimeSettings 持久化新的运行时配置，并立即更新当前生效快照。
func (s *Service) UpdateRuntimeSettings(ctx context.Context, settings runtimecfg.RuntimeSettings) error {
	if s == nil {
		return fmt.Errorf("service is required")
	}

	if err := renderer.ValidateRuntimeTemplateSyntax(settings); err != nil {
		return err
	}
	if err := runtimecfg.ValidateNotificationSettings(settings); err != nil {
		return err
	}

	updater, ok := s.runtimeSettings.(runtimecfg.MutableProvider)
	if !ok {
		return fmt.Errorf("runtime settings provider does not support update")
	}

	if err := updater.Update(ctx, settings); err != nil {
		return err
	}

	return s.syncRetentionExpirations(ctx)
}

// CurrentRuntimeSettings 返回当前实时生效的运行时配置快照，供 Web 控制台渲染表单默认值。
func (s *Service) CurrentRuntimeSettings() runtimecfg.RuntimeSettings {
	return s.currentRuntimeSettings()
}

func (s *Service) GenerateInspectionReport(ctx context.Context, req inspection.GenerateRequest) (inspection.InspectionReport, error) {
	if s == nil || s.cfg == nil {
		return inspection.InspectionReport{}, fmt.Errorf("config is required")
	}

	collector := inspectionimpl.NewCollector(mergeConfigWithRuntimeSettings(s.cfg, s.currentRuntimeSettings()), s.logger)
	return collector.Collect(ctx, req)
}

func (s *Service) TestInspectionConnection(ctx context.Context, settings runtimecfg.RuntimeSettings, target string) (string, error) {
	if s == nil || s.cfg == nil {
		return "", fmt.Errorf("config is required")
	}

	collector := inspectionimpl.NewCollector(mergeConfigWithRuntimeSettings(s.cfg, settings), s.logger)
	return collector.TestConnection(ctx, target)
}

func (s *Service) ListNamespaces(ctx context.Context) ([]string, error) {
	if s == nil || s.cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	collector := inspectionimpl.NewCollector(mergeConfigWithRuntimeSettings(s.cfg, s.currentRuntimeSettings()), s.logger)
	return collector.ListNamespaces(ctx)
}

// SendTestMessage 使用当前运行时配置走真实渲染与发送链路，并记录测试发送审计。
func (s *Service) SendTestMessage(ctx context.Context, receiverName, title, content, level, status string) error {
	return s.SendTestMessageWithConfig(ctx, receiverName, title, content, level, status, runtimecfg.DefaultAlertConfigID)
}

func (s *Service) SendTestMessageWithConfig(ctx context.Context, receiverName, title, content, level, status, configID string) error {
	if s == nil || s.cfg == nil {
		return fmt.Errorf("config is required")
	}

	receiverID := strings.TrimSpace(receiverName)
	if receiverID == "" {
		return fmt.Errorf("receiver is required")
	}

	settings := s.currentRuntimeSettings()
	runtimeReceiver, ok := settings.FindNotificationReceiver(receiverID)
	if !ok {
		return fmt.Errorf("receiver %q not found", receiverID)
	}
	if err := validateReceiverEnabled(runtimeReceiver); err != nil {
		return err
	}
	receiver := runtimeReceiver.Config()
	receiverName = runtimeReceiver.Name

	effectiveSettings, _, _, err := resolveTestAlertConfig(settings, configID)
	if err != nil {
		return err
	}

	notification := s.buildTestNotification(title, content, level, status, receiverName, effectiveSettings)
	deliveryPayload, deliveryErr := s.deliver(ctx, receiver, notification, effectiveSettings)
	persistErr := s.persistTestMessage(receiverName, receiver, notification, deliveryPayload, deliveryErr)

	if deliveryErr != nil {
		if persistErr != nil {
			return fmt.Errorf("%w (persist test message: %v)", deliveryErr, persistErr)
		}
		return deliveryErr
	}
	if persistErr != nil {
		return fmt.Errorf("persist test message: %w", persistErr)
	}

	return nil
}

func (s *Service) Handle(ctx context.Context, payload model.AlertmanagerWebhook, rawQuery url.Values) (model.DeliveryResult, error) {
	if s == nil || s.cfg == nil {
		return model.DeliveryResult{}, fmt.Errorf("config is required")
	}

	requestID := currentRequestID(ctx)
	settings := s.currentRuntimeSettings()

	filteredPayload, filteredCount := filterWebhookByNamespaces(payload, settings.AlertFilters)
	if filteredCount > 0 {
		s.logger.Info("alerts filtered by namespace rule", map[string]any{
			"request_id":          requestID,
			"filtered_alerts":     filteredCount,
			"excluded_namespaces": settings.AlertFilters.ExcludedNamespaces,
		})
	}
	if len(filteredPayload.Alerts) == 0 {
		return model.DeliveryResult{
			Received:  0,
			Delivered: map[string]int{},
		}, nil
	}

	s.logLegacyQueryParams(ctx, rawQuery)
	if s.metrics != nil {
		s.metrics.ObserveAlerts(len(filteredPayload.Alerts))
	}

	notification, err := normalize.BuildNotification(s.cfg, filteredPayload)
	if err != nil {
		return model.DeliveryResult{}, fmt.Errorf("build notification: %w", err)
	}

	namespace := alertLabelValue(notification, filteredPayload, "namespace")
	selectedConfig, effectiveSettings := resolveAlertConfigSelection(settings, namespace)
	if !selectedConfig.Enabled {
		s.logger.Info("alerts skipped by disabled runtime profile", map[string]any{
			"request_id": requestID,
			"namespace":  namespace,
			"profile":    selectedConfig.Name,
		})

		_ = s.persistAlertEvent(requestID, notification, filteredPayload, selectedConfig)
		return model.DeliveryResult{
			Received:  len(filteredPayload.Alerts),
			Delivered: map[string]int{},
		}, nil
	}

	receivers := selectNotificationReceivers(settings, selectedConfig.Profile)
	result := model.DeliveryResult{
		Received:  len(filteredPayload.Alerts),
		Delivered: make(map[string]int),
	}

	alertEventID := s.persistAlertEvent(requestID, notification, filteredPayload, selectedConfig)
	attempted := 0
	failures := 0

	for _, runtimeReceiver := range receivers {
		receiverName := runtimeReceiver.Name
		receiver := runtimeReceiver.Config()
		attempted++

		deliveryPayload, err := s.deliver(ctx, receiver, notification, effectiveSettings)
		s.persistDeliveryAttempt(requestID, alertEventID, receiverName, receiver, deliveryPayload, err)
		if err != nil {
			failures++
			if s.metrics != nil {
				s.metrics.ObserveNotification(receiver.Type, receiverName, "failed")
			}
			s.logger.Error("notification delivery failed", map[string]any{
				"request_id": requestID,
				"receiver":   receiverName,
				"provider":   receiver.Type,
				"error":      sanitizeDeliveryError(err, receiver),
			})
			continue
		}

		result.Delivered[receiver.Type]++
		if s.metrics != nil {
			s.metrics.ObserveNotification(receiver.Type, receiverName, "success")
		}
	}

	s.logger.Info("alert request processed", map[string]any{
		"request_id": requestID,
		"alerts":     result.Received,
		"status":     notification.Status,
		"level":      notification.Level,
		"receivers":  notificationReceiverNames(receivers),
		"attempted":  attempted,
		"delivered":  result.Delivered,
		"failures":   failures,
	})

	if attempted == 0 {
		return result, errNoEnabledReceiver
	}
	if failures == attempted {
		return result, errAllSelectedDeliveriesFailed
	}

	return result, nil
}

func (s *Service) deliver(
	ctx context.Context,
	receiver config.ReceiverConfig,
	notification model.Notification,
	settings runtimecfg.RuntimeSettings,
) (map[string]any, error) {
	switch receiver.Type {
	case "feishu":
		card, err := renderer.RenderFeishuCard(settings, notification)
		if err != nil {
			return nil, fmt.Errorf("render feishu card: %w", err)
		}
		if err := s.feishu.Send(ctx, receiver, card); err != nil {
			return card, err
		}
		return card, nil
	case "email":
		htmlBody, err := renderer.RenderEmailHTML(settings, notification)
		if err != nil {
			return nil, fmt.Errorf("render email html: %w", err)
		}
		subject, err := renderer.RenderEmailSubject(settings, notification)
		if err != nil {
			return nil, fmt.Errorf("render email subject: %w", err)
		}
		payload := map[string]any{
			emailnotifier.PayloadKeySubject: subject,
			emailnotifier.PayloadKeyHTML:    htmlBody,
		}
		if err := s.email.Send(ctx, receiver, payload); err != nil {
			return payload, err
		}
		return payload, nil
	default:
		return nil, fmt.Errorf("unsupported receiver type %q", receiver.Type)
	}
}

func (s *Service) logLegacyQueryParams(ctx context.Context, rawQuery url.Values) {
	if len(rawQuery) == 0 {
		return
	}

	legacyParams := []string{"type", "tpl", "fsurl"}
	present := make([]string, 0, len(legacyParams))

	for _, key := range legacyParams {
		if _, ok := rawQuery[key]; ok {
			present = append(present, key)
		}
	}

	if len(present) == 0 {
		return
	}

	sort.Strings(present)
	s.logger.Warn("legacy query params ignored", map[string]any{
		"request_id": logging.RequestID(ctx),
		"params":     present,
	})
}

func sanitizeDeliveryError(err error, receiver config.ReceiverConfig) string {
	return redact.ErrorText(err, receiver.Webhook, receiver.Secret)
}

func (s *Service) currentRuntimeSettings() runtimecfg.RuntimeSettings {
	if s == nil {
		return runtimecfg.DefaultRuntimeSettings(nil)
	}
	if s.runtimeSettings == nil {
		return runtimecfg.DefaultRuntimeSettings(s.cfg)
	}

	return s.runtimeSettings.Current()
}

func newRuntimeSettingsProvider(cfg *config.Config) (runtimecfg.Provider, error) {
	defaults := runtimecfg.DefaultRuntimeSettings(cfg)
	sqlitePath := ""
	if cfg != nil {
		sqlitePath = cfg.Storage.SQLitePath
	}

	manager := runtimecfg.NewManager(sqlitePath, defaults)
	if err := manager.Reload(context.Background()); err != nil {
		return manager, fmt.Errorf("reload runtime settings: %w", err)
	}

	return manager, nil
}

func (s *Service) persistAlertEvent(
	requestID string,
	notification model.Notification,
	payload model.AlertmanagerWebhook,
	config alertConfigSelection,
) *int64 {
	if s == nil || s.alertsRepo == nil {
		return nil
	}

	storageCtx, cancel := s.newStorageContext()
	defer cancel()

	now := time.Now().UTC()
	retentionDays := s.currentRuntimeSettings().RetentionDays
	if retentionDays <= 0 {
		retentionDays = runtimecfg.DefaultRuntimeSettings(s.cfg).RetentionDays
	}

	eventID, err := s.alertsRepo.InsertEvent(storageCtx, storage.AlertEvent{
		RequestID:    requestID,
		Source:       notification.Source,
		Status:       notification.Status,
		Level:        notification.Level,
		ConfigID:     config.ID,
		ConfigName:   config.Name,
		AlertName:    alertLabelValue(notification, payload, "alertname"),
		ClusterName:  alertLabelValue(notification, payload, "cluster_name", "cluster"),
		Namespace:    alertLabelValue(notification, payload, "namespace"),
		App:          alertLabelValue(notification, payload, "app"),
		Instance:     alertLabelValue(notification, payload, "instance"),
		Summary:      notification.Summary,
		Description:  notification.Description,
		StartsAt:     notification.StartsAt,
		EndsAt:       notification.EndsAt,
		GeneratorURL: notification.GeneratorURL,
		RawPayload:   payload,
		CreatedAt:    now,
		ExpireAt:     now.AddDate(0, 0, retentionDays),
	})
	if err != nil {
		s.logger.Warn("persist alert event failed", map[string]any{
			"request_id": requestID,
			"error":      err.Error(),
		})
		return nil
	}

	return &eventID
}

func (s *Service) persistDeliveryAttempt(
	requestID string,
	alertEventID *int64,
	receiverName string,
	receiver config.ReceiverConfig,
	providerPayload map[string]any,
	deliveryErr error,
) {
	if s == nil || s.alertsRepo == nil || alertEventID == nil {
		return
	}

	storageCtx, cancel := s.newStorageContext()
	defer cancel()

	errorMessage := ""
	if deliveryErr != nil {
		errorMessage = sanitizeDeliveryError(deliveryErr, receiver)
	}

	if err := s.alertsRepo.InsertDeliveryAttempt(storageCtx, storage.DeliveryAttempt{
		AlertEventID:    alertEventID,
		Provider:        receiver.Type,
		ReceiverName:    receiverName,
		Success:         deliveryErr == nil,
		ErrorMessage:    errorMessage,
		ProviderPayload: providerPayload,
		DeliveredAt:     time.Now().UTC(),
		IsTestSend:      false,
	}); err != nil {
		s.logger.Warn("persist delivery attempt failed", map[string]any{
			"request_id": requestID,
			"receiver":   receiverName,
			"provider":   receiver.Type,
			"error":      err.Error(),
		})
	}
}

// CleanupExpiredHistory 供后续后台定时任务显式触发历史数据清理。
func (s *Service) CleanupExpiredHistory(ctx context.Context, now time.Time) error {
	if s == nil {
		return fmt.Errorf("service is required")
	}
	if s.alertsRepo == nil {
		return nil
	}

	storageCtx, cancel := s.newStorageContext()
	defer cancel()

	return s.alertsRepo.CleanupExpired(storageCtx, now)
}

func (s *Service) newStorageContext() (context.Context, context.CancelFunc) {
	timeout := s.storageOpTimeout
	if timeout <= 0 {
		timeout = defaultStorageOpTimeout
	}

	return context.WithTimeout(context.Background(), timeout)
}

func newAlertsRepo(cfg *config.Config) (*storage.AlertsRepo, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	sqlitePath := strings.TrimSpace(cfg.Storage.SQLitePath)
	if sqlitePath == "" {
		return nil, nil
	}

	db, err := storage.OpenSQLite(sqlitePath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if err := storage.Migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}

	return storage.NewAlertsRepo(db), nil
}

func mergeConfigWithRuntimeSettings(cfg *config.Config, settings runtimecfg.RuntimeSettings) *config.Config {
	if cfg == nil {
		return nil
	}

	cloned := *cfg
	cloned.Inspect.ClusterName = settings.Inspect.ClusterName
	cloned.Inspect.DefaultNamespace = settings.Inspect.DefaultNamespace
	cloned.Inspect.DefaultWindowHours = settings.Inspect.DefaultWindowHours
	cloned.Inspect.MicroserviceJob = settings.Inspect.MicroserviceJob
	cloned.Inspect.MiddlewareApps = cloneStringSlice(settings.Inspect.MiddlewareApps)
	cloned.Inspect.Prometheus.URL = settings.Inspect.Prometheus.URL
	cloned.Inspect.Prometheus.Timeout = settings.Inspect.Prometheus.Timeout
	cloned.Inspect.Prometheus.BearerToken = settings.Inspect.Prometheus.BearerToken
	cloned.Inspect.Prometheus.InsecureSkipVerify = settings.Inspect.Prometheus.InsecureSkipVerify
	cloned.Inspect.Prometheus.CAFile = settings.Inspect.Prometheus.CAFile
	cloned.Inspect.Loki.URL = settings.Inspect.Loki.URL
	cloned.Inspect.Loki.Timeout = settings.Inspect.Loki.Timeout
	cloned.Inspect.Loki.BearerToken = settings.Inspect.Loki.BearerToken
	cloned.Inspect.Loki.InsecureSkipVerify = settings.Inspect.Loki.InsecureSkipVerify
	cloned.Inspect.Loki.CAFile = settings.Inspect.Loki.CAFile
	cloned.Inspect.Kubernetes.URL = settings.Inspect.Kubernetes.URL
	cloned.Inspect.Kubernetes.Timeout = settings.Inspect.Kubernetes.Timeout
	cloned.Inspect.Kubernetes.BearerToken = settings.Inspect.Kubernetes.BearerToken
	cloned.Inspect.Kubernetes.InsecureSkipVerify = settings.Inspect.Kubernetes.InsecureSkipVerify
	cloned.Inspect.Kubernetes.CAFile = settings.Inspect.Kubernetes.CAFile

	return &cloned
}

func filterWebhookByNamespaces(payload model.AlertmanagerWebhook, filters runtimecfg.AlertFilterSettings) (model.AlertmanagerWebhook, int) {
	if !filters.Enabled || len(filters.ExcludedNamespaces) == 0 || len(payload.Alerts) == 0 {
		return payload, 0
	}

	excluded := make(map[string]struct{}, len(filters.ExcludedNamespaces))
	for _, item := range filters.ExcludedNamespaces {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		excluded[item] = struct{}{}
	}
	if len(excluded) == 0 {
		return payload, 0
	}

	filtered := payload
	filtered.Alerts = make([]model.AlertmanagerAlert, 0, len(payload.Alerts))
	filteredCount := 0
	for _, alert := range payload.Alerts {
		namespace := strings.TrimSpace(alert.Labels["namespace"])
		if namespace == "" {
			namespace = strings.TrimSpace(payload.CommonLabels["namespace"])
		}
		if _, ok := excluded[namespace]; ok {
			filteredCount++
			continue
		}
		filtered.Alerts = append(filtered.Alerts, alert)
	}

	return filtered, filteredCount
}

func (s *Service) buildTestNotification(title, content, level, status, receiverName string, settings runtimecfg.RuntimeSettings) model.Notification {
	now := time.Now().UTC()

	level = strings.ToLower(strings.TrimSpace(firstNonEmpty(level, settings.TestMessageDefaults.Level, "warning")))
	status = strings.ToLower(strings.TrimSpace(firstNonEmpty(status, settings.TestMessageDefaults.Status, "firing")))
	title = firstNonEmpty(title, settings.TestMessageDefaults.Title)
	content = firstNonEmpty(content, settings.TestMessageDefaults.Content)

	labels := map[string]string{
		"alertname": title,
		"severity":  level,
		"app":       "alert-forwarder-web",
		"instance":  receiverName,
	}
	annotations := map[string]string{
		"summary":     content,
		"description": content,
	}
	rawAlert := model.AlertmanagerAlert{
		Status:      status,
		Labels:      cloneStringMap(labels),
		Annotations: cloneStringMap(annotations),
		StartsAt:    now.Format(time.RFC3339),
		Fingerprint: fmt.Sprintf("web-test-%d", now.UnixNano()),
	}

	return model.Notification{
		Source:     "web_console_test",
		Status:     status,
		AlertCount: 1,
		RawWebhook: model.AlertmanagerWebhook{
			Receiver: receiverName,
			Status:   status,
			GroupLabels: map[string]string{
				"alertname": title,
				"app":       "alert-forwarder-web",
				"namespace": "web-console",
				"severity":  level,
			},
			CommonLabels:      cloneStringMap(labels),
			CommonAnnotations: cloneStringMap(annotations),
			Alerts:            []model.AlertmanagerAlert{rawAlert},
		},
		CommonLabels:      cloneStringMap(labels),
		CommonAnnotations: cloneStringMap(annotations),
		Alerts: []model.NormalizedAlert{
			{
				Status:      status,
				Labels:      cloneStringMap(labels),
				Annotations: cloneStringMap(annotations),
				StartsAt:    now,
				Fingerprint: rawAlert.Fingerprint,
			},
		},
		Level:       level,
		Color:       settings.ResolveColor(status, level, ""),
		Title:       title,
		Summary:     content,
		Description: content,
		StartsAt:    now,
	}
}

func resolveAlertConfigSelection(settings runtimecfg.RuntimeSettings, namespace string) (alertConfigSelection, runtimecfg.RuntimeSettings) {
	if profile, ok := settings.MatchRuntimeProfile(namespace); ok {
		return alertConfigSelection{
			ID:        strings.TrimSpace(profile.ID),
			Name:      firstNonEmpty(profile.Name, runtimecfg.DefaultAlertConfigName),
			Enabled:   profile.Enabled,
			IsDefault: false,
			Profile:   profile,
		}, settings.ApplyRuntimeProfile(profile)
	}

	return alertConfigSelection{
		ID:        runtimecfg.DefaultAlertConfigID,
		Name:      runtimecfg.DefaultAlertConfigName,
		Enabled:   settings.DefaultEnabled,
		IsDefault: true,
	}, settings
}

func resolveTestAlertConfig(settings runtimecfg.RuntimeSettings, configID string) (runtimecfg.RuntimeSettings, runtimecfg.RuntimeProfile, alertConfigSelection, error) {
	configID = strings.TrimSpace(configID)
	if configID == "" || configID == runtimecfg.DefaultAlertConfigID {
		selection, effectiveSettings := resolveAlertConfigSelection(settings, "")
		return effectiveSettings, runtimecfg.RuntimeProfile{}, selection, nil
	}

	profile, ok := settings.FindRuntimeProfileByID(configID)
	if !ok {
		return runtimecfg.RuntimeSettings{}, runtimecfg.RuntimeProfile{}, alertConfigSelection{}, fmt.Errorf("config %q not found", configID)
	}

	selection := alertConfigSelection{
		ID:        strings.TrimSpace(profile.ID),
		Name:      firstNonEmpty(profile.Name, runtimecfg.DefaultAlertConfigName),
		Enabled:   profile.Enabled,
		IsDefault: false,
		Profile:   profile,
	}

	return settings.ApplyRuntimeProfile(profile), profile, selection, nil
}

func (s *Service) persistTestMessage(
	receiverName string,
	receiver config.ReceiverConfig,
	notification model.Notification,
	providerPayload map[string]any,
	deliveryErr error,
) error {
	if s == nil || s.cfg == nil {
		return fmt.Errorf("config is required")
	}

	sqlitePath := strings.TrimSpace(s.cfg.Storage.SQLitePath)
	if sqlitePath == "" {
		return nil
	}

	db, err := storage.OpenSQLite(sqlitePath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		return fmt.Errorf("migrate sqlite: %w", err)
	}

	retentionDays := s.currentRuntimeSettings().RetentionDays
	if retentionDays <= 0 {
		retentionDays = runtimecfg.DefaultRuntimeSettings(s.cfg).RetentionDays
	}

	errorMessage := ""
	if deliveryErr != nil {
		errorMessage = sanitizeDeliveryError(deliveryErr, receiver)
	}

	storageCtx, cancel := s.newStorageContext()
	defer cancel()

	_, err = storage.NewTestMessagesRepo(db).Insert(storageCtx, storage.TestMessage{
		Provider:     receiver.Type,
		ReceiverName: receiverName,
		TestTitle:    notification.Title,
		TestContent:  notification.Description,
		MockLevel:    notification.Level,
		MockStatus:   notification.Status,
		Success:      deliveryErr == nil,
		ErrorMessage: errorMessage,
		CreatedAt:    time.Now().UTC(),
		ExpireAt:     time.Now().UTC().AddDate(0, 0, retentionDays),
	})
	if err != nil {
		return fmt.Errorf("insert test message: %w", err)
	}

	if s.alertsRepo != nil {
		storageCtx, cancel := s.newStorageContext()
		defer cancel()

		if err := s.alertsRepo.InsertDeliveryAttempt(storageCtx, storage.DeliveryAttempt{
			AlertEventID:    nil,
			Provider:        receiver.Type,
			ReceiverName:    receiverName,
			Success:         deliveryErr == nil,
			ErrorMessage:    errorMessage,
			ProviderPayload: providerPayload,
			DeliveredAt:     time.Now().UTC(),
			IsTestSend:      true,
		}); err != nil {
			return fmt.Errorf("insert test delivery attempt: %w", err)
		}
	}

	return nil
}

func validateReceiverEnabled(receiver runtimecfg.NotificationReceiver) error {
	if !receiver.Enabled {
		return fmt.Errorf("接收器 %q 已停用", receiver.Name)
	}
	if receiver.Type != runtimecfg.ReceiverTypeFeishu && receiver.Type != runtimecfg.ReceiverTypeEmail {
		return fmt.Errorf("接收器 %q 的类型 %q 不受支持", receiver.Name, receiver.Type)
	}
	return nil
}

func selectNotificationReceivers(settings runtimecfg.RuntimeSettings, profile runtimecfg.RuntimeProfile) []runtimecfg.NotificationReceiver {
	selectedIDs := profile.ReceiverIDs
	if len(selectedIDs) == 0 {
		selectedIDs = settings.DefaultNotificationReceiverIDs()
	}
	selected := make([]runtimecfg.NotificationReceiver, 0, len(selectedIDs))
	seen := make(map[string]struct{}, len(selectedIDs))
	for _, id := range selectedIDs {
		receiver, ok := settings.FindNotificationReceiver(id)
		if !ok || !receiver.Enabled {
			continue
		}
		key := strings.ToLower(receiver.ID)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		selected = append(selected, receiver)
	}
	if len(selected) > 0 || len(profile.ReceiverIDs) == 0 {
		return selected
	}
	for _, id := range settings.DefaultNotificationReceiverIDs() {
		receiver, ok := settings.FindNotificationReceiver(id)
		if ok && receiver.Enabled {
			selected = append(selected, receiver)
		}
	}
	return selected
}

func notificationReceiverNames(receivers []runtimecfg.NotificationReceiver) []string {
	names := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		names = append(names, receiver.Name)
	}
	return names
}

func (s *Service) syncRetentionExpirations(ctx context.Context) error {
	if s == nil || s.cfg == nil {
		return nil
	}

	sqlitePath := strings.TrimSpace(s.cfg.Storage.SQLitePath)
	if sqlitePath == "" {
		return nil
	}

	db, err := storage.OpenSQLite(sqlitePath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		return fmt.Errorf("migrate sqlite: %w", err)
	}

	retentionDays := s.currentRuntimeSettings().RetentionDays
	if retentionDays <= 0 {
		retentionDays = runtimecfg.DefaultRuntimeSettings(s.cfg).RetentionDays
	}

	if err := syncExpirationTable(ctx, db, "alert_events", retentionDays); err != nil {
		return fmt.Errorf("sync alert event retention: %w", err)
	}
	if err := syncExpirationTable(ctx, db, "test_messages", retentionDays); err != nil {
		return fmt.Errorf("sync test message retention: %w", err)
	}

	return nil
}

func syncExpirationTable(ctx context.Context, db *sql.DB, table string, retentionDays int) error {
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT id, created_at FROM %s`, table))
	if err != nil {
		return fmt.Errorf("query %s timestamps: %w", table, err)
	}

	type expirationTarget struct {
		id        int64
		createdAt time.Time
	}

	targets := make([]expirationTarget, 0)
	for rows.Next() {
		var target expirationTarget
		if err := rows.Scan(&target.id, &target.createdAt); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan %s row: %w", table, err)
		}
		targets = append(targets, target)
	}

	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate %s rows: %w", table, err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close %s rows: %w", table, err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin %s retention sync transaction: %w", table, err)
	}

	for _, target := range targets {
		expireAt := target.createdAt.UTC().AddDate(0, 0, retentionDays)
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET expire_at = ? WHERE id = ?`, table), expireAt, target.id); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("update %s expire_at: %w", table, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s retention sync transaction: %w", table, err)
	}

	return nil
}

func currentRequestID(ctx context.Context) string {
	requestID := strings.TrimSpace(logging.RequestID(ctx))
	if requestID != "" {
		return requestID
	}

	return fmt.Sprintf("req-%d", time.Now().UTC().UnixNano())
}

func alertLabelValue(notification model.Notification, payload model.AlertmanagerWebhook, keys ...string) string {
	for _, key := range keys {
		value := strings.TrimSpace(payload.CommonLabels[key])
		if value != "" {
			return value
		}
	}

	for _, alert := range notification.Alerts {
		for _, key := range keys {
			value := strings.TrimSpace(alert.Labels[key])
			if value != "" {
				return value
			}
		}
	}

	return ""
}

func parseTimeout(raw string) time.Duration {
	if strings.TrimSpace(raw) == "" {
		return 0
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0
	}

	return parsed
}

func cloneStringMap(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}

	dst := make(map[string]string, len(src))
	for key, value := range src {
		dst[key] = value
	}

	return dst
}

func cloneStringSlice(src []string) []string {
	if len(src) == 0 {
		return nil
	}

	dst := make([]string, 0, len(src))
	for _, item := range src {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		dst = append(dst, item)
	}

	return dst
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}
