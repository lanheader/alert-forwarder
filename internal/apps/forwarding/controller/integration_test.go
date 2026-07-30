package controller_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"alert-forwarder/internal/apps/forwarding/controller"
	"alert-forwarder/internal/apps/forwarding/service"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/storage"

	"golang.org/x/crypto/bcrypt"
)

type feishuCall struct {
	Receiver config.ReceiverConfig
	Payload  map[string]any
}

type emailCall struct {
	Receiver config.ReceiverConfig
	Payload  map[string]any
}

type recordingFeishuSender struct {
	calls []feishuCall
	err   error
}

func (s *recordingFeishuSender) Send(_ context.Context, receiver config.ReceiverConfig, payload map[string]any) error {
	s.calls = append(s.calls, feishuCall{
		Receiver: receiver,
		Payload:  cloneAnyMap(payload),
	})
	return s.err
}

type recordingEmailSender struct {
	calls []emailCall
	err   error
}

func (s *recordingEmailSender) Send(_ context.Context, receiver config.ReceiverConfig, payload map[string]any) error {
	s.calls = append(s.calls, emailCall{
		Receiver: receiver,
		Payload:  cloneAnyMap(payload),
	})
	return s.err
}

func TestPrometheusAlertEndpointUsesRealServiceOrchestration(t *testing.T) {
	cfg := integrationConfig()
	var logBuffer bytes.Buffer
	logger := logging.New(&logBuffer)
	feishuSender := &recordingFeishuSender{}
	emailSender := &recordingEmailSender{}

	service := service.New(
		cfg,
		service.WithLogger(logger),
		service.WithFeishuSender(feishuSender),
		service.WithEmailSender(emailSender),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logger))

	reqBody := map[string]any{
		"receiver": "default",
		"status":   "firing",
		"commonLabels": map[string]string{
			"alertname": "AlertForwarderSmokeTest",
			"severity":  "critical",
			"cluster":   "dev-cluster",
		},
		"commonAnnotations": map[string]string{
			"summary":     "development smoke test from alert-forwarder",
			"description": "verifies real HTTP-to-service orchestration",
		},
		"alerts": []map[string]any{
			{
				"status": "firing",
				"labels": map[string]string{
					"alertname": "AlertForwarderSmokeTest",
					"severity":  "critical",
					"instance":  "dev-node-01",
				},
				"annotations": map[string]string{
					"summary":     "development smoke test from alert-forwarder",
					"description": "verifies real HTTP-to-service orchestration",
				},
				"startsAt":     "2026-07-20T09:00:00Z",
				"generatorURL": "https://prometheus.example/graph?g0.expr=up",
			},
		},
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/prometheusalert?type=fs&fsurl=https://secret.example/hook/dev", bytes.NewReader(data))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var response struct {
		Status    string         `json:"status"`
		Received  int            `json:"received"`
		Delivered map[string]int `json:"delivered"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}
	if response.Status != "ok" {
		t.Fatalf("expected status ok, got %q", response.Status)
	}
	if response.Received != 1 {
		t.Fatalf("expected received 1, got %d", response.Received)
	}
	if response.Delivered["feishu"] != 1 || response.Delivered["email"] != 1 {
		t.Fatalf("expected one delivery per provider, got %#v", response.Delivered)
	}

	requestID := rec.Header().Get("X-Request-Id")
	if strings.TrimSpace(requestID) == "" {
		t.Fatalf("expected X-Request-Id header to be set")
	}

	if len(feishuSender.calls) != 1 {
		t.Fatalf("expected 1 feishu call, got %d", len(feishuSender.calls))
	}
	if len(emailSender.calls) != 1 {
		t.Fatalf("expected 1 email call, got %d", len(emailSender.calls))
	}

	feishuJSON, err := json.Marshal(feishuSender.calls[0].Payload)
	if err != nil {
		t.Fatalf("Marshal feishu payload returned error: %v", err)
	}
	if !bytes.Contains(feishuJSON, []byte("development smoke test from alert-forwarder")) {
		t.Fatalf("expected feishu payload to include rendered summary, got %s", feishuJSON)
	}

	subject, _ := emailSender.calls[0].Payload["subject"].(string)
	html, _ := emailSender.calls[0].Payload["html"].(string)
	if !strings.Contains(subject, "【严重告警】") {
		t.Fatalf("expected rendered email subject, got %q", subject)
	}
	if !strings.Contains(html, "development smoke test from alert-forwarder") {
		t.Fatalf("expected rendered email html to include summary")
	}

	logEntries := decodeLogEntries(t, logBuffer.String())
	if len(logEntries) < 2 {
		t.Fatalf("expected at least 2 log entries, got %d", len(logEntries))
	}
	if strings.Contains(logBuffer.String(), "https://secret.example/hook/dev") {
		t.Fatalf("expected logs to avoid echoing legacy query param values")
	}

	var foundLegacyLog bool
	var foundProcessedLog bool
	for _, entry := range logEntries {
		if entry["request_id"] != requestID {
			continue
		}
		switch entry["msg"] {
		case "legacy query params ignored":
			foundLegacyLog = true
			params, _ := entry["params"].([]any)
			if len(params) != 2 || params[0] != "fsurl" || params[1] != "type" {
				t.Fatalf("expected legacy params to be logged by name only, got %#v", entry["params"])
			}
		case "alert request processed":
			foundProcessedLog = true
			delivered, _ := entry["delivered"].(map[string]any)
			if delivered["feishu"] != float64(1) || delivered["email"] != float64(1) {
				t.Fatalf("expected processed log to include delivered counts, got %#v", delivered)
			}
		}
	}

	if !foundLegacyLog {
		t.Fatalf("expected legacy query params log entry")
	}
	if !foundProcessedLog {
		t.Fatalf("expected processed request log entry")
	}
}

func TestPrometheusAlertEndpointShapesPartialFailureSummary(t *testing.T) {
	cfg := integrationConfig()
	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithFeishuSender(&recordingFeishuSender{}),
		service.WithEmailSender(&recordingEmailSender{err: errWithSecret("smtp send failed")}),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logging.New(&bytes.Buffer{})))

	rec := performAlertRequest(t, handler, "/prometheusalert", "critical")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var response struct {
		Status    string         `json:"status"`
		Received  int            `json:"received"`
		Delivered map[string]int `json:"delivered"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}

	if response.Status != "ok" {
		t.Fatalf("expected status ok, got %q", response.Status)
	}
	if response.Received != 1 {
		t.Fatalf("expected received 1, got %d", response.Received)
	}
	if response.Delivered["feishu"] != 1 {
		t.Fatalf("expected feishu success count 1, got %#v", response.Delivered)
	}
	if _, ok := response.Delivered["email"]; ok {
		t.Fatalf("expected failed email channel to be absent from delivered summary, got %#v", response.Delivered)
	}
}

