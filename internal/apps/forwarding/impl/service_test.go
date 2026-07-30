package impl_test

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	model "alert-forwarder/internal/apps/forwarding"
	service "alert-forwarder/internal/apps/forwarding/impl"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/storage"
)

type recordingEmailSender struct {
	payloads []map[string]any
}

func (s *recordingEmailSender) Send(_ context.Context, _ config.ReceiverConfig, payload map[string]any) error {
	cloned := make(map[string]any, len(payload))
	for key, value := range payload {
		cloned[key] = value
	}
	s.payloads = append(s.payloads, cloned)
	return nil
}

type cancelingEmailSender struct {
	cancel context.CancelFunc
}

func (s *cancelingEmailSender) Send(ctx context.Context, _ config.ReceiverConfig, _ map[string]any) error {
	if s.cancel != nil {
		s.cancel()
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestNewLoadsPersistedRuntimeSettingsIntoLiveDeliveryPath(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "startup-runtime-settings.db")
	cfg := appTestConfig(dbPath)

	saveRuntimeSettings(t, cfg, func(settings *runtimecfg.RuntimeSettings) {
		settings.TemplateTitlePrefix = "客户测试环境"
	})

	emailSender := &recordingEmailSender{}
	service := service.New(cfg, service.WithEmailSender(emailSender))

	if _, err := service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	if len(emailSender.payloads) != 1 {
		t.Fatalf("expected one email payload, got %d", len(emailSender.payloads))
	}

	subject, _ := emailSender.payloads[0]["subject"].(string)
	if !strings.Contains(subject, "客户测试环境") {
		t.Fatalf("expected startup-loaded runtime title prefix in subject, got %q", subject)
	}
}

func TestServiceRefreshRuntimeSettingsReloadsPersistedChanges(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "refresh-runtime-settings.db")
	cfg := appTestConfig(dbPath)

	saveRuntimeSettings(t, cfg, func(settings *runtimecfg.RuntimeSettings) {
		settings.TemplateTitlePrefix = "客户测试环境"
	})

	emailSender := &recordingEmailSender{}
	service := service.New(cfg, service.WithEmailSender(emailSender))

	if _, err := service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("first Handle returned error: %v", err)
	}

	saveRuntimeSettings(t, cfg, func(settings *runtimecfg.RuntimeSettings) {
		settings.TemplateTitlePrefix = "生产环境"
	})

	if err := service.RefreshRuntimeSettings(context.Background()); err != nil {
		t.Fatalf("RefreshRuntimeSettings returned error: %v", err)
	}

	if _, err := service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("second Handle returned error: %v", err)
	}

	if len(emailSender.payloads) != 2 {
		t.Fatalf("expected two email payloads, got %d", len(emailSender.payloads))
	}

	firstSubject, _ := emailSender.payloads[0]["subject"].(string)
	secondSubject, _ := emailSender.payloads[1]["subject"].(string)

	if !strings.Contains(firstSubject, "客户测试环境") {
		t.Fatalf("expected first subject to use initial runtime prefix, got %q", firstSubject)
	}
	if !strings.Contains(secondSubject, "生产环境") {
		t.Fatalf("expected refreshed subject to use updated runtime prefix, got %q", secondSubject)
	}
}

