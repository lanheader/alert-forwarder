package storage

import (
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

const sqliteBusyTimeoutMillis = 5000

func OpenSQLite(path string) (*sql.DB, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return nil, fmt.Errorf("sqlite path is required")
	}

	db, err := sql.Open("sqlite", trimmedPath)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := configureSQLite(db, trimmedPath); err != nil {
		_ = db.Close()
		return nil, err
	}

	return db, nil
}

func configureSQLite(db *sql.DB, path string) error {
	pragmas := []string{
		fmt.Sprintf("PRAGMA busy_timeout = %d", sqliteBusyTimeoutMillis),
		"PRAGMA foreign_keys = ON",
	}

	if !isMemorySQLitePath(path) {
		pragmas = append(pragmas,
			"PRAGMA journal_mode = WAL",
			"PRAGMA synchronous = NORMAL",
		)
	}

	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			return fmt.Errorf("apply %q: %w", pragma, err)
		}
	}

	return nil
}

func isMemorySQLitePath(path string) bool {
	normalized := strings.ToLower(strings.TrimSpace(path))
	return normalized == ":memory:" ||
		strings.HasPrefix(normalized, "file::memory:") ||
		strings.Contains(normalized, "mode=memory")
}
