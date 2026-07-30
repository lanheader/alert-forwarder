package impl

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/apps/forwarding/impl/normalize"
	emailnotifier "alert-forwarder/internal/apps/forwarding/impl/notifier/email"
	"alert-forwarder/internal/apps/forwarding/impl/renderer"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/redact"
	"alert-forwarder/internal/runtimecfg"
)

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