func TestServiceUpdateRuntimeSettingsPersistsAndAppliesChangesWithoutRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "update-runtime-settings.db")
	cfg := appTestConfig(dbPath)

	saveRuntimeSettings(t, cfg, func(settings *runtimecfg.RuntimeSettings) {
		settings.TemplateTitlePrefix = "客户测试环境"
	})

	emailSender := &recordingEmailSender{}
	service := service.New(cfg, service.WithEmailSender(emailSender))

	if _, err := service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("first Handle returned error: %v", err)
	}

	updatedSettings := runtimecfg.DefaultRuntimeSettings(cfg)
	updatedSettings.TemplateTitlePrefix = "生产环境"
	updatedSettings.FieldLabels["status"] = "告警状态"
	if err := service.UpdateRuntimeSettings(context.Background(), updatedSettings); err != nil {
		t.Fatalf("UpdateRuntimeSettings returned error: %v", err)
	}

	if _, err := service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("second Handle returned error: %v", err)
	}

	if len(emailSender.payloads) != 2 {
		t.Fatalf("expected two email payloads, got %d", len(emailSender.payloads))
	}

	firstSubject, _ := emailSender.payloads[0]["subject"].(string)
	secondSubject, _ := emailSender.payloads[1]["subject"].(string)

	if !strings.Contains(firstSubject, "客户测试环境") {
		t.Fatalf("expected first subject to use initial persisted prefix, got %q", firstSubject)
	}
	if !strings.Contains(secondSubject, "生产环境") {
		t.Fatalf("expected second subject to use updated live prefix, got %q", secondSubject)
	}

	loaded := loadRuntimeSettings(t, cfg)
	if loaded.TemplateTitlePrefix != "生产环境" {
		t.Fatalf("expected updated prefix to be persisted, got %q", loaded.TemplateTitlePrefix)
	}
	if loaded.FieldLabels["status"] != "告警状态" {
		t.Fatalf("expected updated field label to be persisted, got %q", loaded.FieldLabels["status"])
	}
}

func TestServiceUpdateRuntimeSettingsRejectsLegacyTemplateSyntax(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "reject-legacy-template.db")
	cfg := appTestConfig(dbPath)

	service := service.New(cfg, service.WithEmailSender(&recordingEmailSender{}))

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.MessageBodyTemplate = "状态：${webhook.status}"

	err := service.UpdateRuntimeSettings(context.Background(), settings)
	if err == nil {
		t.Fatal("expected UpdateRuntimeSettings to reject legacy template syntax")
	}
	if !strings.Contains(err.Error(), "legacy ${...} template syntax is no longer supported") {
		t.Fatalf("expected legacy syntax rejection error, got %v", err)
	}
}

func TestServiceHandleAppliesMatchedRuntimeProfileTemplate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "runtime-profile-template.db")
	cfg := appTestConfig(dbPath)

	emailSender := &recordingEmailSender{}
	service := service.New(cfg, service.WithEmailSender(emailSender))

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.RuntimeProfiles = []runtimecfg.RuntimeProfile{
		{
			Name:                 "UAT 规则",
			Enabled:              true,
			Namespaces:           []string{"project-jitu-uat"},
			TemplateTitlePrefix:  "UAT",
			MessageTitleTemplate: "【UAT】{{ webhook.commonLabels.alertname }}",
		},
	}
	if err := service.UpdateRuntimeSettings(context.Background(), settings); err != nil {
		t.Fatalf("UpdateRuntimeSettings returned error: %v", err)
	}

	if _, err := service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if len(emailSender.payloads) != 1 {
		t.Fatalf("expected one email payload, got %d", len(emailSender.payloads))
	}

	subject, _ := emailSender.payloads[0]["subject"].(string)
	if !strings.Contains(subject, "【UAT】AlertForwarderRuntimeSettings") {
		t.Fatalf("expected runtime profile title template to apply, got %q", subject)
	}
}

func TestServiceHandleSkipsDisabledRuntimeProfile(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "runtime-profile-disabled.db")
	cfg := appTestConfig(dbPath)

	emailSender := &recordingEmailSender{}
	service := service.New(cfg, service.WithEmailSender(emailSender))

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.RuntimeProfiles = []runtimecfg.RuntimeProfile{
		{
			Name:       "UAT 禁用规则",
			Enabled:    false,
			Namespaces: []string{"project-jitu-uat"},
		},
	}
	if err := service.UpdateRuntimeSettings(context.Background(), settings); err != nil {
		t.Fatalf("UpdateRuntimeSettings returned error: %v", err)
	}

	result, err := service.Handle(context.Background(), sampleWebhook(), nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if result.Received != 1 {
		t.Fatalf("expected received alerts to remain 1, got %d", result.Received)
	}
	if len(emailSender.payloads) != 0 {
		t.Fatalf("expected disabled runtime profile to block sending, got %d payloads", len(emailSender.payloads))
	}
}

