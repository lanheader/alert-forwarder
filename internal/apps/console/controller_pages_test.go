package console_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"alert-forwarder/internal/apps/console"
	"alert-forwarder/internal/apps/forwarding/model"
	"alert-forwarder/internal/apps/forwarding/service"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/storage"
	"alert-forwarder/internal/webauth"

	"golang.org/x/crypto/bcrypt"
)

type recordingEmailSender struct {
	payloads []map[string]any
	err      error
}

func (s *recordingEmailSender) Send(_ context.Context, _ config.ReceiverConfig, payload map[string]any) error {
	cloned := make(map[string]any, len(payload))
	for key, value := range payload {
		cloned[key] = value
	}
	s.payloads = append(s.payloads, cloned)
	return s.err
}

type testFixture struct {
	handler     http.Handler
	service     *service.Service
	emailSender *recordingEmailSender
	cfg         *config.Config
	dbPath      string
}

func TestWebUIRequiresLoginForHistoryPage(t *testing.T) {
	fixture := newTestFixture(t)

	req := httptest.NewRequest(http.MethodGet, "/ui/history", nil)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/login" {
		t.Fatalf("expected redirect to /login, got %q", got)
	}
}

func TestLoginSuccessCreatesSession(t *testing.T) {
	fixture := newTestFixture(t)

	rec := performFormRequest(fixture.handler, http.MethodPost, "/login", url.Values{
		"username": {"admin"},
		"password": {"correct-password"},
	}, nil)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/ui/report" {
		t.Fatalf("expected redirect to /ui/report, got %q", got)
	}

	cookie := findCookie(t, rec, "alert_forwarder_session")
	if !cookie.HttpOnly {
		t.Fatalf("expected session cookie to be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected SameSite=Lax, got %v", cookie.SameSite)
	}

	for _, path := range []string{"/ui/history", "/ui/report", "/ui/settings", "/ui/template", "/ui/test"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookie)
		protectedRec := httptest.NewRecorder()

		fixture.handler.ServeHTTP(protectedRec, req)

		if protectedRec.Code != http.StatusOK {
			t.Fatalf("expected %s to return 200 after login, got %d", path, protectedRec.Code)
		}
	}
}

