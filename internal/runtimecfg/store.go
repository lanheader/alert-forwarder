package runtimecfg

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

const (
	runtimeSettingsKeyDefaultEnabled        = "default_enabled"
	runtimeSettingsKeyTemplateTitlePrefix   = "template_title_prefix"
	runtimeSettingsKeyMessageTitleTemplate  = "message_title_template"
	runtimeSettingsKeyMessageBodyTemplate   = "message_body_template"
	runtimeSettingsKeyShowAlertButton       = "show_alert_button"
	runtimeSettingsKeyAlertLink             = "alert_link"
	runtimeSettingsKeyFieldLabels           = "field_labels"
	runtimeSettingsKeySectionVisibility     = "section_visibility"
	runtimeSettingsKeyColorOverrides        = "color_overrides"
	runtimeSettingsKeyTestMessageDefaults   = "test_message_defaults"
	runtimeSettingsKeyInspect               = "inspect"
	runtimeSettingsKeyAlertFilters          = "alert_filters"
	runtimeSettingsKeyNotificationReceivers = "notification_receivers"
	runtimeSettingsKeyRuntimeProfiles       = "runtime_profiles"
	runtimeSettingsKeyRetentionDays         = "retention_days"
)

// Store 封装 runtime_settings 表的读写逻辑。
type Store struct {
	db       *sql.DB
	defaults RuntimeSettings
}

type runtimeSettingEntry struct {
	key   string
	value any
}

// NewStore 创建一个运行时配置存储实例。
func NewStore(db *sql.DB, defaults RuntimeSettings) *Store {
	return &Store{
		db:       db,
		defaults: normalizeRuntimeSettings(defaults, RuntimeSettings{}),
	}
}

// Load 从 SQLite 中读取运行时配置，并与默认值合并。
func (s *Store) Load(ctx context.Context) (RuntimeSettings, error) {
	if s == nil || s.db == nil {
		return RuntimeSettings{}, fmt.Errorf("runtime settings store db is required")
	}

	rows, err := s.db.QueryContext(ctx, `SELECT key, value_json FROM runtime_settings`)
	if err != nil {
		return RuntimeSettings{}, fmt.Errorf("query runtime settings: %w", err)
	}
	defer rows.Close()

	loaded := cloneRuntimeSettings(s.defaults)
	for rows.Next() {
		var key string
		var valueJSON string
		if err := rows.Scan(&key, &valueJSON); err != nil {
			return RuntimeSettings{}, fmt.Errorf("scan runtime setting row: %w", err)
		}

		if err := applyRuntimeSettingValue(&loaded, key, []byte(valueJSON)); err != nil {
			return RuntimeSettings{}, err
		}
	}

	if err := rows.Err(); err != nil {
		return RuntimeSettings{}, fmt.Errorf("iterate runtime settings: %w", err)
	}

	return normalizeRuntimeSettings(loaded, s.defaults), nil
}

// Save 将运行时配置快照写入 SQLite。
func (s *Store) Save(ctx context.Context, settings RuntimeSettings) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("runtime settings store db is required")
	}

	normalized := normalizeRuntimeSettings(settings, s.defaults)
	entries := runtimeSettingEntries(normalized)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin runtime settings transaction: %w", err)
	}

	for _, entry := range entries {
		valueJSON, err := json.Marshal(entry.value)
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("marshal runtime setting %s: %w", entry.key, err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO runtime_settings(key, value_json, updated_at)
			VALUES (?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(key) DO UPDATE SET
				value_json = excluded.value_json,
				updated_at = CURRENT_TIMESTAMP
		`, entry.key, string(valueJSON)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("save runtime setting %s: %w", entry.key, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit runtime settings transaction: %w", err)
	}

	return nil
}

func runtimeSettingEntries(settings RuntimeSettings) []runtimeSettingEntry {
	return []runtimeSettingEntry{
		{key: runtimeSettingsKeyDefaultEnabled, value: settings.DefaultEnabled},
		{key: runtimeSettingsKeyTemplateTitlePrefix, value: settings.TemplateTitlePrefix},
		{key: runtimeSettingsKeyMessageTitleTemplate, value: settings.MessageTitleTemplate},
		{key: runtimeSettingsKeyMessageBodyTemplate, value: settings.MessageBodyTemplate},
		{key: runtimeSettingsKeyShowAlertButton, value: settings.ShowAlertButton},
		{key: runtimeSettingsKeyAlertLink, value: settings.AlertLink},
		{key: runtimeSettingsKeyFieldLabels, value: settings.FieldLabels},
		{key: runtimeSettingsKeySectionVisibility, value: settings.SectionVisibility},
		{key: runtimeSettingsKeyColorOverrides, value: settings.ColorOverrides},
		{key: runtimeSettingsKeyTestMessageDefaults, value: settings.TestMessageDefaults},
		{key: runtimeSettingsKeyInspect, value: settings.Inspect},
		{key: runtimeSettingsKeyAlertFilters, value: settings.AlertFilters},
		{key: runtimeSettingsKeyNotificationReceivers, value: settings.NotificationReceivers},
		{key: runtimeSettingsKeyRuntimeProfiles, value: settings.RuntimeProfiles},
		{key: runtimeSettingsKeyRetentionDays, value: settings.RetentionDays},
	}
}

func applyRuntimeSettingValue(settings *RuntimeSettings, key string, valueJSON []byte) error {
	switch key {
	case runtimeSettingsKeyDefaultEnabled:
		if err := json.Unmarshal(valueJSON, &settings.DefaultEnabled); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyTemplateTitlePrefix:
		if err := json.Unmarshal(valueJSON, &settings.TemplateTitlePrefix); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyMessageTitleTemplate:
		if err := json.Unmarshal(valueJSON, &settings.MessageTitleTemplate); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyMessageBodyTemplate:
		if err := json.Unmarshal(valueJSON, &settings.MessageBodyTemplate); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyShowAlertButton:
		if err := json.Unmarshal(valueJSON, &settings.ShowAlertButton); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyAlertLink:
		if err := json.Unmarshal(valueJSON, &settings.AlertLink); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyFieldLabels:
		if err := json.Unmarshal(valueJSON, &settings.FieldLabels); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeySectionVisibility:
		if err := json.Unmarshal(valueJSON, &settings.SectionVisibility); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyColorOverrides:
		if err := json.Unmarshal(valueJSON, &settings.ColorOverrides); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyTestMessageDefaults:
		if err := json.Unmarshal(valueJSON, &settings.TestMessageDefaults); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyInspect:
		if err := json.Unmarshal(valueJSON, &settings.Inspect); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyAlertFilters:
		if err := json.Unmarshal(valueJSON, &settings.AlertFilters); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyNotificationReceivers:
		if err := json.Unmarshal(valueJSON, &settings.NotificationReceivers); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyRuntimeProfiles:
		if err := json.Unmarshal(valueJSON, &settings.RuntimeProfiles); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	case runtimeSettingsKeyRetentionDays:
		if err := json.Unmarshal(valueJSON, &settings.RetentionDays); err != nil {
			return fmt.Errorf("decode runtime setting %s: %w", key, err)
		}
	}

	return nil
}