func TestPrometheusAlertEndpointFailsClosedWhenAllSelectedDeliveriesFail(t *testing.T) {
	cfg := integrationConfig()
	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithFeishuSender(&recordingFeishuSender{err: errWithSecret("feishu send failed")}),
		service.WithEmailSender(&recordingEmailSender{err: errWithSecret("smtp send failed")}),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logging.New(&bytes.Buffer{})))

	rec := performAlertRequest(t, handler, "/prometheusalert", "critical")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "all selected downstream deliveries failed") {
		t.Fatalf("expected full failure error body, got %q", rec.Body.String())
	}
}

func TestMetricsEndpointExposesAlertForwarderMetrics(t *testing.T) {
	cfg := integrationConfig()
	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithFeishuSender(&recordingFeishuSender{}),
		service.WithEmailSender(&recordingEmailSender{}),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logging.New(&bytes.Buffer{})))

	alertRec := performAlertRequest(t, handler, "/prometheusalert", "critical")
	if alertRec.Code != http.StatusOK {
		t.Fatalf("expected alert request 200, got %d", alertRec.Code)
	}

	metricsReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsRec := httptest.NewRecorder()
	handler.ServeHTTP(metricsRec, metricsReq)

	if metricsRec.Code != http.StatusOK {
		t.Fatalf("expected metrics 200, got %d", metricsRec.Code)
	}

	body := metricsRec.Body.String()
	for _, metricName := range []string{
		"alert_forwarder_requests_total",
		"alert_forwarder_alerts_total",
		"alert_forwarder_notifications_total",
		"alert_forwarder_notification_failures_total",
		"alert_forwarder_request_duration_seconds",
	} {
		if !strings.Contains(body, metricName) {
			t.Fatalf("expected metrics body to contain %q", metricName)
		}
	}
}

