package impl

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"alert-forwarder/internal/storage"
)

type localHistoryData struct {
	AlertSummary AlertSummary
	Apps         map[string]WorkloadStatus
	Issues       []IssueItem
}

func (c *Collector) collectLocalHistory(ctx context.Context, req normalizedRequest) (localHistoryData, error) {
	if c == nil || c.cfg == nil {
		return localHistoryData{}, fmt.Errorf("config is required")
	}

	sqlitePath := strings.TrimSpace(c.cfg.Storage.SQLitePath)
	if sqlitePath == "" {
		return localHistoryData{}, fmt.Errorf("storage.sqlite_path is required")
	}

	db, err := storage.OpenSQLite(sqlitePath)
	if err != nil {
		return localHistoryData{}, fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		return localHistoryData{}, fmt.Errorf("migrate sqlite: %w", err)
	}

	data := localHistoryData{
		Apps: make(map[string]WorkloadStatus),
	}

	if err := c.queryLocalAlertCounts(ctx, db, req, &data.AlertSummary); err != nil {
		return localHistoryData{}, err
	}
	if err := c.queryLocalTopRules(ctx, db, req, &data.AlertSummary); err != nil {
		return localHistoryData{}, err
	}
	if err := c.queryLocalHighlightedAlerts(ctx, db, req, &data.AlertSummary, data.Apps, &data.Issues); err != nil {
		return localHistoryData{}, err
	}

	return data, nil
}

func (c *Collector) queryLocalAlertCounts(ctx context.Context, db *sql.DB, req normalizedRequest, summary *AlertSummary) error {
	if summary == nil {
		return nil
	}

	row := db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			SUM(CASE WHEN status = 'firing' THEN 1 ELSE 0 END),
			SUM(CASE WHEN status = 'resolved' THEN 1 ELSE 0 END)
		FROM alert_events
		WHERE created_at >= ? AND created_at < ? AND (? = '' OR namespace = ?)
	`, req.Start.UTC(), req.End.UTC(), req.Namespace, req.Namespace)

	var firing sql.NullInt64
	var resolved sql.NullInt64
	if err := row.Scan(&summary.TotalAlerts, &firing, &resolved); err != nil {
		return fmt.Errorf("query local alert counts: %w", err)
	}
	if firing.Valid {
		summary.FiringAlerts = int(firing.Int64)
	}
	if resolved.Valid {
		summary.ResolvedAlerts = int(resolved.Int64)
	}
	return nil
}

func (c *Collector) queryLocalTopRules(ctx context.Context, db *sql.DB, req normalizedRequest, summary *AlertSummary) error {
	rows, err := db.QueryContext(ctx, `
		SELECT COALESCE(alertname, ''), COUNT(*)
		FROM alert_events
		WHERE created_at >= ? AND created_at < ? AND (? = '' OR namespace = ?)
		GROUP BY COALESCE(alertname, '')
		ORDER BY COUNT(*) DESC, COALESCE(alertname, '') ASC
		LIMIT 5
	`, req.Start.UTC(), req.End.UTC(), req.Namespace, req.Namespace)
	if err != nil {
		return fmt.Errorf("query local top rules: %w", err)
	}
	defer rows.Close()

	summary.TopRules = make([]AlertRuleCount, 0, 5)
	for rows.Next() {
		var item AlertRuleCount
		if err := rows.Scan(&item.RuleName, &item.Count); err != nil {
			return fmt.Errorf("scan local top rule: %w", err)
		}
		if strings.TrimSpace(item.RuleName) == "" {
			item.RuleName = "未命名规则"
		}
		summary.TopRules = append(summary.TopRules, item)
	}
	return rows.Err()
}

func (c *Collector) queryLocalHighlightedAlerts(
	ctx context.Context,
	db *sql.DB,
	req normalizedRequest,
	summary *AlertSummary,
	apps map[string]WorkloadStatus,
	issues *[]IssueItem,
) error {
	rows, err := db.QueryContext(ctx, `
		SELECT
			COALESCE(alertname, ''),
			COALESCE(level, ''),
			COALESCE(status, ''),
			COALESCE(namespace, ''),
			COALESCE(app, ''),
			COALESCE(summary, ''),
			MAX(created_at) AS updated_at,
			MIN(COALESCE(starts_at, created_at)) AS started_at
		FROM alert_events
		WHERE created_at >= ? AND created_at < ? AND (? = '' OR namespace = ?)
		GROUP BY COALESCE(alertname, ''), COALESCE(level, ''), COALESCE(status, ''), COALESCE(namespace, ''), COALESCE(app, ''), COALESCE(summary, '')
		ORDER BY CASE WHEN status = 'firing' THEN 0 ELSE 1 END, updated_at DESC
		LIMIT 10
	`, req.Start.UTC(), req.End.UTC(), req.Namespace, req.Namespace)
	if err != nil {
		return fmt.Errorf("query local highlighted alerts: %w", err)
	}
	defer rows.Close()

	summary.HighlightedRows = make([]AlertHighlight, 0, 10)
	for rows.Next() {
		var item AlertHighlight
		var updatedAtRaw sql.NullString
		var startedAtRaw sql.NullString
		if err := rows.Scan(
			&item.AlertName,
			&item.Level,
			&item.Status,
			&item.Namespace,
			&item.App,
			&item.Summary,
			&updatedAtRaw,
			&startedAtRaw,
		); err != nil {
			return fmt.Errorf("scan local highlighted alert: %w", err)
		}
		item.UpdatedAt = parseSQLiteTimeString(updatedAtRaw.String)
		item.StartedAt = parseSQLiteTimeString(startedAtRaw.String)
		item.AlertName = firstNonEmpty(item.AlertName, "未命名告警")
		item.Advice = defaultAdvice(item.AlertName, item.Status)
		summary.HighlightedRows = append(summary.HighlightedRows, item)

		if strings.TrimSpace(item.App) != "" {
			status := statusHealthy
			if strings.EqualFold(item.Status, "firing") {
				status = statusUnhealthy
			} else if strings.EqualFold(item.Level, "warning") {
				status = statusAttention
			}

			current := apps[item.App]
			current.Name = item.App
			current.Status = worseStatus(current.Status, status)
			current.Summary = mergeSummary(current.Summary, item.Summary)
			current.LastAlertStatus = item.Status
			current.Source = firstNonEmpty(current.Source, "local_history")
			apps[item.App] = current
		}

		if strings.EqualFold(item.Status, "firing") {
			*issues = append(*issues, IssueItem{
				Title:       item.AlertName,
				ImpactScope: strings.TrimSpace(firstNonEmpty(item.Namespace+" / "+item.App, item.Namespace, item.App, "告警链路")),
				Status:      "待处理",
				Advice:      item.Advice,
				Source:      "local_history",
			})
		}
	}

	return rows.Err()
}

func applyLocalHistory(report *InspectionReport, data localHistoryData) {
	if report == nil {
		return
	}

	report.AlertSummary = data.AlertSummary
	localApps := make([]WorkloadStatus, 0, len(data.Apps))
	for _, item := range data.Apps {
		localApps = append(localApps, item)
	}
	report.Microservices = mergeWorkloads(report.Microservices, localApps)
	report.Issues = append(report.Issues, data.Issues...)

	if len(data.Apps) == 0 {
		report.FallbackNotes = append(report.FallbackNotes, "本地历史未识别到业务应用名称，后续将优先依赖 VictoriaMetrics 采集数据。")
	}
}
