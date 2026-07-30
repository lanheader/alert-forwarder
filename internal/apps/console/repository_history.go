package console

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/storage"
)

var errHistoryNotFound = errors.New("history record not found")

type historyRepository struct {
	sqlitePath string
}

type historyPageData struct {
	Alerts     []historyEntry
	AlertTotal int
	Tests      []historyTestMessage
	TestTotal  int
}

type historyEntry struct {
	ID         int64
	CreatedAt  time.Time
	ConfigID   string
	ConfigName string
	AlertName  string
	Level      string
	Status     string
	App        string
	Instance   string
	Summary    string
	Channels   []string
	Results    []string
}

type historyTestMessage struct {
	ID           int64
	CreatedAt    time.Time
	Provider     string
	ReceiverName string
	TestTitle    string
	TestContent  string
	MockLevel    string
	MockStatus   string
	Success      bool
	ErrorMessage string
}

type historyDeliveryAttempt struct {
	DeliveredAt         time.Time
	Provider            string
	ReceiverName        string
	Success             bool
	ErrorMessage        string
	ProviderPayloadJSON string
}

type historyDetail struct {
	ID             int64
	RequestID      string
	CreatedAt      time.Time
	Source         string
	ConfigID       string
	ConfigName     string
	AlertName      string
	Level          string
	Status         string
	Cluster        string
	Namespace      string
	App            string
	Instance       string
	Summary        string
	Description    string
	StartsAt       time.Time
	EndsAt         time.Time
	GeneratorURL   string
	RawPayloadJSON string
	Attempts       []historyDeliveryAttempt
}

func newHistoryRepository(sqlitePath string) *historyRepository {
	return &historyRepository{sqlitePath: strings.TrimSpace(sqlitePath)}
}

func (r *historyRepository) listPageData(
	ctx context.Context,
	filters historyFilterInput,
	alertLimit int,
	alertOffset int,
	testLimit int,
	testOffset int,
) (historyPageData, error) {
	if r == nil || r.sqlitePath == "" {
		return historyPageData{}, nil
	}
	if alertLimit <= 0 {
		alertLimit = 20
	}
	if testLimit <= 0 {
		testLimit = 20
	}

	db, err := r.openDB()
	if err != nil {
		return historyPageData{}, err
	}
	defer db.Close()

	alertTotal, err := queryAlertHistoryCount(ctx, db, filters)
	if err != nil {
		return historyPageData{}, err
	}
	testTotal, err := queryTestMessageHistoryCount(ctx, db, filters)
	if err != nil {
		return historyPageData{}, err
	}

	alerts, err := queryAlertHistoryList(ctx, db, filters, alertLimit, alertOffset)
	if err != nil {
		return historyPageData{}, err
	}
	tests, err := queryTestMessageHistoryList(ctx, db, filters, testLimit, testOffset)
	if err != nil {
		return historyPageData{}, err
	}

	return historyPageData{
		Alerts:     alerts,
		AlertTotal: alertTotal,
		Tests:      tests,
		TestTotal:  testTotal,
	}, nil
}

func (r *historyRepository) openDB() (*sql.DB, error) {
	db, err := storage.OpenSQLite(r.sqlitePath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if err := storage.Migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}

	return db, nil
}

