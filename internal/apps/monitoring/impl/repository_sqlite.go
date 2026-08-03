package impl

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"alert-forwarder/internal/storage"
)

type Store struct {
	sqlitePath string
	loadMu     sync.Mutex
}

func NewStore(sqlitePath string) *Store {
	return &Store{sqlitePath: strings.TrimSpace(sqlitePath)}
}

func (s *Store) Load(ctx context.Context) (State, error) {
	s.loadMu.Lock()
	defer s.loadMu.Unlock()

	db, err := s.open()
	if err != nil {
		return State{}, err
	}
	defer db.Close()

	config, activeRevisionID, changed, err := loadConfig(ctx, db)
	if errors.Is(err, sql.ErrNoRows) {
		config = NormalizeConfig(DefaultConfig())
		if err := saveConfig(ctx, db, config, 0, "system"); err != nil {
			return State{}, err
		}
		activeRevisionID = 0
	} else if err != nil {
		return State{}, err
	}
	if strings.TrimSpace(config.SyncToken) == "" {
		config.SyncToken = randomToken()
		changed = true
	}
	if changed {
		if err := saveConfig(ctx, db, config, activeRevisionID, "system"); err != nil {
			return State{}, err
		}
	}
	config, activeRevisionID, err = s.applyManagedMigrations(ctx, db)
	if err != nil {
		return State{}, err
	}

	revisions, err := listRevisions(ctx, db, 30)
	if err != nil {
		return State{}, err
	}
	deployments, err := listDeployments(ctx, db, 30)
	if err != nil {
		return State{}, err
	}

	state := State{
		Config:           config,
		Catalog:          catalogApplications(config.Stack.Applications),
		ActiveRevisionID: activeRevisionID,
		Revisions:        revisions,
		Deployments:      deployments,
	}
	if activeRevisionID > 0 {
		if revision, err := getRevision(ctx, db, activeRevisionID, false); err == nil {
			state.ActiveRevision = &revision
		}
	}

	return state, nil
}

func (s *Store) applyManagedMigrations(ctx context.Context, db *sql.DB) (Config, int64, error) {
	// Load 已串行化；这里仍重新读取活动版本，确保迁移判断基于数据库
	// 中最新的 revision，而不是基于规范化和回写前的内存快照。
	config, activeRevisionID, _, err := loadConfig(ctx, db)
	if err != nil {
		return Config{}, 0, err
	}
	publishManagedMigration, err := shouldPublishManagedScrapeMigration(ctx, db, config, activeRevisionID)
	if err != nil {
		return Config{}, 0, err
	}
	publishRBACMigration, err := shouldPublishManagedStackRBACMigration(ctx, db, activeRevisionID)
	if err != nil {
		return Config{}, 0, err
	}
	if !publishManagedMigration && !publishRBACMigration {
		return config, activeRevisionID, nil
	}
	if publishRBACMigration {
		config, _, err = migrateManagedStackRBACConfig(config)
		if err != nil {
			return Config{}, 0, fmt.Errorf("migrate managed monitoring RBAC: %w", err)
		}
	}
	bundle, err := Render(config)
	if err != nil {
		return Config{}, 0, fmt.Errorf("render managed monitoring migration: %w", err)
	}
	summary := "自动迁移 Java 微服务采集任务"
	if publishRBACMigration {
		summary = "自动修复监控组件 RBAC 权限"
	}
	if publishManagedMigration && publishRBACMigration {
		summary = "自动迁移采集任务并修复监控组件 RBAC 权限"
	}
	revision, err := publishConfig(ctx, db, config, bundle, "system", summary)
	if err != nil {
		return Config{}, 0, fmt.Errorf("publish managed monitoring migration: %w", err)
	}
	return config, revision.ID, nil
}

func shouldPublishManagedStackRBACMigration(ctx context.Context, db *sql.DB, activeRevisionID int64) (bool, error) {
	if activeRevisionID <= 0 {
		return false, nil
	}
	revision, err := getRevision(ctx, db, activeRevisionID, true)
	if err != nil {
		return false, err
	}
	return stackYAMLHasLegacyNodeSubresourceRBAC(revision.StackYAML), nil
}