func TestServiceHandlePersistsFailedDeliveryAttemptsWhenRequestContextCanceled(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "canceled-request-history.db")
	cfg := appTestConfig(dbPath)

	requestCtx, cancel := context.WithCancel(context.Background())
	emailSender := &cancelingEmailSender{cancel: cancel}
	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithEmailSender(emailSender),
	)

	if _, err := service.Handle(requestCtx, sampleWebhook(), nil); err == nil {
		t.Fatalf("expected Handle to report failed downstream delivery")
	}

	db := openAppTestDB(t, dbPath)
	defer db.Close()

	assertDBCount(t, db, "SELECT COUNT(*) FROM alert_events", 1)
	assertDBCount(t, db, "SELECT COUNT(*) FROM delivery_attempts WHERE success = 0", 1)

	var errorMessage string
	if err := db.QueryRow(`
		SELECT error_message
		FROM delivery_attempts
		WHERE success = 0
		LIMIT 1`,
	).Scan(&errorMessage); err != nil {
		t.Fatalf("query failed delivery attempt: %v", err)
	}
	if !strings.Contains(errorMessage, "context canceled") {
		t.Fatalf("expected canceled request error to be persisted, got %q", errorMessage)
	}
}

func TestServiceHandleDoesNotCleanupExpiredHistoryImplicitly(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "manual-cleanup-history.db")
	cfg := appTestConfig(dbPath)
	now := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)

	seedExpiredHistory(t, cfg, now)

	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithEmailSender(&recordingEmailSender{}),
	)

	if _, err := service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	db := openAppTestDB(t, dbPath)
	defer db.Close()

	assertDBCount(t, db, "SELECT COUNT(*) FROM alert_events", 2)
	assertDBCount(t, db, "SELECT COUNT(*) FROM delivery_attempts", 2)
	assertDBCount(t, db, "SELECT COUNT(*) FROM test_messages", 1)

	if err := service.CleanupExpiredHistory(context.Background(), now); err != nil {
		t.Fatalf("CleanupExpiredHistory returned error: %v", err)
	}

	assertDBCount(t, db, "SELECT COUNT(*) FROM alert_events", 1)
	assertDBCount(t, db, "SELECT COUNT(*) FROM delivery_attempts", 1)
	assertDBCount(t, db, "SELECT COUNT(*) FROM test_messages", 0)
}

func TestServiceUpdateRuntimeSettingsReappliesRetentionToExistingHistory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "retention-resync-history.db")
	cfg := appTestConfig(dbPath)
	now := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)

	seedRetentionSensitiveHistory(t, cfg, now)

	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithEmailSender(&recordingEmailSender{}),
	)

	settings := service.CurrentRuntimeSettings()
	settings.RetentionDays = 1
	if err := service.UpdateRuntimeSettings(context.Background(), settings); err != nil {
		t.Fatalf("UpdateRuntimeSettings returned error: %v", err)
	}

	if err := service.CleanupExpiredHistory(context.Background(), now); err != nil {
		t.Fatalf("CleanupExpiredHistory returned error: %v", err)
	}

	db := openAppTestDB(t, dbPath)
	defer db.Close()

	assertDBCount(t, db, "SELECT COUNT(*) FROM alert_events", 0)
	assertDBCount(t, db, "SELECT COUNT(*) FROM delivery_attempts", 0)
	assertDBCount(t, db, "SELECT COUNT(*) FROM test_messages", 0)
}

func appTestConfig(dbPath string) *config.Config {
	return &config.Config{
		Server: config.ServerConfig{
			Listen: ":8080",
		},
		Providers: config.ProvidersConfig{
			Email: config.EmailProvider{
				Enabled: true,
				SMTP: config.SMTPConfig{
					Host: "smtp.example.com",
					Port: 465,
					From: "alert@example.com",
				},
			},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_mail": {
				Type: "email",
				To:   []string{"ops@example.com"},
			},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_mail"},
		},
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"critical": "red",
				"default":  "grey",
			},
		},
		Storage: config.StorageConfig{
			SQLitePath:           dbPath,
			RetentionDaysDefault: 15,
		},
	}
}

