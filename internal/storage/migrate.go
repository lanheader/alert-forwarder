package storage

import (
	"database/sql"
	"fmt"
)

const currentSchemaVersion = 3

func Migrate(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("db is required")
	}

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at DATETIME NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS runtime_settings (
			key TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			updated_at DATETIME NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS alert_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			request_id TEXT NOT NULL,
			source TEXT NOT NULL,
			status TEXT NOT NULL,
			level TEXT NOT NULL,
			alertname TEXT,
			cluster_name TEXT,
			namespace TEXT,
			app TEXT,
			instance TEXT,
			summary TEXT,
			description TEXT,
			starts_at DATETIME,
			ends_at DATETIME,
			generator_url TEXT,
			raw_payload_json TEXT NOT NULL,
			created_at DATETIME NOT NULL,
			expire_at DATETIME NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS delivery_attempts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			alert_event_id INTEGER,
			provider TEXT NOT NULL,
			receiver_name TEXT NOT NULL,
			success INTEGER NOT NULL,
			error_message TEXT,
			provider_payload_json TEXT,
			provider_response_text TEXT,
			delivered_at DATETIME NOT NULL,
			is_test_send INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS test_messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			receiver_name TEXT NOT NULL,
			test_title TEXT,
			test_content TEXT,
			mock_level TEXT,
			mock_status TEXT,
			success INTEGER NOT NULL,
			error_message TEXT,
			created_at DATETIME NOT NULL,
			expire_at DATETIME NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS monitoring_configs (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			config_json TEXT NOT NULL,
			active_revision_id INTEGER,
			updated_at DATETIME NOT NULL,
			updated_by TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS monitoring_revisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			version INTEGER NOT NULL UNIQUE,
			status TEXT NOT NULL,
			config_json TEXT NOT NULL,
			stack_yaml TEXT NOT NULL,
				prometheus_yaml TEXT NOT NULL,
				rules_yaml TEXT NOT NULL,
				loki_rules_yaml TEXT NOT NULL DEFAULT '',
				alertmanager_yaml TEXT NOT NULL,
			checksum TEXT NOT NULL,
			change_summary TEXT,
			created_by TEXT NOT NULL,
			created_at DATETIME NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS monitoring_deployments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			revision_id INTEGER,
			operation TEXT NOT NULL,
			status TEXT NOT NULL,
			summary TEXT,
			details_json TEXT,
			started_by TEXT NOT NULL,
			started_at DATETIME NOT NULL,
			completed_at DATETIME,
			FOREIGN KEY(revision_id) REFERENCES monitoring_revisions(id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_monitoring_revisions_created_at
			ON monitoring_revisions(created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_monitoring_deployments_started_at
			ON monitoring_deployments(started_at DESC);`,
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}

	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	if err := ensureColumnTx(tx, "alert_events", "config_id", "TEXT"); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := ensureColumnTx(tx, "alert_events", "config_name", "TEXT"); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := ensureColumnTx(tx, "monitoring_revisions", "loki_rules_yaml", "TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = tx.Rollback()
		return err
	}

	for version := 1; version <= currentSchemaVersion; version++ {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES (?, CURRENT_TIMESTAMP);`,
			version,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func ensureColumnTx(tx *sql.Tx, tableName, columnName, columnDef string) error {
	rows, err := tx.Query(`PRAGMA table_info(` + tableName + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			columnType string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultVal, &pk); err != nil {
			return err
		}
		if name == columnName {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = tx.Exec(`ALTER TABLE ` + tableName + ` ADD COLUMN ` + columnName + ` ` + columnDef)
	return err
}