func (s *Store) SaveDraft(ctx context.Context, config Config, username string) (Config, error) {
	db, err := s.open()
	if err != nil {
		return Config{}, err
	}
	defer db.Close()

	current, activeRevisionID, _, err := loadConfig(ctx, db)
	if errors.Is(err, sql.ErrNoRows) {
		current = DefaultConfig()
		activeRevisionID = 0
	} else if err != nil {
		return Config{}, err
	}

	config, _ = ensureBuiltInApplicationsSeeded(config)
	config = NormalizeConfig(config)
	if strings.TrimSpace(config.SyncToken) == "" {
		config.SyncToken = firstNonEmpty(current.SyncToken, randomToken())
	}
	if err := ValidateConfig(config); err != nil {
		return Config{}, err
	}
	if err := saveConfig(ctx, db, config, activeRevisionID, username); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (s *Store) Publish(ctx context.Context, config Config, bundle Bundle, username, summary string) (Revision, error) {
	db, err := s.open()
	if err != nil {
		return Revision{}, err
	}
	defer db.Close()
	return publishConfig(ctx, db, config, bundle, username, summary)
}

func publishConfig(ctx context.Context, db *sql.DB, config Config, bundle Bundle, username, summary string) (Revision, error) {
	config, _ = ensureBuiltInApplicationsSeeded(config)
	config = NormalizeConfig(config)
	if strings.TrimSpace(config.SyncToken) == "" {
		current, _, _, loadErr := loadConfig(ctx, db)
		if loadErr == nil {
			config.SyncToken = current.SyncToken
		}
		if strings.TrimSpace(config.SyncToken) == "" {
			config.SyncToken = randomToken()
		}
	}
	if err := ValidateConfig(config); err != nil {
		return Revision{}, err
	}

	configJSON, err := json.Marshal(config)
	if err != nil {
		return Revision{}, fmt.Errorf("encode monitoring config: %w", err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Revision{}, err
	}
	defer func() { _ = tx.Rollback() }()

	version := 1
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM monitoring_revisions`).Scan(&version); err != nil {
		return Revision{}, err
	}
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, `
			INSERT INTO monitoring_revisions(
				version, status, config_json, stack_yaml, prometheus_yaml, rules_yaml,
				loki_rules_yaml, alertmanager_yaml, checksum, change_summary, created_by, created_at
			) VALUES (?, 'published', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		version, string(configJSON), bundle.StackYAML, bundle.VMAgentYAML, bundle.VMAlertRulesYAML,
		bundle.LokiRulesYAML, bundle.AlertmanagerYAML, bundle.Checksum, strings.TrimSpace(summary), normalizeUsername(username), now,
	)
	if err != nil {
		return Revision{}, err
	}
	revisionID, err := result.LastInsertId()
	if err != nil {
		return Revision{}, err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO monitoring_configs(id, config_json, active_revision_id, updated_at, updated_by)
		VALUES (1, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			config_json = excluded.config_json,
			active_revision_id = excluded.active_revision_id,
			updated_at = excluded.updated_at,
			updated_by = excluded.updated_by`,
		string(configJSON), revisionID, now, normalizeUsername(username),
	); err != nil {
		return Revision{}, err
	}

	if err := tx.Commit(); err != nil {
		return Revision{}, err
	}

	return Revision{
		ID: revisionID, Version: version, Status: "published", Checksum: bundle.Checksum,
		ChangeSummary: strings.TrimSpace(summary), CreatedBy: normalizeUsername(username), CreatedAt: now,
		StackYAML: bundle.StackYAML, VMAgentYAML: bundle.VMAgentYAML,
		VMAlertRulesYAML: bundle.VMAlertRulesYAML, LokiRulesYAML: bundle.LokiRulesYAML, AlertmanagerYAML: bundle.AlertmanagerYAML,
	}, nil
}

func (s *Store) GetRevision(ctx context.Context, id int64) (Revision, error) {
	db, err := s.open()
	if err != nil {
		return Revision{}, err
	}
	defer db.Close()
	return getRevision(ctx, db, id, true)
}

func (s *Store) GetRevisionConfig(ctx context.Context, id int64) (Config, error) {
	db, err := s.open()
	if err != nil {
		return Config{}, err
	}
	defer db.Close()

	var raw string
	if err := db.QueryRowContext(ctx, `SELECT config_json FROM monitoring_revisions WHERE id = ?`, id).Scan(&raw); err != nil {
		return Config{}, err
	}
	var config Config
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return Config{}, err
	}
	config, _ = ensureBuiltInApplicationsSeeded(config)
	return NormalizeConfig(config), nil
}

func (s *Store) ActiveBundle(ctx context.Context) (Revision, Config, error) {
	if _, err := s.Load(ctx); err != nil {
		return Revision{}, Config{}, err
	}
	db, err := s.open()
	if err != nil {
		return Revision{}, Config{}, err
	}
	defer db.Close()

	config, revisionID, _, err := loadConfig(ctx, db)
	if err != nil {
		return Revision{}, Config{}, err
	}
	if revisionID <= 0 {
		return Revision{}, Config{}, sql.ErrNoRows
	}
	revision, err := getRevision(ctx, db, revisionID, true)
	return revision, config, err
}

func (s *Store) LatestSuccessfulDeploymentRevision(ctx context.Context) (Revision, error) {
	db, err := s.open()
	if err != nil {
		return Revision{}, err
	}
	defer db.Close()

	var revisionID int64
	err = db.QueryRowContext(ctx, `
		SELECT revision_id
		FROM monitoring_deployments
		WHERE operation = 'deploy' AND status = 'success' AND revision_id IS NOT NULL
		ORDER BY id DESC
		LIMIT 1`).Scan(&revisionID)
	if err != nil {
		return Revision{}, err
	}
	return getRevision(ctx, db, revisionID, true)
}

func (s *Store) StartDeployment(ctx context.Context, revisionID int64, operation, username string) (Deployment, error) {
	db, err := s.open()
	if err != nil {
		return Deployment{}, err
	}
	defer db.Close()

	now := time.Now().UTC()
	result, err := db.ExecContext(ctx, `
		INSERT INTO monitoring_deployments(revision_id, operation, status, started_by, started_at)
		VALUES (?, ?, 'running', ?, ?)`, nullableRevisionID(revisionID), operation, normalizeUsername(username), now)
	if err != nil {
		return Deployment{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Deployment{}, err
	}
	return Deployment{ID: id, RevisionID: revisionID, Operation: operation, Status: "running", StartedBy: normalizeUsername(username), StartedAt: now}, nil
}

func (s *Store) FinishDeployment(ctx context.Context, deploymentID int64, status, summary string, details map[string]any) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	defer db.Close()

	rawDetails, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		UPDATE monitoring_deployments
		SET status = ?, summary = ?, details_json = ?, completed_at = ?
		WHERE id = ?`, status, summary, string(rawDetails), time.Now().UTC(), deploymentID)
	return err
}

func (s *Store) open() (*sql.DB, error) {
	if strings.TrimSpace(s.sqlitePath) == "" {
		return nil, fmt.Errorf("monitoring storage requires sqlite_path")
	}
	db, err := storage.OpenSQLite(s.sqlitePath)
	if err != nil {
		return nil, err
	}
	if err := storage.Migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func loadConfig(ctx context.Context, db *sql.DB) (Config, int64, bool, error) {
	var raw string
	var active sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT config_json, active_revision_id FROM monitoring_configs WHERE id = 1`).Scan(&raw, &active); err != nil {
		return Config{}, 0, false, err
	}
	var config Config
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return Config{}, 0, false, fmt.Errorf("decode monitoring config: %w", err)
	}
	config, changed := ensureBuiltInApplicationsSeeded(config)
	var jobsChanged bool
	config.VictoriaMetrics.Jobs, jobsChanged = reconcileManagedScrapeJobs(config.VictoriaMetrics.Jobs, DefaultConfig().VictoriaMetrics.Jobs)
	changed = changed || jobsChanged
	return NormalizeConfig(config), active.Int64, changed, nil
}

func shouldPublishManagedScrapeMigration(ctx context.Context, db *sql.DB, config Config, activeRevisionID int64) (bool, error) {
	if activeRevisionID <= 0 || !usesManagedMicroserviceScrapeJob(config) {
		return false, nil
	}
	var updatedBy string
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(updated_by, '') FROM monitoring_configs WHERE id = 1`).Scan(&updatedBy); err != nil {
		return false, err
	}
	if strings.TrimSpace(updatedBy) != "system" {
		return false, nil
	}
	revision, err := getRevision(ctx, db, activeRevisionID, true)
	if err != nil {
		return false, err
	}
	return vmagentYAMLHasLegacyMicroserviceJob(revision.VMAgentYAML), nil
}

func usesManagedMicroserviceScrapeJob(config Config) bool {
	for _, job := range config.VictoriaMetrics.Jobs {
		if job.ID != "spring-boot-microservices" && job.Name != "spring-boot-microservices" {
			continue
		}
		return job.Type == "kubernetes_pods" &&
			job.AppLabel == "app" &&
			job.AppPattern == `^jt-.*` &&
			job.PortNumber == 8080 &&
			job.ExtraLabels["workload_type"] == "microservice" &&
			job.ExtraLabels["category"] == "microservice"
	}
	return false
}

func saveConfig(ctx context.Context, db *sql.DB, config Config, activeRevisionID int64, username string) error {
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO monitoring_configs(id, config_json, active_revision_id, updated_at, updated_by)
		VALUES (1, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			config_json = excluded.config_json,
			active_revision_id = excluded.active_revision_id,
			updated_at = excluded.updated_at,
			updated_by = excluded.updated_by`,
		string(raw), nullableRevisionID(activeRevisionID), time.Now().UTC(), normalizeUsername(username),
	)
	return err
}

func listRevisions(ctx context.Context, db *sql.DB, limit int) ([]Revision, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, version, status, checksum, COALESCE(change_summary, ''), created_by, created_at
		FROM monitoring_revisions ORDER BY version DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Revision, 0)
	for rows.Next() {
		var item Revision
		if err := rows.Scan(&item.ID, &item.Version, &item.Status, &item.Checksum, &item.ChangeSummary, &item.CreatedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func getRevision(ctx context.Context, db *sql.DB, id int64, includeYAML bool) (Revision, error) {
	item := Revision{}
	if includeYAML {
		err := db.QueryRowContext(ctx, `
			SELECT id, version, status, checksum, COALESCE(change_summary, ''), created_by, created_at,
			       stack_yaml, prometheus_yaml, rules_yaml, loki_rules_yaml, alertmanager_yaml
			FROM monitoring_revisions WHERE id = ?`, id).Scan(
			&item.ID, &item.Version, &item.Status, &item.Checksum, &item.ChangeSummary, &item.CreatedBy, &item.CreatedAt,
			&item.StackYAML, &item.VMAgentYAML, &item.VMAlertRulesYAML, &item.LokiRulesYAML, &item.AlertmanagerYAML,
		)
		return item, err
	}
	err := db.QueryRowContext(ctx, `
		SELECT id, version, status, checksum, COALESCE(change_summary, ''), created_by, created_at
		FROM monitoring_revisions WHERE id = ?`, id).Scan(
		&item.ID, &item.Version, &item.Status, &item.Checksum, &item.ChangeSummary, &item.CreatedBy, &item.CreatedAt,
	)
	return item, err
}

func listDeployments(ctx context.Context, db *sql.DB, limit int) ([]Deployment, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, COALESCE(revision_id, 0), operation, status, COALESCE(summary, ''),
		       COALESCE(details_json, '{}'), started_by, started_at, completed_at
		FROM monitoring_deployments ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Deployment, 0)
	for rows.Next() {
		var item Deployment
		var detailsRaw string
		var completed sql.NullTime
		if err := rows.Scan(&item.ID, &item.RevisionID, &item.Operation, &item.Status, &item.Summary, &detailsRaw, &item.StartedBy, &item.StartedAt, &completed); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(detailsRaw), &item.Details)
		if item.Details == nil {
			item.Details = map[string]any{}
		}
		if completed.Valid {
			value := completed.Time
			item.CompletedAt = &value
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func normalizeUsername(value string) string {
	return firstNonEmpty(strings.TrimSpace(value), "system")
}

func nullableRevisionID(value int64) any {
	if value <= 0 {
		return nil
	}
	return value
}