func queryAlertHistoryList(ctx context.Context, db *sql.DB, filters historyFilterInput, limit int, offset int) ([]historyEntry, error) {
	whereClause, args := buildAlertHistoryWhere(filters)
	args = append(args, limit, offset)
	rows, err := db.QueryContext(ctx, `
		SELECT
			ae.id,
			ae.created_at,
			COALESCE(ae.config_id, ''),
			COALESCE(ae.config_name, ''),
			COALESCE(ae.alertname, ''),
			ae.level,
			ae.status,
			COALESCE(ae.app, ''),
			COALESCE(ae.instance, ''),
			COALESCE(ae.summary, ''),
			COALESCE(da.provider, ''),
			COALESCE(da.receiver_name, ''),
			COALESCE(da.success, 0),
			COALESCE(da.error_message, '')
		FROM (
			SELECT id, created_at, config_id, config_name, alertname, level, status, app, instance, summary
			FROM alert_events
`+whereClause+`
			ORDER BY created_at DESC, id DESC
			LIMIT ? OFFSET ?
		) ae
		LEFT JOIN delivery_attempts da ON da.alert_event_id = ae.id
		ORDER BY ae.created_at DESC, ae.id DESC, da.delivered_at ASC, da.id ASC
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("query history list: %w", err)
	}
	defer rows.Close()

	entries := make([]historyEntry, 0, limit)
	indexByID := make(map[int64]int, limit)
	channelSeen := make(map[int64]map[string]struct{}, limit)
	resultSeen := make(map[int64]map[string]struct{}, limit)

	for rows.Next() {
		var (
			id           int64
			createdAt    time.Time
			configID     string
			configName   string
			alertName    string
			level        string
			status       string
			app          string
			instance     string
			summary      string
			provider     string
			receiverName string
			success      int
			errorMessage string
		)

		if err := rows.Scan(
			&id,
			&createdAt,
			&configID,
			&configName,
			&alertName,
			&level,
			&status,
			&app,
			&instance,
			&summary,
			&provider,
			&receiverName,
			&success,
			&errorMessage,
		); err != nil {
			return nil, fmt.Errorf("scan history list row: %w", err)
		}

		entryIdx, ok := indexByID[id]
		if !ok {
			entryIdx = len(entries)
			indexByID[id] = entryIdx
			channelSeen[id] = make(map[string]struct{})
			resultSeen[id] = make(map[string]struct{})
			entries = append(entries, historyEntry{
				ID:         id,
				CreatedAt:  createdAt.UTC(),
				ConfigID:   configID,
				ConfigName: configName,
				AlertName:  alertName,
				Level:      level,
				Status:     status,
				App:        app,
				Instance:   instance,
				Summary:    summary,
			})
		}

		if strings.TrimSpace(provider) == "" || strings.TrimSpace(receiverName) == "" {
			continue
		}

		channelText := fmt.Sprintf("%s (%s)", receiverName, provider)
		if _, exists := channelSeen[id][channelText]; !exists {
			channelSeen[id][channelText] = struct{}{}
			entries[entryIdx].Channels = append(entries[entryIdx].Channels, channelText)
		}

		resultText := fmt.Sprintf("%s: success", receiverName)
		if success == 0 {
			resultText = fmt.Sprintf("%s: %s", receiverName, firstNonEmpty(errorMessage, "failed"))
		}
		if _, exists := resultSeen[id][resultText]; !exists {
			resultSeen[id][resultText] = struct{}{}
			entries[entryIdx].Results = append(entries[entryIdx].Results, resultText)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate history list rows: %w", err)
	}

	return entries, nil
}

func queryTestMessageHistoryList(ctx context.Context, db *sql.DB, filters historyFilterInput, limit int, offset int) ([]historyTestMessage, error) {
	whereClause, args := buildTestMessageHistoryWhere(filters)
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, `
		SELECT
			id,
			created_at,
			COALESCE(provider, ''),
			COALESCE(receiver_name, ''),
			COALESCE(test_title, ''),
			COALESCE(test_content, ''),
			COALESCE(mock_level, ''),
			COALESCE(mock_status, ''),
			COALESCE(success, 0),
			COALESCE(error_message, '')
		FROM test_messages
`+whereClause+`
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("query test message history list: %w", err)
	}
	defer rows.Close()

	records := make([]historyTestMessage, 0, limit)
	for rows.Next() {
		var (
			record  historyTestMessage
			success int
		)

		if err := rows.Scan(
			&record.ID,
			&record.CreatedAt,
			&record.Provider,
			&record.ReceiverName,
			&record.TestTitle,
			&record.TestContent,
			&record.MockLevel,
			&record.MockStatus,
			&success,
			&record.ErrorMessage,
		); err != nil {
			return nil, fmt.Errorf("scan test history row: %w", err)
		}

		record.CreatedAt = record.CreatedAt.UTC()
		record.Success = success == 1
		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate test history rows: %w", err)
	}

	return records, nil
}

func queryAlertHistoryCount(ctx context.Context, db *sql.DB, filters historyFilterInput) (int, error) {
	whereClause, args := buildAlertHistoryWhere(filters)
	var count int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM alert_events`+whereClause, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("query history count: %w", err)
	}
	return count, nil
}

func queryTestMessageHistoryCount(ctx context.Context, db *sql.DB, filters historyFilterInput) (int, error) {
	whereClause, args := buildTestMessageHistoryWhere(filters)
	var count int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM test_messages`+whereClause, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("query test history count: %w", err)
	}
	return count, nil
}