func TestPrometheusAlertEndpointRedactsDeliveryErrorsInLogs(t *testing.T) {
	cfg := integrationConfig()
	cfg.Routing.DefaultReceivers = []string{"ops_feishu"}
	cfg.Receivers["ops_feishu"] = config.ReceiverConfig{
		Type:    "feishu",
		Webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/secret-token",
		Secret:  "super-secret",
	}

	var logBuffer bytes.Buffer
	logger := logging.New(&logBuffer)
	service := service.New(
		cfg,
		service.WithLogger(logger),
		service.WithFeishuSender(&recordingFeishuSender{
			err: errWithSecret(`send feishu request: Post "https://open.feishu.cn/open-apis/bot/v2/hook/secret-token": context deadline exceeded (secret=super-secret)`),
		}),
		service.WithEmailSender(&recordingEmailSender{}),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logger))

	data, err := json.Marshal(map[string]any{
		"receiver": "default",
		"status":   "firing",
		"commonLabels": map[string]string{
			"severity": "info",
		},
		"alerts": []map[string]any{
			{
				"status": "firing",
				"labels": map[string]string{
					"severity": "info",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/prometheusalert", bytes.NewReader(data))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if strings.Contains(logBuffer.String(), "secret-token") || strings.Contains(logBuffer.String(), "super-secret") {
		t.Fatalf("expected sensitive values to be redacted, got logs %s", logBuffer.String())
	}
	if !strings.Contains(logBuffer.String(), "open.feishu.cn") {
		t.Fatalf("expected sanitized host context in logs, got %s", logBuffer.String())
	}
}

func TestServiceHandlePersistsAlertAndDeliveryAttempts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "integration-history.db")
	cfg := integrationConfig()
	cfg.Storage = config.StorageConfig{
		SQLitePath:           dbPath,
		RetentionDaysDefault: 15,
	}

	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithFeishuSender(&recordingFeishuSender{}),
		service.WithEmailSender(&recordingEmailSender{}),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logging.New(&bytes.Buffer{})))

	rec := performAlertRequest(t, handler, "/prometheusalert", "critical")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	db := openIntegrationDB(t, dbPath)
	defer db.Close()

	assertQueryCount(t, db, "SELECT COUNT(*) FROM alert_events", 1)
	assertQueryCount(t, db, "SELECT COUNT(*) FROM delivery_attempts", 2)

	var requestID string
	var status string
	var level string
	var alertName string
	var rawPayloadJSON string
	if err := db.QueryRow(`
		SELECT request_id, status, level, alertname, raw_payload_json
		FROM alert_events
		LIMIT 1`,
	).Scan(&requestID, &status, &level, &alertName, &rawPayloadJSON); err != nil {
		t.Fatalf("query stored alert event: %v", err)
	}

	if strings.TrimSpace(requestID) == "" {
		t.Fatalf("expected request_id to be persisted")
	}
	if status != "firing" || level != "critical" {
		t.Fatalf("unexpected stored alert status/level: status=%q level=%q", status, level)
	}
	if alertName == "" {
		t.Fatalf("expected alertname to be persisted")
	}
	if !strings.Contains(rawPayloadJSON, "integration test request") {
		t.Fatalf("expected raw payload json to include webhook content, got %q", rawPayloadJSON)
	}

	assertQueryCount(t, db, "SELECT COUNT(*) FROM delivery_attempts WHERE provider = 'feishu' AND success = 1", 1)
	assertQueryCount(t, db, "SELECT COUNT(*) FROM delivery_attempts WHERE provider = 'email' AND success = 1", 1)
}

func TestServiceHandlePersistsFailedDeliveryAttempts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "integration-history-failure.db")
	cfg := integrationConfig()
	cfg.Storage = config.StorageConfig{
		SQLitePath:           dbPath,
		RetentionDaysDefault: 15,
	}

	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithFeishuSender(&recordingFeishuSender{}),
		service.WithEmailSender(&recordingEmailSender{err: errWithSecret("smtp send failed")}),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logging.New(&bytes.Buffer{})))

	rec := performAlertRequest(t, handler, "/prometheusalert", "critical")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for partial failure, got %d", rec.Code)
	}

	db := openIntegrationDB(t, dbPath)
	defer db.Close()

	assertQueryCount(t, db, "SELECT COUNT(*) FROM alert_events", 1)
	assertQueryCount(t, db, "SELECT COUNT(*) FROM delivery_attempts", 2)
	assertQueryCount(t, db, "SELECT COUNT(*) FROM delivery_attempts WHERE provider = 'email' AND success = 0", 1)

	var errorMessage string
	if err := db.QueryRow(`
		SELECT error_message
		FROM delivery_attempts
		WHERE provider = 'email'
		LIMIT 1`,
	).Scan(&errorMessage); err != nil {
		t.Fatalf("query failed delivery attempt: %v", err)
	}
	if errorMessage != "smtp send failed" {
		t.Fatalf("expected failed delivery attempt error to be stored, got %q", errorMessage)
	}
}

