package runtimecfg

import (
	"context"
	"fmt"
	"strings"

	"alert-forwarder/internal/storage"
)

// ReloadableProvider 表示支持刷新快照的运行时配置提供者。
type ReloadableProvider interface {
	Provider
	Reload(ctx context.Context) error
}

// MutableProvider 表示支持刷新和持久化更新的运行时配置提供者。
type MutableProvider interface {
	ReloadableProvider
	Update(ctx context.Context, settings RuntimeSettings) error
}

// Manager 负责维护运行时配置快照，并支持按需从 SQLite 重新加载。
type Manager struct {
	sqlitePath string
	defaults   RuntimeSettings
	snapshot   *Snapshot
}

// NewManager 创建一个可刷新的运行时配置管理器。
func NewManager(sqlitePath string, defaults RuntimeSettings) *Manager {
	normalizedDefaults := normalizeRuntimeSettings(defaults, RuntimeSettings{})

	return &Manager{
		sqlitePath: strings.TrimSpace(sqlitePath),
		defaults:   normalizedDefaults,
		snapshot:   NewSnapshot(normalizedDefaults),
	}
}

// Current 返回当前快照的副本。
func (m *Manager) Current() RuntimeSettings {
	if m == nil {
		return normalizeRuntimeSettings(RuntimeSettings{}, RuntimeSettings{})
	}

	return m.snapshot.Current()
}

// Reload 从 SQLite 读取最新运行时配置，并刷新当前快照。
func (m *Manager) Reload(ctx context.Context) error {
	if m == nil {
		return fmt.Errorf("runtime settings manager is required")
	}

	if m.sqlitePath == "" {
		m.snapshot.Replace(m.defaults)
		return nil
	}

	db, err := storage.OpenSQLite(m.sqlitePath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		return fmt.Errorf("migrate sqlite: %w", err)
	}

	settings, err := NewStore(db, m.defaults).Load(ctx)
	if err != nil {
		return fmt.Errorf("load runtime settings: %w", err)
	}

	m.snapshot.Replace(settings)

	return nil
}

// Update 持久化新的运行时配置，并立即刷新内存快照。
func (m *Manager) Update(ctx context.Context, settings RuntimeSettings) error {
	if m == nil {
		return fmt.Errorf("runtime settings manager is required")
	}

	normalized := normalizeRuntimeSettings(settings, m.defaults)
	if m.sqlitePath == "" {
		m.snapshot.Replace(normalized)
		return nil
	}

	db, err := storage.OpenSQLite(m.sqlitePath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		return fmt.Errorf("migrate sqlite: %w", err)
	}

	store := NewStore(db, m.defaults)
	if err := store.Save(ctx, normalized); err != nil {
		return fmt.Errorf("save runtime settings: %w", err)
	}

	loaded, err := store.Load(ctx)
	if err != nil {
		return fmt.Errorf("reload saved runtime settings: %w", err)
	}

	m.snapshot.Replace(loaded)

	return nil
}