func (r *historyRepository) get(ctx context.Context, id int64) (historyDetail, error) {
	if r == nil || r.sqlitePath == "" {
		return historyDetail{}, errHistoryNotFound
	}

	db, err := r.openDB()
	if err != nil {
		return historyDetail{}, err
	}
	defer db.Close()

	detail, err := queryHistoryDetail(ctx, db, id)
	if err != nil {
		return historyDetail{}, err
	}

	attempts, err := queryHistoryAttempts(ctx, db, id)
	if err != nil {
		return historyDetail{}, err
	}
	detail.Attempts = attempts

	return detail, nil
}

func queryHistoryDetail(ctx context.Context, db *sql.DB, id int64) (historyDetail, error) {
	var detail historyDetail
	var startsAt sql.NullTime
	var endsAt sql.NullTime
	err := db.QueryRowContext(ctx, `
		SELECT
			id,
			request_id,
			created_at,
			source,
			COALESCE(config_id, ''),
			COALESCE(config_name, ''),
			COALESCE(alertname, ''),
			level,
			status,
			COALESCE(cluster_name, ''),
			COALESCE(namespace, ''),
			COALESCE(app, ''),
			COALESCE(instance, ''),
			COALESCE(summary, ''),
			COALESCE(description, ''),
			starts_at,
			ends_at,
			COALESCE(generator_url, ''),
			raw_payload_json
		FROM alert_events
		WHERE id = ?
	`, id).Scan(
		&detail.ID,
		&detail.RequestID,
		&detail.CreatedAt,
		&detail.Source,
		&detail.ConfigID,
		&detail.ConfigName,
		&detail.AlertName,
		&detail.Level,
		&detail.Status,
		&detail.Cluster,
		&detail.Namespace,
		&detail.App,
		&detail.Instance,
		&detail.Summary,
		&detail.Description,
		&startsAt,
		&endsAt,
		&detail.GeneratorURL,
		&detail.RawPayloadJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return historyDetail{}, errHistoryNotFound
	}
	if err != nil {
		return historyDetail{}, fmt.Errorf("query history detail: %w", err)
	}

	detail.CreatedAt = detail.CreatedAt.UTC()
	if startsAt.Valid {
		detail.StartsAt = startsAt.Time.UTC()
	}
	if endsAt.Valid {
		detail.EndsAt = endsAt.Time.UTC()
	}

	return detail, nil
}

func (r *historyRepository) hitCountsByConfig(ctx context.Context) (map[string]int, error) {
	if r == nil || r.sqlitePath == "" {
		return map[string]int{}, nil
	}

	db, err := r.openDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `
		SELECT
			COALESCE(NULLIF(config_id, ''), ?),
			COUNT(*)
		FROM alert_events
		GROUP BY COALESCE(NULLIF(config_id, ''), ?)
	`, runtimecfg.DefaultAlertConfigID, runtimecfg.DefaultAlertConfigID)
	if err != nil {
		return nil, fmt.Errorf("query config hit counts: %w", err)
	}
	defer rows.Close()

	result := make(map[string]int)
	for rows.Next() {
		var configID string
		var hitCount int
		if err := rows.Scan(&configID, &hitCount); err != nil {
			return nil, fmt.Errorf("scan config hit count: %w", err)
		}
		result[strings.TrimSpace(configID)] = hitCount
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate config hit counts: %w", err)
	}

	return result, nil
}