func TestWebUIRoutesWireThroughHTTPServer(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "integration-webui.db")
	cfg := integrationConfig()
	cfg.Storage = config.StorageConfig{
		SQLitePath:           dbPath,
		RetentionDaysDefault: 15,
	}
	cfg.Web = config.WebConfig{
		Enabled:           true,
		AdminUsername:     "admin",
		AdminPasswordHash: mustHashPassword(t, "correct-password"),
		SessionSecret:     "integration-session-secret",
	}

	emailSender := &recordingEmailSender{}
	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithFeishuSender(&recordingFeishuSender{}),
		service.WithEmailSender(emailSender),
	)
	handler := controller.NewServer(cfg, service, controller.WithLogger(logging.New(&bytes.Buffer{})))

	sessionCookie := loginAndGetSessionCookie(t, handler)
	templateCSRFCookie := csrfCookieForPage(t, handler, "/ui/template", sessionCookie)

	templateForm := templateFormValues(cfg, service.CurrentRuntimeSettings())
	templateForm.Set("csrf_token", templateCSRFCookie.Value)
	templateForm.Set("template_title_prefix", "集成环境")
	templateSaveRec := performFormRequest(t, handler, http.MethodPost, "/ui/template", templateForm, []*http.Cookie{sessionCookie, templateCSRFCookie})
	if templateSaveRec.Code != http.StatusSeeOther {
		t.Fatalf("expected template save 303, got %d", templateSaveRec.Code)
	}

	alertRec := performAlertRequest(t, handler, "/prometheusalert", "critical")
	if alertRec.Code != http.StatusOK {
		t.Fatalf("expected alert request 200, got %d", alertRec.Code)
	}
	if len(emailSender.calls) == 0 {
		t.Fatalf("expected alert flow to render at least one email payload")
	}
	subject, _ := emailSender.calls[0].Payload["subject"].(string)
	if !strings.Contains(subject, "集成环境") || !strings.Contains(subject, "IntegrationAlert") {
		t.Fatalf("expected live alert render to use updated template prefix, got %q", subject)
	}

	testCSRFCookie := csrfCookieForPage(t, handler, "/ui/test", sessionCookie)
	testSendRec := performFormRequest(t, handler, http.MethodPost, "/ui/test/send", url.Values{
		"csrf_token":    {testCSRFCookie.Value},
		"receiver_name": {"ops_mail"},
		"title":         {"HTTP 集成测试"},
		"content":       {"确认 Web 控制台可达并已入库"},
		"level":         {"critical"},
		"status":        {"firing"},
	}, []*http.Cookie{sessionCookie, testCSRFCookie})
	if testSendRec.Code != http.StatusOK {
		t.Fatalf("expected test send 200, got %d", testSendRec.Code)
	}
	if !strings.Contains(testSendRec.Body.String(), "测试消息已发送") {
		t.Fatalf("expected success response body, got %q", testSendRec.Body.String())
	}
	if len(emailSender.calls) < 2 {
		t.Fatalf("expected both alert flow and test send flow to call email sender, got %d calls", len(emailSender.calls))
	}

	lastSubject, _ := emailSender.calls[len(emailSender.calls)-1].Payload["subject"].(string)
	lastHTML, _ := emailSender.calls[len(emailSender.calls)-1].Payload["html"].(string)
	if !strings.Contains(lastSubject, "HTTP 集成测试") {
		t.Fatalf("expected test send subject to include manual title, got %q", lastSubject)
	}
	if !strings.Contains(lastHTML, "确认 Web 控制台可达并已入库") {
		t.Fatalf("expected test send html to include manual content")
	}

	db := openIntegrationDB(t, dbPath)
	defer db.Close()

	assertQueryCount(t, db, "SELECT COUNT(*) FROM test_messages", 1)
}

func integrationConfig() *config.Config {
	return &config.Config{
		Server: config.ServerConfig{
			Listen: ":8080",
		},
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{
				Enabled: true,
				Timeout: "2s",
			},
			Email: config.EmailProvider{
				Enabled: true,
				Timeout: "2s",
				SMTP: config.SMTPConfig{
					Host: "smtp.example.com",
					Port: 465,
					From: "alert@example.com",
				},
			},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu": {
				Type:    "feishu",
				Webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/test",
			},
			"ops_mail": {
				Type: "email",
				To:   []string{"ops@example.com"},
			},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu", "ops_mail"},
			Routes: []config.RouteConfig{
				{
					Name: "critical_email",
					Match: map[string][]string{
						"severity": {"critical"},
					},
					Mode:      "append",
					Receivers: []string{"ops_mail"},
				},
			},
		},
		Render: config.RenderConfig{
			Title:    "alert-forwarder dev smoke",
			Timezone: "Asia/Shanghai",
			Colors: map[string]string{
				"critical": "red",
				"info":     "blue",
				"default":  "grey",
			},
		},
		Storage: config.StorageConfig{
			RetentionDaysDefault: 15,
		},
	}
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}

	data, _ := json.Marshal(src)
	var dst map[string]any
	_ = json.Unmarshal(data, &dst)
	return dst
}