func sampleWebhook() model.AlertmanagerWebhook {
	return model.AlertmanagerWebhook{
		Status: "firing",
		CommonLabels: map[string]string{
			"alertname": "AlertForwarderRuntimeSettings",
			"namespace": "project-jitu-uat",
			"severity":  "critical",
		},
		CommonAnnotations: map[string]string{
			"summary":     "runtime settings startup load test",
			"description": "runtime settings refresh path test",
		},
		Alerts: []model.AlertmanagerAlert{
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "AlertForwarderRuntimeSettings",
					"namespace": "project-jitu-uat",
					"severity":  "critical",
				},
				Annotations: map[string]string{
					"summary":     "runtime settings startup load test",
					"description": "runtime settings refresh path test",
				},
				StartsAt:     "2026-07-20T09:00:00Z",
				GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
			},
		},
	}
}

func TestServiceHandleFiltersExcludedNamespaces(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "filter-namespace.db")
	cfg := appTestConfig(dbPath)

	emailSender := &recordingEmailSender{}
	service := service.New(cfg, service.WithEmailSender(emailSender))

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.AlertFilters.Enabled = true
	settings.AlertFilters.ExcludedNamespaces = []string{"project-jitu-uat"}
	if err := service.UpdateRuntimeSettings(context.Background(), settings); err != nil {
		t.Fatalf("UpdateRuntimeSettings returned error: %v", err)
	}

	result, err := service.Handle(context.Background(), sampleWebhook(), nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if result.Received != 0 {
		t.Fatalf("expected filtered webhook to have 0 received alerts, got %d", result.Received)
	}
	if len(emailSender.payloads) != 0 {
		t.Fatalf("expected no notification payloads after namespace filtering, got %d", len(emailSender.payloads))
	}
}

func saveRuntimeSettings(t *testing.T, cfg *config.Config, mutate func(*runtimecfg.RuntimeSettings)) {
	t.Helper()

	db, err := storage.OpenSQLite(cfg.Storage.SQLitePath)
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	mutate(&settings)

	if err := runtimecfg.NewStore(db, runtimecfg.DefaultRuntimeSettings(cfg)).Save(context.Background(), settings); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}
}

func loadRuntimeSettings(t *testing.T, cfg *config.Config) runtimecfg.RuntimeSettings {
	t.Helper()

	db, err := storage.OpenSQLite(cfg.Storage.SQLitePath)
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	settings, err := runtimecfg.NewStore(db, runtimecfg.DefaultRuntimeSettings(cfg)).Load(context.Background())
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	return settings
}

func openAppTestDB(t *testing.T, dbPath string) *sql.DB {
	t.Helper()

	db, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	if err := storage.Migrate(db); err != nil {
		_ = db.Close()
		t.Fatalf("Migrate returned error: %v", err)
	}

	return db
}

