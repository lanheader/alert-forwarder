package storage_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"alert-forwarder/internal/storage"
)

func TestMigrateCreatesCoreTables(t *testing.T) {
	db, err := storage.OpenSQLite("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	for _, tableName := range []string{
		"schema_migrations",
		"runtime_settings",
		"alert_events",
		"delivery_attempts",
		"test_messages",
		"monitoring_configs",
		"monitoring_revisions",
		"monitoring_deployments",
	} {
		assertTableExists(t, db, tableName)
	}
}

func TestOpenSQLiteConfiguresBootstrapAndMigrateIsIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "alert-forwarder.db")

	db, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if maxOpen := db.Stats().MaxOpenConnections; maxOpen != 1 {
		t.Fatalf("expected single-connection SQLite pool, got %d", maxOpen)
	}

	var foreignKeys int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("query foreign_keys pragma: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("expected foreign_keys pragma to be enabled, got %d", foreignKeys)
	}

	var busyTimeout int
	if err := db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("query busy_timeout pragma: %v", err)
	}
	if busyTimeout <= 0 {
		t.Fatalf("expected positive busy_timeout pragma, got %d", busyTimeout)
	}

	var journalMode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode pragma: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected journal_mode wal, got %q", journalMode)
	}

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("first Migrate returned error: %v", err)
	}
	if err := storage.Migrate(db); err != nil {
		t.Fatalf("second Migrate returned error: %v", err)
	}

	assertTableExists(t, db, "schema_migrations")

	var versionCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 1`).Scan(&versionCount); err != nil {
		t.Fatalf("count schema version rows: %v", err)
	}
	if versionCount != 1 {
		t.Fatalf("expected exactly one schema version row for version 1, got %d", versionCount)
	}

	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 2`).Scan(&versionCount); err != nil {
		t.Fatalf("count schema version rows: %v", err)
	}
	if versionCount != 1 {
		t.Fatalf("expected exactly one schema version row for version 2, got %d", versionCount)
	}

	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 3`).Scan(&versionCount); err != nil {
		t.Fatalf("count schema version rows: %v", err)
	}
	if versionCount != 1 {
		t.Fatalf("expected exactly one schema version row for version 3, got %d", versionCount)
	}

	var lokiRulesYAML string
	if err := db.QueryRow(`SELECT loki_rules_yaml FROM monitoring_revisions LIMIT 1`).Scan(&lokiRulesYAML); err != sql.ErrNoRows {
		t.Fatalf("expected migrated Loki rules column to be queryable, got %v", err)
	}
}

func TestAlertsRepoStoresEventAndAttemptsAndCleansExpiredRows(t *testing.T) {
	db, err := storage.OpenSQLite("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	alertsRepo := storage.NewAlertsRepo(db)
	testMessagesRepo := storage.NewTestMessagesRepo(db)

	now := time.Date(2026, 7, 20, 10, 0, 0, 0, time.UTC)
	expiredAt := now.Add(-1 * time.Hour)
	futureExpireAt := now.Add(24 * time.Hour)

	expiredEventID, err := alertsRepo.InsertEvent(context.Background(), storage.AlertEvent{
		RequestID:    "req-expired",
		Source:       "alertmanager",
		Status:       "resolved",
		Level:        "warning",
		AlertName:    "DiskUsageHigh",
		ClusterName:  "cluster-expired",
		Namespace:    "ops",
		App:          "node-exporter",
		Instance:     "node-01",
		Summary:      "expired summary",
		Description:  "expired description",
		StartsAt:     now.Add(-2 * time.Hour),
		EndsAt:       now.Add(-90 * time.Minute),
		GeneratorURL: "https://prometheus.example/expired",
		RawPayload:   map[string]any{"status": "resolved"},
		CreatedAt:    now.Add(-2 * time.Hour),
		ExpireAt:     expiredAt,
	})
	if err != nil {
		t.Fatalf("InsertEvent returned error: %v", err)
	}

	if err := alertsRepo.InsertDeliveryAttempt(context.Background(), storage.DeliveryAttempt{
		AlertEventID:         &expiredEventID,
		Provider:             "feishu",
		ReceiverName:         "ops_feishu",
		Success:              false,
		ErrorMessage:         "webhook timeout",
		ProviderPayload:      map[string]any{"msg_type": "interactive"},
		ProviderResponseText: "timeout",
		DeliveredAt:          now.Add(-90 * time.Minute),
		IsTestSend:           false,
	}); err != nil {
		t.Fatalf("InsertDeliveryAttempt returned error: %v", err)
	}

	activeEventID, err := alertsRepo.InsertEvent(context.Background(), storage.AlertEvent{
		RequestID:    "req-active",
		Source:       "alertmanager",
		Status:       "firing",
		Level:        "critical",
		AlertName:    "CPUUsageHigh",
		ClusterName:  "cluster-active",
		Namespace:    "prod",
		App:          "gateway",
		Instance:     "node-02",
		Summary:      "active summary",
		Description:  "active description",
		StartsAt:     now.Add(-30 * time.Minute),
		GeneratorURL: "https://prometheus.example/active",
		RawPayload:   map[string]any{"status": "firing"},
		CreatedAt:    now,
		ExpireAt:     futureExpireAt,
	})
	if err != nil {
		t.Fatalf("InsertEvent returned error: %v", err)
	}

	if err := alertsRepo.InsertDeliveryAttempt(context.Background(), storage.DeliveryAttempt{
		AlertEventID:    &activeEventID,
		Provider:        "email",
		ReceiverName:    "ops_mail",
		Success:         true,
		ProviderPayload: map[string]any{"subject": "Alert"},
		DeliveredAt:     now,
		IsTestSend:      false,
	}); err != nil {
		t.Fatalf("InsertDeliveryAttempt returned error: %v", err)
	}

	if _, err := testMessagesRepo.Insert(context.Background(), storage.TestMessage{
		Provider:     "feishu",
		ReceiverName: "ops_feishu",
		TestTitle:    "expired test",
		TestContent:  "expired content",
		MockLevel:    "warning",
		MockStatus:   "firing",
		Success:      false,
		ErrorMessage: "expired error",
		CreatedAt:    now.Add(-2 * time.Hour),
		ExpireAt:     expiredAt,
	}); err != nil {
		t.Fatalf("Insert test message returned error: %v", err)
	}

	if _, err := testMessagesRepo.Insert(context.Background(), storage.TestMessage{
		Provider:     "email",
		ReceiverName: "ops_mail",
		TestTitle:    "active test",
		TestContent:  "active content",
		MockLevel:    "info",
		MockStatus:   "resolved",
		Success:      true,
		CreatedAt:    now,
		ExpireAt:     futureExpireAt,
	}); err != nil {
		t.Fatalf("Insert test message returned error: %v", err)
	}

	assertCount(t, db, "SELECT COUNT(*) FROM alert_events", 2)
	assertCount(t, db, "SELECT COUNT(*) FROM delivery_attempts", 2)
	assertCount(t, db, "SELECT COUNT(*) FROM test_messages", 2)

	var requestID string
	var payloadJSON string
	if err := db.QueryRow(`SELECT request_id, raw_payload_json FROM alert_events WHERE id = ?`, activeEventID).Scan(&requestID, &payloadJSON); err != nil {
		t.Fatalf("query stored event: %v", err)
	}
	if requestID != "req-active" {
		t.Fatalf("expected request_id req-active, got %q", requestID)
	}
	if payloadJSON == "" {
		t.Fatalf("expected raw payload json to be stored")
	}

	var success int
	var errorMessage sql.NullString
	var providerPayloadJSON sql.NullString
	if err := db.QueryRow(`
		SELECT success, error_message, provider_payload_json
		FROM delivery_attempts
		WHERE alert_event_id = ?`, expiredEventID,
	).Scan(&success, &errorMessage, &providerPayloadJSON); err != nil {
		t.Fatalf("query stored delivery attempt: %v", err)
	}
	if success != 0 {
		t.Fatalf("expected failed attempt to be stored with success=0, got %d", success)
	}
	if !errorMessage.Valid || errorMessage.String != "webhook timeout" {
		t.Fatalf("expected error message to be stored, got %#v", errorMessage)
	}
	if !providerPayloadJSON.Valid || providerPayloadJSON.String == "" {
		t.Fatalf("expected provider payload json to be stored, got %#v", providerPayloadJSON)
	}

	if err := alertsRepo.CleanupExpired(context.Background(), now); err != nil {
		t.Fatalf("CleanupExpired returned error: %v", err)
	}

	assertCount(t, db, "SELECT COUNT(*) FROM alert_events", 1)
	assertCount(t, db, "SELECT COUNT(*) FROM delivery_attempts", 1)
	assertCount(t, db, "SELECT COUNT(*) FROM test_messages", 1)

	assertCount(t, db, "SELECT COUNT(*) FROM alert_events WHERE id = ?", 1, activeEventID)
	assertCount(t, db, "SELECT COUNT(*) FROM delivery_attempts WHERE alert_event_id = ?", 1, activeEventID)
}

func TestTestMessagesRepoStoresRecords(t *testing.T) {
	db, err := storage.OpenSQLite("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	repo := storage.NewTestMessagesRepo(db)
	now := time.Date(2026, 7, 20, 11, 0, 0, 0, time.UTC)

	id, err := repo.Insert(context.Background(), storage.TestMessage{
		Provider:     "feishu",
		ReceiverName: "ops_feishu",
		TestTitle:    "test title",
		TestContent:  "test content",
		MockLevel:    "critical",
		MockStatus:   "firing",
		Success:      true,
		CreatedAt:    now,
		ExpireAt:     now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("Insert returned error: %v", err)
	}

	var provider string
	var receiverName string
	var success int
	if err := db.QueryRow(`
		SELECT provider, receiver_name, success
		FROM test_messages
		WHERE id = ?`, id,
	).Scan(&provider, &receiverName, &success); err != nil {
		t.Fatalf("query stored test message: %v", err)
	}

	if provider != "feishu" || receiverName != "ops_feishu" {
		t.Fatalf("unexpected stored test message row: provider=%q receiver=%q", provider, receiverName)
	}
	if success != 1 {
		t.Fatalf("expected success=1, got %d", success)
	}
}

func assertTableExists(t *testing.T, db *sql.DB, tableName string) {
	t.Helper()

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, tableName).Scan(&count); err != nil {
		t.Fatalf("query sqlite_master for %s: %v", tableName, err)
	}

	if count != 1 {
		t.Fatalf("expected table %s to exist, got count %d", tableName, count)
	}
}

func assertCount(t *testing.T, db *sql.DB, query string, expected int, args ...any) {
	t.Helper()

	var count int
	if err := db.QueryRow(query, args...).Scan(&count); err != nil {
		t.Fatalf("query count %q: %v", query, err)
	}
	if count != expected {
		t.Fatalf("expected count %d for query %q, got %d", expected, query, count)
	}
}