func mustHashPassword(t *testing.T, password string) string {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword returned error: %v", err)
	}

	return string(hash)
}

func decodeLogEntries(t *testing.T, raw string) []map[string]any {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(raw), "\n")
	entries := make([]map[string]any, 0, len(lines))

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("expected valid JSON log line, got %q: %v", line, err)
		}
		entries = append(entries, entry)
	}

	return entries
}

type errWithSecret string

func (e errWithSecret) Error() string {
	return string(e)
}

func performAlertRequest(t *testing.T, handler http.Handler, path string, severity string) *httptest.ResponseRecorder {
	t.Helper()

	data, err := json.Marshal(map[string]any{
		"receiver": "default",
		"status":   "firing",
		"commonLabels": map[string]string{
			"alertname": "IntegrationAlert",
			"severity":  severity,
			"cluster":   "dev-cluster",
			"namespace": "ops",
			"app":       "alert-forwarder",
		},
		"commonAnnotations": map[string]string{
			"summary": "integration test request",
		},
		"alerts": []map[string]any{
			{
				"status": "firing",
				"labels": map[string]string{
					"alertname": "IntegrationAlert",
					"severity":  severity,
					"cluster":   "dev-cluster",
					"namespace": "ops",
					"app":       "alert-forwarder",
					"instance":  "node-01",
				},
				"annotations": map[string]string{
					"summary": "integration test request",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func openIntegrationDB(t *testing.T, dbPath string) *sql.DB {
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

func assertQueryCount(t *testing.T, db *sql.DB, query string, expected int, args ...any) {
	t.Helper()

	var count int
	if err := db.QueryRow(query, args...).Scan(&count); err != nil {
		t.Fatalf("query count %q: %v", query, err)
	}
	if count != expected {
		t.Fatalf("expected count %d for query %q, got %d", expected, query, count)
	}
}

func loginAndGetSessionCookie(t *testing.T, handler http.Handler) *http.Cookie {
	t.Helper()

	rec := performFormRequest(t, handler, http.MethodPost, "/login", url.Values{
		"username": {"admin"},
		"password": {"correct-password"},
	}, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected login 303, got %d", rec.Code)
	}

	return findCookie(t, rec, "alert_forwarder_session")
}

func csrfCookieForPage(t *testing.T, handler http.Handler, path string, sessionCookie *http.Cookie) *http.Cookie {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected GET %s 200, got %d", path, rec.Code)
	}

	return findCookie(t, rec, "alert_forwarder_csrf")
}

func performFormRequest(t *testing.T, handler http.Handler, method, target string, form url.Values, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func findCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()

	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	t.Fatalf("expected cookie %q to be set", name)
	return nil
}

func templateFormValues(cfg *config.Config, settings runtimecfg.RuntimeSettings) url.Values {
	values := url.Values{}
	if settings.DefaultEnabled {
		values.Set("default_enabled", "1")
	}
	values.Set("template_title_prefix", settings.TemplateTitlePrefix)
	values.Set("retention_days", "15")
	if settings.ShowAlertButton {
		values.Set("show_alert_button", "1")
	}
	values.Set("test_message_defaults.title", settings.TestMessageDefaults.Title)
	values.Set("test_message_defaults.content", settings.TestMessageDefaults.Content)
	values.Set("test_message_defaults.level", settings.TestMessageDefaults.Level)
	values.Set("test_message_defaults.status", settings.TestMessageDefaults.Status)

	defaults := runtimecfg.DefaultRuntimeSettings(cfg)
	for key := range defaults.FieldLabels {
		values.Set("field_labels."+key, settings.FieldLabels[key])
	}
	for key, enabled := range settings.SectionVisibility {
		if enabled {
			values.Set("section_visibility."+key, "1")
		}
	}
	for key := range defaults.ColorOverrides {
		values.Set("color_overrides."+key, settings.ColorOverrides[key])
	}

	return values
}
