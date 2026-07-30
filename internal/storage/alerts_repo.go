package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// AlertEvent 表示一条真实接收到的告警事件。
type AlertEvent struct {
	RequestID    string
	Source       string
	Status       string
	Level        string
	ConfigID     string
	ConfigName   string
	AlertName    string
	ClusterName  string
	Namespace    string
	App          string
	Instance     string
	Summary      string
	Description  string
	StartsAt     time.Time
	EndsAt       time.Time
	GeneratorURL string
	RawPayload   any
	CreatedAt    time.Time
	ExpireAt     time.Time
}

// DeliveryAttempt 表示某个下游渠道的一次发送尝试。
type DeliveryAttempt struct {
	AlertEventID         *int64
	Provider             string
	ReceiverName         string
	Success              bool
	ErrorMessage         string
	ProviderPayload      any
	ProviderResponseText string
	DeliveredAt          time.Time
	IsTestSend           bool
}

// AlertsRepo 封装 alert_events 与 delivery_attempts 的读写逻辑。
type AlertsRepo struct {
	db *sql.DB
}

// NewAlertsRepo 创建一个告警历史存储实例。
func NewAlertsRepo(db *sql.DB) *AlertsRepo {
	return &AlertsRepo{db: db}
}

// InsertEvent 写入一条告警事件，并返回自增 ID。
func (r *AlertsRepo) InsertEvent(ctx context.Context, event AlertEvent) (int64, error) {
	if r == nil || r.db == nil {
		return 0, fmt.Errorf("alerts repo db is required")
	}

	rawPayloadJSON, err := marshalJSONText(event.RawPayload)
	if err != nil {
		return 0, fmt.Errorf("marshal alert event raw payload: %w", err)
	}

	result, err := r.db.ExecContext(ctx, `
		INSERT INTO alert_events(
			request_id,
			source,
			status,
			level,
			config_id,
			config_name,
			alertname,
			cluster_name,
			namespace,
			app,
			instance,
			summary,
			description,
			starts_at,
			ends_at,
			generator_url,
			raw_payload_json,
			created_at,
			expire_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		strings.TrimSpace(event.RequestID),
		strings.TrimSpace(event.Source),
		strings.TrimSpace(event.Status),
		strings.TrimSpace(event.Level),
		nullableText(event.ConfigID),
		nullableText(event.ConfigName),
		nullableText(event.AlertName),
		nullableText(event.ClusterName),
		nullableText(event.Namespace),
		nullableText(event.App),
		nullableText(event.Instance),
		nullableText(event.Summary),
		nullableText(event.Description),
		nullableTime(event.StartsAt),
		nullableTime(event.EndsAt),
		nullableText(event.GeneratorURL),
		rawPayloadJSON,
		requiredTime(event.CreatedAt),
		requiredTime(event.ExpireAt),
	)
	if err != nil {
		return 0, fmt.Errorf("insert alert event: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("lookup alert event id: %w", err)
	}

	return id, nil
}

// InsertDeliveryAttempt 写入一条发送尝试记录。
func (r *AlertsRepo) InsertDeliveryAttempt(ctx context.Context, attempt DeliveryAttempt) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("alerts repo db is required")
	}

	providerPayloadJSON, err := marshalNullableJSONText(attempt.ProviderPayload)
	if err != nil {
		return fmt.Errorf("marshal delivery attempt provider payload: %w", err)
	}

	_, err = r.db.ExecContext(ctx, `
		INSERT INTO delivery_attempts(
			alert_event_id,
			provider,
			receiver_name,
			success,
			error_message,
			provider_payload_json,
			provider_response_text,
			delivered_at,
			is_test_send
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		nullableInt64(attempt.AlertEventID),
		strings.TrimSpace(attempt.Provider),
		strings.TrimSpace(attempt.ReceiverName),
		boolToInt(attempt.Success),
		nullableText(attempt.ErrorMessage),
		providerPayloadJSON,
		nullableText(attempt.ProviderResponseText),
		requiredTime(attempt.DeliveredAt),
		boolToInt(attempt.IsTestSend),
	)
	if err != nil {
		return fmt.Errorf("insert delivery attempt: %w", err)
	}

	return nil
}

// CleanupExpired 清理已过期的 alert_events、其关联 delivery_attempts 以及 test_messages。
func (r *AlertsRepo) CleanupExpired(ctx context.Context, now time.Time) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("alerts repo db is required")
	}

	cutoff := requiredTime(now)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin cleanup transaction: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM delivery_attempts
		WHERE alert_event_id IN (
			SELECT id FROM alert_events WHERE expire_at < ?
		)
	`, cutoff); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("delete expired delivery attempts: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM alert_events WHERE expire_at < ?`, cutoff); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("delete expired alert events: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM test_messages WHERE expire_at < ?`, cutoff); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("delete expired test messages: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit cleanup transaction: %w", err)
	}

	return nil
}

func marshalJSONText(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func marshalNullableJSONText(value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	data, err := marshalJSONText(value)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func nullableText(value string) any {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return trimmed
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UTC()
}

func requiredTime(value time.Time) time.Time {
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value.UTC()
}

func nullableInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