func seedExpiredHistory(t *testing.T, cfg *config.Config, now time.Time) {
	t.Helper()

	db := openAppTestDB(t, cfg.Storage.SQLitePath)
	defer db.Close()

	alertsRepo := storage.NewAlertsRepo(db)
	testMessagesRepo := storage.NewTestMessagesRepo(db)

	expiredEventID, err := alertsRepo.InsertEvent(context.Background(), storage.AlertEvent{
		RequestID:    "req-expired",
		Source:       "alertmanager",
		Status:       "resolved",
		Level:        "warning",
		AlertName:    "OldAlert",
		ClusterName:  "legacy-cluster",
		Namespace:    "ops",
		App:          "legacy-app",
		Instance:     "legacy-node",
		Summary:      "expired summary",
		Description:  "expired description",
		StartsAt:     now.Add(-2 * time.Hour),
		EndsAt:       now.Add(-90 * time.Minute),
		GeneratorURL: "https://prometheus.example/old",
		RawPayload:   map[string]any{"status": "resolved"},
		CreatedAt:    now.Add(-2 * time.Hour),
		ExpireAt:     now.Add(-30 * time.Minute),
	})
	if err != nil {
		t.Fatalf("InsertEvent returned error: %v", err)
	}

	if err := alertsRepo.InsertDeliveryAttempt(context.Background(), storage.DeliveryAttempt{
		AlertEventID:    &expiredEventID,
		Provider:        "email",
		ReceiverName:    "ops_mail",
		Success:         false,
		ErrorMessage:    "expired send failed",
		ProviderPayload: map[string]any{"subject": "expired"},
		DeliveredAt:     now.Add(-90 * time.Minute),
		IsTestSend:      false,
	}); err != nil {
		t.Fatalf("InsertDeliveryAttempt returned error: %v", err)
	}

	if _, err := testMessagesRepo.Insert(context.Background(), storage.TestMessage{
		Provider:     "email",
		ReceiverName: "ops_mail",
		TestTitle:    "expired test",
		TestContent:  "expired content",
		MockLevel:    "warning",
		MockStatus:   "resolved",
		Success:      false,
		ErrorMessage: "expired test failed",
		CreatedAt:    now.Add(-2 * time.Hour),
		ExpireAt:     now.Add(-30 * time.Minute),
	}); err != nil {
		t.Fatalf("Insert test message returned error: %v", err)
	}
}

func seedRetentionSensitiveHistory(t *testing.T, cfg *config.Config, now time.Time) {
	t.Helper()

	db := openAppTestDB(t, cfg.Storage.SQLitePath)
	defer db.Close()

	alertsRepo := storage.NewAlertsRepo(db)
	testMessagesRepo := storage.NewTestMessagesRepo(db)
	createdAt := now.AddDate(0, 0, -5)

	eventID, err := alertsRepo.InsertEvent(context.Background(), storage.AlertEvent{
		RequestID:   "req-retention-window",
		Source:      "alertmanager",
		Status:      "firing",
		Level:       "critical",
		AlertName:   "RetentionSensitiveAlert",
		App:         "billing",
		Instance:    "node-01",
		Summary:     "retention window should shrink immediately",
		Description: "retention update should affect cleanup",
		RawPayload:  map[string]any{"status": "firing"},
		CreatedAt:   createdAt,
		ExpireAt:    now.AddDate(0, 0, 10),
	})
	if err != nil {
		t.Fatalf("InsertEvent returned error: %v", err)
	}

	if err := alertsRepo.InsertDeliveryAttempt(context.Background(), storage.DeliveryAttempt{
		AlertEventID:    &eventID,
		Provider:        "email",
		ReceiverName:    "ops_mail",
		Success:         true,
		ProviderPayload: map[string]any{"subject": "retention"},
		DeliveredAt:     createdAt.Add(5 * time.Minute),
	}); err != nil {
		t.Fatalf("InsertDeliveryAttempt returned error: %v", err)
	}

	if _, err := testMessagesRepo.Insert(context.Background(), storage.TestMessage{
		Provider:     "email",
		ReceiverName: "ops_mail",
		TestTitle:    "retention test",
		TestContent:  "retention content",
		MockLevel:    "critical",
		MockStatus:   "firing",
		Success:      true,
		CreatedAt:    createdAt,
		ExpireAt:     now.AddDate(0, 0, 10),
	}); err != nil {
		t.Fatalf("Insert test message returned error: %v", err)
	}
}

func assertDBCount(t *testing.T, db *sql.DB, query string, expected int, args ...any) {
	t.Helper()

	var count int
	if err := db.QueryRow(query, args...).Scan(&count); err != nil {
		t.Fatalf("query count %q: %v", query, err)
	}
	if count != expected {
		t.Fatalf("expected count %d for query %q, got %d", expected, query, count)
	}
}