func queryHistoryAttempts(ctx context.Context, db *sql.DB, id int64) ([]historyDeliveryAttempt, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT
			provider,
			receiver_name,
			success,
			COALESCE(error_message, ''),
			COALESCE(provider_payload_json, ''),
			delivered_at
		FROM delivery_attempts
		WHERE alert_event_id = ?
		ORDER BY delivered_at ASC, id ASC
	`, id)
	if err != nil {
		return nil, fmt.Errorf("query delivery attempts: %w", err)
	}
	defer rows.Close()

	attempts := make([]historyDeliveryAttempt, 0)
	for rows.Next() {
		var (
			attempt historyDeliveryAttempt
			success int
		)

		if err := rows.Scan(
			&attempt.Provider,
			&attempt.ReceiverName,
			&success,
			&attempt.ErrorMessage,
			&attempt.ProviderPayloadJSON,
			&attempt.DeliveredAt,
		); err != nil {
			return nil, fmt.Errorf("scan delivery attempt row: %w", err)
		}

		attempt.Success = success == 1
		attempt.DeliveredAt = attempt.DeliveredAt.UTC()
		attempts = append(attempts, attempt)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delivery attempt rows: %w", err)
	}

	return attempts, nil
}

func buildAlertHistoryWhere(filters historyFilterInput) (string, []any) {
	clauses := make([]string, 0, 8)
	args := make([]any, 0, 8)

	if start, ok := parseHistoryDate(filters.StartDate, false); ok {
		clauses = append(clauses, "created_at >= ?")
		args = append(args, start)
	}
	if end, ok := parseHistoryDate(filters.EndDate, true); ok {
		clauses = append(clauses, "created_at < ?")
		args = append(args, end)
	}
	if filters.Status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, filters.Status)
	}
	if filters.Level != "" {
		clauses = append(clauses, "level = ?")
		args = append(args, filters.Level)
	}
	if filters.AlertName != "" {
		clauses = append(clauses, "COALESCE(alertname, '') LIKE ?")
		args = append(args, "%"+filters.AlertName+"%")
	}
	if filters.App != "" {
		clauses = append(clauses, "COALESCE(app, '') LIKE ?")
		args = append(args, "%"+filters.App+"%")
	}
	if filters.Receiver != "" {
		clauses = append(clauses, "EXISTS (SELECT 1 FROM delivery_attempts da_filter WHERE da_filter.alert_event_id = alert_events.id AND da_filter.receiver_name = ?)")
		args = append(args, filters.Receiver)
	}
	if filters.Result == "success" {
		clauses = append(clauses, "EXISTS (SELECT 1 FROM delivery_attempts da_filter WHERE da_filter.alert_event_id = alert_events.id AND da_filter.success = 1)")
	}
	if filters.Result == "failed" {
		clauses = append(clauses, "EXISTS (SELECT 1 FROM delivery_attempts da_filter WHERE da_filter.alert_event_id = alert_events.id AND da_filter.success = 0)")
	}

	if len(clauses) == 0 {
		return "", args
	}

	return "\n\t\t\tWHERE " + strings.Join(clauses, "\n\t\t\t  AND "), args
}

func buildTestMessageHistoryWhere(filters historyFilterInput) (string, []any) {
	clauses := make([]string, 0, 8)
	args := make([]any, 0, 8)

	if start, ok := parseHistoryDate(filters.StartDate, false); ok {
		clauses = append(clauses, "created_at >= ?")
		args = append(args, start)
	}
	if end, ok := parseHistoryDate(filters.EndDate, true); ok {
		clauses = append(clauses, "created_at < ?")
		args = append(args, end)
	}
	if filters.Status != "" {
		clauses = append(clauses, "COALESCE(mock_status, '') = ?")
		args = append(args, filters.Status)
	}
	if filters.Level != "" {
		clauses = append(clauses, "COALESCE(mock_level, '') = ?")
		args = append(args, filters.Level)
	}
	if filters.AlertName != "" {
		clauses = append(clauses, "(COALESCE(test_title, '') LIKE ? OR COALESCE(test_content, '') LIKE ?)")
		args = append(args, "%"+filters.AlertName+"%", "%"+filters.AlertName+"%")
	}
	if filters.Receiver != "" {
		clauses = append(clauses, "receiver_name = ?")
		args = append(args, filters.Receiver)
	}
	if filters.Result == "success" {
		clauses = append(clauses, "success = 1")
	}
	if filters.Result == "failed" {
		clauses = append(clauses, "success = 0")
	}

	if len(clauses) == 0 {
		return "", args
	}

	return "\n\t\tWHERE " + strings.Join(clauses, "\n\t\t  AND "), args
}

func parseHistoryDate(raw string, exclusiveEnd bool) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}

	loc := time.FixedZone("CST", 8*60*60)
	parsed, err := time.ParseInLocation("2006-01-02", raw, loc)
	if err != nil {
		return time.Time{}, false
	}
	if exclusiveEnd {
		parsed = parsed.AddDate(0, 0, 1)
	}

	return parsed.UTC(), true
}