func TestLoginPageRendersForm(t *testing.T) {
	fixture := newTestFixture(t)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	for _, fragment := range []string{
		`登录控制台`,
		`class="login-form"`,
		`action="/login"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("expected login page to contain %q", fragment)
		}
	}
}

func TestAPILoginSuccessCreatesSession(t *testing.T) {
	fixture := newTestFixture(t)

	payload := `{"username":"admin","password":"correct-password"}`
	req := httptest.NewRequest(http.MethodPost, "/api/web/login", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	sessionCookie := findCookie(t, rec, "alert_forwarder_session")
	if sessionCookie.Value == "" {
		t.Fatalf("expected session cookie to be set")
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}
	if got := body["redirect_url"]; got != "/ui/report" {
		t.Fatalf("expected redirect_url to be /ui/report, got %v", got)
	}
}

func TestNewRuntimeProfileUsesCurrentDefaultTemplates(t *testing.T) {
	fixture := newTestFixture(t)
	settings := fixture.service.CurrentRuntimeSettings()
	settings.MessageTitleTemplate = "默认标题：{{ webhook.commonLabels.alertname }}"
	settings.MessageBodyTemplate = "默认正文：{{ webhook.commonLabels.namespace }}"
	settings.ColorOverrides["critical"] = "purple"
	if err := fixture.service.UpdateRuntimeSettings(context.Background(), settings); err != nil {
		t.Fatalf("UpdateRuntimeSettings returned error: %v", err)
	}

	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	req := httptest.NewRequest(http.MethodGet, "/api/web/template/profile/new", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		MessageTitleTemplate string
		MessageBodyTemplate  string
		ColorOverrides       []struct {
			Name  string
			Value string
		}
		ReceiverIDs []string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}
	if body.MessageTitleTemplate != settings.MessageTitleTemplate {
		t.Fatalf("expected new profile title template %q, got %q", settings.MessageTitleTemplate, body.MessageTitleTemplate)
	}
	if body.MessageBodyTemplate != settings.MessageBodyTemplate {
		t.Fatalf("expected new profile body template %q, got %q", settings.MessageBodyTemplate, body.MessageBodyTemplate)
	}
	foundCriticalColor := false
	for _, item := range body.ColorOverrides {
		if item.Name == "color_overrides.critical" && item.Value == "purple" {
			foundCriticalColor = true
			break
		}
	}
	if !foundCriticalColor {
		t.Fatalf("expected new profile to inherit critical color, got %#v", body.ColorOverrides)
	}
	if strings.Join(body.ReceiverIDs, ",") != "ops_mail" {
		t.Fatalf("expected new profile to inherit default receiver, got %#v", body.ReceiverIDs)
	}
}

func TestSavingNewRuntimeProfileDoesNotChangeDefaultTemplates(t *testing.T) {
	fixture := newTestFixture(t)
	settings := fixture.service.CurrentRuntimeSettings()
	defaultTitle := settings.MessageTitleTemplate
	defaultBody := settings.MessageBodyTemplate

	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/template", sessionCookie)
	saveRec := performJSONAPIRequest(t, fixture.handler, http.MethodPost, "/api/web/template/profile/save", map[string]any{
		"index":                  -1,
		"name":                   "UAT 自定义配置",
		"enabled":                true,
		"namespace":              "project-jitu-uat",
		"message_title_template": "自定义标题：{{ webhook.commonLabels.alertname }}",
		"message_body_template":  "自定义正文：{{ webhook.commonLabels.namespace }}",
	}, sessionCookie, csrfCookie)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("expected new profile save to return 200, got %d: %s", saveRec.Code, saveRec.Body.String())
	}

	updated := fixture.service.CurrentRuntimeSettings()
	if updated.MessageTitleTemplate != defaultTitle {
		t.Fatalf("expected default title template to remain unchanged, got %q want %q", updated.MessageTitleTemplate, defaultTitle)
	}
	if updated.MessageBodyTemplate != defaultBody {
		t.Fatalf("expected default body template to remain unchanged, got %q want %q", updated.MessageBodyTemplate, defaultBody)
	}
	if len(updated.RuntimeProfiles) != 1 {
		t.Fatalf("expected one saved runtime profile, got %d", len(updated.RuntimeProfiles))
	}
	if updated.RuntimeProfiles[0].MessageTitleTemplate != "自定义标题：{{ webhook.commonLabels.alertname }}" {
		t.Fatalf("expected profile title template to use custom value, got %q", updated.RuntimeProfiles[0].MessageTitleTemplate)
	}
	if updated.RuntimeProfiles[0].MessageBodyTemplate != "自定义正文：{{ webhook.commonLabels.namespace }}" {
		t.Fatalf("expected profile body template to use custom value, got %q", updated.RuntimeProfiles[0].MessageBodyTemplate)
	}
}

func TestReceiverAPICRUDAndReferenceProtection(t *testing.T) {
	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/template", sessionCookie)

	savePayload := map[string]any{
		"name": "默认飞书", "type": "feishu", "enabled": true, "default": true,
		"timeout": "10s", "webhook": "https://open.feishu.cn/open-apis/bot/v2/hook/private-token",
	}
	saveRec := performJSONAPIRequest(t, fixture.handler, http.MethodPost, "/api/web/receivers/save", savePayload, sessionCookie, csrfCookie)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("expected receiver save to return 200, got %d: %s", saveRec.Code, saveRec.Body.String())
	}
	var saveBody struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(saveRec.Body.Bytes(), &saveBody); err != nil {
		t.Fatalf("decode receiver save response: %v", err)
	}
	if saveBody.ID == "" {
		t.Fatal("expected generated receiver ID")
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/web/receivers", nil)
	listReq.AddCookie(sessionCookie)
	listRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected receiver list to return 200, got %d", listRec.Code)
	}
	if strings.Contains(listRec.Body.String(), "private-token") {
		t.Fatal("receiver list must not expose webhook credentials")
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/web/receivers/"+url.PathEscape(saveBody.ID), nil)
	detailReq.AddCookie(sessionCookie)
	detailRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK || !strings.Contains(detailRec.Body.String(), "private-token") {
		t.Fatalf("expected authenticated receiver detail to include editable webhook, got %d: %s", detailRec.Code, detailRec.Body.String())
	}

	settings := fixture.service.CurrentRuntimeSettings()
	settings.RuntimeProfiles = append(settings.RuntimeProfiles, runtimecfg.RuntimeProfile{
		ID: "cfg-reference", Name: "引用接收器", Enabled: true,
		Namespaces: []string{"project-jitu-uat"}, ReceiverIDs: []string{saveBody.ID},
	})
	if err := fixture.service.UpdateRuntimeSettings(context.Background(), settings); err != nil {
		t.Fatalf("reference receiver from runtime profile: %v", err)
	}

	deleteRec := performJSONAPIRequest(t, fixture.handler, http.MethodPost, "/api/web/receivers/delete", map[string]any{"id": saveBody.ID}, sessionCookie, csrfCookie)
	if deleteRec.Code != http.StatusConflict {
		t.Fatalf("expected referenced receiver delete to return 409, got %d: %s", deleteRec.Code, deleteRec.Body.String())
	}
}

func TestLoginPageRedirectsWhenAlreadyAuthenticated(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := loginAndGetSessionCookie(t, fixture.handler)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/ui/report" {
		t.Fatalf("expected redirect to /ui/report, got %q", got)
	}
}

func TestProtectedPostRoutesRequireAuthentication(t *testing.T) {
	fixture := newTestFixture(t)

	for _, path := range []string{"/ui/template", "/ui/settings", "/ui/test/send"} {
		t.Run(path, func(t *testing.T) {
			rec := performFormRequest(fixture.handler, http.MethodPost, path, url.Values{
				"csrf_token": {"ignored"},
			}, nil)

			if rec.Code != http.StatusSeeOther {
				t.Fatalf("expected 303, got %d", rec.Code)
			}
			if got := rec.Header().Get("Location"); got != "/login" {
				t.Fatalf("expected redirect to /login, got %q", got)
			}
		})
	}
}

func TestTamperedCookieIsRejected(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := loginAndGetSessionCookie(t, fixture.handler)
	cookie.Value = cookie.Value + "tampered"

	req := httptest.NewRequest(http.MethodGet, "/ui/template", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/login" {
		t.Fatalf("expected redirect to /login, got %q", got)
	}
}

func TestLogoutClearsSession(t *testing.T) {
	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/history", sessionCookie)

	logoutRec := performFormRequest(fixture.handler, http.MethodPost, "/logout", url.Values{
		"csrf_token": {csrfCookie.Value},
	}, []*http.Cookie{sessionCookie, csrfCookie})
	if logoutRec.Code != http.StatusSeeOther {
		t.Fatalf("expected logout to return 303, got %d", logoutRec.Code)
	}
	if got := logoutRec.Header().Get("Location"); got != "/login" {
		t.Fatalf("expected logout redirect to /login, got %q", got)
	}

	req := httptest.NewRequest(http.MethodGet, "/ui/history", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected protected page to redirect after logout, got %d", rec.Code)
	}
}

func TestPostRoutesRequireCSRFTokens(t *testing.T) {
	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)

	templateRec := performFormRequest(fixture.handler, http.MethodPost, "/ui/template", url.Values{
		"template_title_prefix":         {"prod"},
		"retention_days":                {"15"},
		"test_message_defaults.title":   {"test"},
		"test_message_defaults.content": {"content"},
		"test_message_defaults.level":   {"warning"},
		"test_message_defaults.status":  {"firing"},
	}, []*http.Cookie{sessionCookie})
	if templateRec.Code != http.StatusForbidden {
		t.Fatalf("expected template POST without csrf to return 403, got %d", templateRec.Code)
	}

	testRec := performFormRequest(fixture.handler, http.MethodPost, "/ui/test/send", url.Values{
		"receiver_name": {"ops_mail"},
		"title":         {"test title"},
		"content":       {"test content"},
		"level":         {"critical"},
		"status":        {"firing"},
	}, []*http.Cookie{sessionCookie})
	if testRec.Code != http.StatusForbidden {
		t.Fatalf("expected test send POST without csrf to return 403, got %d", testRec.Code)
	}
}

func TestTemplateSaveUpdatesLiveRenderPath(t *testing.T) {
	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/template", sessionCookie)

	settings := fixture.service.CurrentRuntimeSettings()
	form := templateFormValues(fixture.cfg, settings)
	form.Set("csrf_token", csrfCookie.Value)
	form.Set("template_title_prefix", "生产环境")
	form.Set("retention_days", "21")

	rec := performFormRequest(fixture.handler, http.MethodPost, "/ui/template", form, []*http.Cookie{sessionCookie, csrfCookie})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/ui/template?saved=1" {
		t.Fatalf("expected redirect to saved template page, got %q", got)
	}

	if _, err := fixture.service.Handle(context.Background(), sampleWebhook(), nil); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if len(fixture.emailSender.payloads) != 1 {
		t.Fatalf("expected 1 rendered email payload, got %d", len(fixture.emailSender.payloads))
	}

	subject, _ := fixture.emailSender.payloads[0]["subject"].(string)
	if !strings.Contains(subject, "生产环境") {
		t.Fatalf("expected live render path to use updated title prefix, got %q", subject)
	}
}

func TestTemplateSavePersistsRuntimeProfiles(t *testing.T) {
	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/template/new", sessionCookie)

	settings := fixture.service.CurrentRuntimeSettings()
	settings.RuntimeProfiles = []runtimecfg.RuntimeProfile{
		{
			Name:                 "UAT 规则",
			Enabled:              true,
			Namespaces:           []string{"project-jitu-uat"},
			TemplateTitlePrefix:  "UAT",
			MessageTitleTemplate: "【UAT】{{ webhook.commonLabels.alertname }}",
			MessageBodyTemplate:  "命名空间：{{ webhook.commonLabels.namespace }}",
			FeishuWebhook:        "https://open.feishu.cn/open-apis/bot/v2/hook/runtime-uat",
		},
	}

	form := runtimeProfileFormValues(settings.RuntimeProfiles[0], -1)
	form.Set("csrf_token", csrfCookie.Value)
	rec := performFormRequest(fixture.handler, http.MethodPost, "/ui/template/profile/save", form, []*http.Cookie{sessionCookie, csrfCookie})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}

	current := fixture.service.CurrentRuntimeSettings()
	if len(current.RuntimeProfiles) != 1 {
		t.Fatalf("expected one runtime profile, got %d", len(current.RuntimeProfiles))
	}
	if current.RuntimeProfiles[0].Name != "UAT 规则" {
		t.Fatalf("unexpected runtime profile name: %q", current.RuntimeProfiles[0].Name)
	}
	if strings.Join(current.RuntimeProfiles[0].Namespaces, ",") != "project-jitu-uat" {
		t.Fatalf("unexpected runtime profile namespaces: %#v", current.RuntimeProfiles[0].Namespaces)
	}
	if current.RuntimeProfiles[0].FeishuWebhook != "https://open.feishu.cn/open-apis/bot/v2/hook/runtime-uat" {
		t.Fatalf("unexpected runtime profile webhook: %q", current.RuntimeProfiles[0].FeishuWebhook)
	}
}

func TestSettingsSaveUpdatesRuntimeInspectConfig(t *testing.T) {
	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/settings", sessionCookie)

	form := settingsFormValues(fixture.service.CurrentRuntimeSettings())
	form.Set("csrf_token", csrfCookie.Value)
	form.Set("inspect.cluster_name", "极兔 UAT 集群")
	form.Set("inspect.default_namespace", "project-jitu-uat")
	form.Set("inspect.prometheus.url", "http://prometheus.logging:9090")
	form.Set("inspect.kubernetes.url", "https://10.0.0.1:6443")
	form.Set("alert_filters.enabled", "1")
	form.Set("alert_filters.excluded_namespaces", "kube-system\nlogging")

	rec := performFormRequest(fixture.handler, http.MethodPost, "/ui/settings", form, []*http.Cookie{sessionCookie, csrfCookie})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/ui/settings?saved=1" {
		t.Fatalf("expected redirect to saved settings page, got %q", got)
	}

	current := fixture.service.CurrentRuntimeSettings()
	if current.Inspect.ClusterName != "极兔 UAT 集群" {
		t.Fatalf("expected cluster name to be updated, got %q", current.Inspect.ClusterName)
	}
	if current.Inspect.DefaultNamespace != "project-jitu-uat" {
		t.Fatalf("expected default namespace to be updated, got %q", current.Inspect.DefaultNamespace)
	}
	if current.Inspect.Prometheus.URL != "http://prometheus.logging:9090" {
		t.Fatalf("expected prometheus url to be updated, got %q", current.Inspect.Prometheus.URL)
	}
	if current.Inspect.Kubernetes.URL != "https://10.0.0.1:6443" {
		t.Fatalf("expected kubernetes url to be updated, got %q", current.Inspect.Kubernetes.URL)
	}
	if !current.AlertFilters.Enabled {
		t.Fatal("expected alert filter to be enabled")
	}
	if strings.Join(current.AlertFilters.ExcludedNamespaces, ",") != "kube-system,logging" {
		t.Fatalf("unexpected excluded namespaces: %#v", current.AlertFilters.ExcludedNamespaces)
	}
}

func TestSettingsPrometheusConnectionTestUsesSubmittedConfig(t *testing.T) {
	promServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/query" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data": map[string]any{
				"resultType": "vector",
				"result": []map[string]any{
					{
						"metric": map[string]any{},
						"value":  []any{float64(0), "1"},
					},
				},
			},
		})
	}))
	defer promServer.Close()

	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/settings", sessionCookie)

	form := settingsFormValues(fixture.service.CurrentRuntimeSettings())
	form.Set("csrf_token", csrfCookie.Value)
	form.Set("inspect.prometheus.url", promServer.URL)
	form.Set("action", "test_prometheus")

	rec := performFormRequest(fixture.handler, http.MethodPost, "/ui/settings", form, []*http.Cookie{sessionCookie, csrfCookie})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "VictoriaMetrics 连接成功") {
		t.Fatalf("expected VictoriaMetrics connection success notice, got %q", rec.Body.String())
	}
}

func TestTestSendPostUsesRealServiceAndPersistsAudit(t *testing.T) {
	fixture := newTestFixture(t)
	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	csrfCookie := csrfCookieForPage(t, fixture.handler, "/ui/test", sessionCookie)

	rec := performFormRequest(fixture.handler, http.MethodPost, "/ui/test/send", url.Values{
		"csrf_token":    {csrfCookie.Value},
		"receiver_name": {"ops_mail"},
		"title":         {"值班测试"},
		"content":       {"请确认邮件渠道正常"},
		"level":         {"critical"},
		"status":        {"firing"},
	}, []*http.Cookie{sessionCookie, csrfCookie})

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "测试消息已发送") {
		t.Fatalf("expected success notice, got %q", rec.Body.String())
	}
	if len(fixture.emailSender.payloads) != 1 {
		t.Fatalf("expected real email sender path to be called once, got %d", len(fixture.emailSender.payloads))
	}

	subject, _ := fixture.emailSender.payloads[0]["subject"].(string)
	html, _ := fixture.emailSender.payloads[0]["html"].(string)
	if !strings.Contains(subject, "值班测试") {
		t.Fatalf("expected rendered subject to include manual title, got %q", subject)
	}
	if !strings.Contains(html, "请确认邮件渠道正常") {
		t.Fatalf("expected rendered html to include manual content")
	}

	db := openTestDB(t, fixture.dbPath)
	defer db.Close()

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM test_messages`).Scan(&count); err != nil {
		t.Fatalf("query test message count: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 test message record, got %d", count)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM delivery_attempts WHERE is_test_send = 1`).Scan(&count); err != nil {
		t.Fatalf("query test delivery attempt count: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 test delivery attempt record, got %d", count)
	}

	var receiverName string
	var success int
	var testTitle string
	var testContent string
	if err := db.QueryRow(`
		SELECT receiver_name, success, test_title, test_content
		FROM test_messages
		LIMIT 1`,
	).Scan(&receiverName, &success, &testTitle, &testContent); err != nil {
		t.Fatalf("query stored test message: %v", err)
	}
	if receiverName != "ops_mail" || success != 1 {
		t.Fatalf("unexpected stored test message receiver/success: receiver=%q success=%d", receiverName, success)
	}
	if testTitle != "值班测试" || testContent != "请确认邮件渠道正常" {
		t.Fatalf("unexpected stored test message content: title=%q content=%q", testTitle, testContent)
	}
}

func TestHistoryPageShowsStoredRecords(t *testing.T) {
	fixture := newTestFixture(t)
	seedHistoryRecord(t, fixture.dbPath, false)
	seedTestMessageRecord(t, fixture.dbPath, false)

	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	req := httptest.NewRequest(http.MethodGet, "/ui/history", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{"HighCPU", "ops_mail", "成功", "cpu usage over 95%"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected history page to contain %q, got %q", want, body)
		}
	}
	for _, unwanted := range []string{"测试发送历史", "模拟飞书测试"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("expected history page to hide %q, got %q", unwanted, body)
		}
	}
}

func TestHistoryDetailShowsStoredRecord(t *testing.T) {
	fixture := newTestFixture(t)
	eventID := seedHistoryRecord(t, fixture.dbPath, true)

	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/ui/history/%d", eventID), nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{"cpu usage over 95%", "smtp send failed", "\"alertname\": \"HighCPU\"", "\"summary\": \"cpu usage over 95%\"", "\"status\": \"firing\"", "发送尝试记录", "邮件", "失败"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected detail page to contain %q, got %q", want, body)
		}
	}
}

func TestHistoryPageFiltersRecords(t *testing.T) {
	fixture := newTestFixture(t)
	seedHistoryRecord(t, fixture.dbPath, false)
	seedTestMessageRecord(t, fixture.dbPath, false)

	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	req := httptest.NewRequest(http.MethodGet, "/ui/history?alert_name=not-found", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{"当前还没有真实告警记录。"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected filtered history page to contain %q, got %q", want, body)
		}
	}
}

func TestReportPageShowsGeneratedInspectionReport(t *testing.T) {
	fixture := newTestFixture(t)
	seedHistoryRecord(t, fixture.dbPath, false)

	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	req := httptest.NewRequest(http.MethodGet, "/ui/report?namespace=project-jitu-uat&start_date=2026-07-19&end_date=2026-07-22", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{"巡检报告", "Markdown 预览", "告警情况汇总", "HighCPU", "导出 Markdown", "导出 JSON"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected report page to contain %q, got %q", want, body)
		}
	}
}

func TestReportExportReturnsMarkdownAttachment(t *testing.T) {
	fixture := newTestFixture(t)
	seedHistoryRecord(t, fixture.dbPath, false)

	sessionCookie := loginAndGetSessionCookie(t, fixture.handler)
	req := httptest.NewRequest(http.MethodGet, "/ui/report/export?namespace=project-jitu-uat&start_date=2026-07-19&end_date=2026-07-22&format=markdown", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()

	fixture.handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/markdown") {
		t.Fatalf("expected markdown content type, got %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, ".md") {
		t.Fatalf("expected markdown attachment filename, got %q", got)
	}

	body := rec.Body.String()
	for _, want := range []string{"# ", "巡检报告", "## 一、集群组件与节点", "## 二、中间件", "## 三、微服务", "HighCPU"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected markdown export to contain %q, got %q", want, body)
		}
	}
}

func newTestFixture(t *testing.T) *testFixture {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "console.db")
	cfg := &config.Config{
		Server: config.ServerConfig{
			Listen: ":8080",
		},
		Providers: config.ProvidersConfig{
			Email: config.EmailProvider{
				Enabled: true,
				SMTP: config.SMTPConfig{
					Host: "smtp.example.com",
					Port: 465,
					From: "alert@example.com",
				},
			},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_mail": {
				Type: "email",
				To:   []string{"ops@example.com"},
			},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_mail"},
		},
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"critical": "red",
				"warning":  "orange",
				"default":  "grey",
			},
		},
		Storage: config.StorageConfig{
			SQLitePath:           dbPath,
			RetentionDaysDefault: 15,
		},
	}

	emailSender := &recordingEmailSender{}
	service := service.New(
		cfg,
		service.WithLogger(logging.New(&bytes.Buffer{})),
		service.WithEmailSender(emailSender),
	)

	mux := http.NewServeMux()
	console.RegisterWebUI(mux, console.Deps{
		AdminUsername:     "admin",
		AdminPasswordHash: mustHashPassword(t, "correct-password"),
		SessionManager:    webauth.NewSessionManager("test-session-secret"),
		Config:            cfg,
		Service:           service,
	})

	return &testFixture{
		handler:     mux,
		service:     service,
		emailSender: emailSender,
		cfg:         cfg,
		dbPath:      dbPath,
	}
}

func seedHistoryRecord(t *testing.T, dbPath string, failed bool) int64 {
	t.Helper()

	db := openTestDB(t, dbPath)
	defer db.Close()

	alertsRepo := storage.NewAlertsRepo(db)
	now := time.Date(2026, 7, 20, 9, 30, 0, 0, time.UTC)
	payload := model.AlertmanagerWebhook{
		Receiver: "ops_mail",
		Status:   "firing",
		CommonLabels: map[string]string{
			"alertname": "HighCPU",
			"severity":  "critical",
			"namespace": "project-jitu-uat",
			"app":       "billing",
			"instance":  "node-01",
		},
		CommonAnnotations: map[string]string{
			"summary":     "cpu usage over 95%",
			"description": "check application hot loops",
		},
		Alerts: []model.AlertmanagerAlert{
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "HighCPU",
					"severity":  "critical",
					"namespace": "project-jitu-uat",
					"app":       "billing",
					"instance":  "node-01",
				},
				Annotations: map[string]string{
					"summary":     "cpu usage over 95%",
					"description": "check application hot loops",
				},
				StartsAt: "2026-07-20T09:00:00Z",
			},
		},
	}

	eventID, err := alertsRepo.InsertEvent(context.Background(), storage.AlertEvent{
		RequestID:    "req-history-1",
		Source:       "alertmanager",
		Status:       "firing",
		Level:        "critical",
		AlertName:    "HighCPU",
		Namespace:    "project-jitu-uat",
		App:          "billing",
		Instance:     "node-01",
		Summary:      "cpu usage over 95%",
		Description:  "check application hot loops",
		RawPayload:   payload,
		CreatedAt:    now,
		ExpireAt:     now.AddDate(0, 0, 15),
		GeneratorURL: "https://prometheus.example/graph",
	})
	if err != nil {
		t.Fatalf("InsertEvent returned error: %v", err)
	}

	attempt := storage.DeliveryAttempt{
		AlertEventID:    &eventID,
		Provider:        "email",
		ReceiverName:    "ops_mail",
		Success:         !failed,
		ErrorMessage:    "",
		ProviderPayload: map[string]any{"subject": "cpu usage over 95%"},
		DeliveredAt:     now.Add(2 * time.Minute),
	}
	if failed {
		attempt.ErrorMessage = "smtp send failed"
	}
	if err := alertsRepo.InsertDeliveryAttempt(context.Background(), attempt); err != nil {
		t.Fatalf("InsertDeliveryAttempt returned error: %v", err)
	}

	return eventID
}

func seedTestMessageRecord(t *testing.T, dbPath string, failed bool) int64 {
	t.Helper()

	db := openTestDB(t, dbPath)
	defer db.Close()

	repo := storage.NewTestMessagesRepo(db)
	now := time.Date(2026, 7, 20, 10, 45, 0, 0, time.UTC)
	id, err := repo.Insert(context.Background(), storage.TestMessage{
		Provider:     "feishu",
		ReceiverName: "ops_mail",
		TestTitle:    "模拟飞书测试",
		TestContent:  "请确认飞书渠道仍然可用",
		MockLevel:    "warning",
		MockStatus:   "firing",
		Success:      !failed,
		ErrorMessage: "",
		CreatedAt:    now,
		ExpireAt:     now.AddDate(0, 0, 15),
	})
	if err != nil {
		t.Fatalf("Insert test message returned error: %v", err)
	}

	if failed {
		if err := storage.NewAlertsRepo(db).InsertDeliveryAttempt(context.Background(), storage.DeliveryAttempt{
			Provider:        "feishu",
			ReceiverName:    "ops_mail",
			Success:         false,
			ErrorMessage:    "mock feishu send failed",
			ProviderPayload: map[string]any{"msg_type": "interactive"},
			DeliveredAt:     now.Add(30 * time.Second),
			IsTestSend:      true,
		}); err != nil {
			t.Fatalf("Insert test delivery attempt returned error: %v", err)
		}
	}

	return id
}

func sampleWebhook() model.AlertmanagerWebhook {
	return model.AlertmanagerWebhook{
		Status: "firing",
		CommonLabels: map[string]string{
			"alertname": "AlertForwarderRuntimeSettings",
			"severity":  "critical",
		},
		CommonAnnotations: map[string]string{
			"summary":     "runtime settings startup load test",
			"description": "runtime settings refresh path test",
		},
		Alerts: []model.AlertmanagerAlert{
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "AlertForwarderRuntimeSettings",
					"severity":  "critical",
				},
				Annotations: map[string]string{
					"summary":     "runtime settings startup load test",
					"description": "runtime settings refresh path test",
				},
				StartsAt:     "2026-07-20T09:00:00Z",
				GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
			},
		},
	}
}

func templateFormValues(cfg *config.Config, settings runtimecfg.RuntimeSettings) url.Values {
	values := url.Values{}
	if settings.DefaultEnabled {
		values.Set("default_enabled", "1")
	}
	values.Set("template_title_prefix", settings.TemplateTitlePrefix)
	values.Set("retention_days", fmt.Sprintf("%d", settings.RetentionDays))
	if settings.ShowAlertButton {
		values.Set("show_alert_button", "1")
	}
	values.Set("test_message_defaults.title", settings.TestMessageDefaults.Title)
	values.Set("test_message_defaults.content", settings.TestMessageDefaults.Content)
	values.Set("test_message_defaults.level", settings.TestMessageDefaults.Level)
	values.Set("test_message_defaults.status", settings.TestMessageDefaults.Status)
	values.Set("runtime_profile_count", fmt.Sprintf("%d", len(settings.RuntimeProfiles)))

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
	for idx, profile := range settings.RuntimeProfiles {
		prefix := fmt.Sprintf("runtime_profiles.%d.", idx)
		values.Set(prefix+"name", profile.Name)
		values.Set(prefix+"namespaces", strings.Join(profile.Namespaces, "\n"))
		values.Set(prefix+"template_title_prefix", profile.TemplateTitlePrefix)
		values.Set(prefix+"message_title_template", profile.MessageTitleTemplate)
		values.Set(prefix+"message_body_template", profile.MessageBodyTemplate)
		values.Set(prefix+"id", profile.ID)
		values.Set(prefix+"feishu_webhook", profile.FeishuWebhook)
		values.Set(prefix+"feishu_secret", profile.FeishuSecret)
		if profile.Enabled {
			values.Set(prefix+"enabled", "1")
		}
		if profile.ShowAlertButton {
			values.Set(prefix+"show_alert_button", "1")
		}
	}

	return values
}

func settingsFormValues(settings runtimecfg.RuntimeSettings) url.Values {
	values := url.Values{}
	values.Set("inspect.cluster_name", settings.Inspect.ClusterName)
	values.Set("inspect.default_namespace", settings.Inspect.DefaultNamespace)
	values.Set("inspect.default_window_hours", fmt.Sprintf("%d", settings.Inspect.DefaultWindowHours))
	values.Set("inspect.microservice_job", settings.Inspect.MicroserviceJob)
	values.Set("inspect.middleware_apps", strings.Join(settings.Inspect.MiddlewareApps, "\n"))
	if settings.AlertLink.Enabled {
		values.Set("alert_link.enabled", "1")
	}
	values.Set("alert_link.label", settings.AlertLinkLabel())
	values.Set("inspect.prometheus.url", settings.Inspect.Prometheus.URL)
	values.Set("inspect.prometheus.timeout", settings.Inspect.Prometheus.Timeout)
	values.Set("inspect.prometheus.bearer_token", settings.Inspect.Prometheus.BearerToken)
	values.Set("inspect.prometheus.ca_file", settings.Inspect.Prometheus.CAFile)
	if settings.Inspect.Prometheus.InsecureSkipVerify {
		values.Set("inspect.prometheus.insecure_skip_verify", "1")
	}
	values.Set("inspect.loki.url", settings.Inspect.Loki.URL)
	values.Set("inspect.loki.timeout", settings.Inspect.Loki.Timeout)
	values.Set("inspect.loki.bearer_token", settings.Inspect.Loki.BearerToken)
	values.Set("inspect.loki.ca_file", settings.Inspect.Loki.CAFile)
	if settings.Inspect.Loki.InsecureSkipVerify {
		values.Set("inspect.loki.insecure_skip_verify", "1")
	}
	values.Set("inspect.kubernetes.url", settings.Inspect.Kubernetes.URL)
	values.Set("inspect.kubernetes.timeout", settings.Inspect.Kubernetes.Timeout)
	values.Set("inspect.kubernetes.bearer_token", settings.Inspect.Kubernetes.BearerToken)
	values.Set("inspect.kubernetes.ca_file", settings.Inspect.Kubernetes.CAFile)
	if settings.Inspect.Kubernetes.InsecureSkipVerify {
		values.Set("inspect.kubernetes.insecure_skip_verify", "1")
	}
	if settings.AlertFilters.Enabled {
		values.Set("alert_filters.enabled", "1")
	}
	values.Set("alert_filters.excluded_namespaces", strings.Join(settings.AlertFilters.ExcludedNamespaces, "\n"))
	return values
}

func runtimeProfileFormValues(profile runtimecfg.RuntimeProfile, index int) url.Values {
	values := url.Values{}
	values.Set("profile_index", fmt.Sprintf("%d", index))
	values.Set("id", profile.ID)
	values.Set("name", profile.Name)
	if len(profile.Namespaces) > 0 {
		values.Set("namespace", profile.Namespaces[0])
	}
	values.Set("template_title_prefix", profile.TemplateTitlePrefix)
	values.Set("message_title_template", profile.MessageTitleTemplate)
	values.Set("message_body_template", profile.MessageBodyTemplate)
	values.Set("feishu_webhook", profile.FeishuWebhook)
	values.Set("feishu_secret", profile.FeishuSecret)
	if profile.Enabled {
		values.Set("enabled", "1")
	}
	if profile.ShowAlertButton {
		values.Set("show_alert_button", "1")
	}
	for key, value := range profile.ColorOverrides {
		values.Set("color_overrides."+key, value)
	}
	return values
}

func loginAndGetSessionCookie(t *testing.T, handler http.Handler) *http.Cookie {
	t.Helper()

	rec := performFormRequest(handler, http.MethodPost, "/login", url.Values{
		"username": {"admin"},
		"password": {"correct-password"},
	}, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected login to succeed, got %d", rec.Code)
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
		t.Fatalf("expected %s to return 200 while loading csrf token, got %d", path, rec.Code)
	}

	return findCookie(t, rec, "alert_forwarder_csrf")
}

func performFormRequest(handler http.Handler, method, target string, form url.Values, cookies []*http.Cookie) *httptest.ResponseRecorder {
	body := form.Encode()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func performJSONAPIRequest(t *testing.T, handler http.Handler, method, target string, payload any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal JSON request: %v", err)
	}
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
		if cookie.Name == "alert_forwarder_csrf" {
			req.Header.Set("X-CSRF-Token", cookie.Value)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func mustHashPassword(t *testing.T, password string) string {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword returned error: %v", err)
	}

	return string(hash)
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

func openTestDB(t *testing.T, dbPath string) *sql.DB {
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
