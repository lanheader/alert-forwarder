package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	model "alert-forwarder/internal/apps/forwarding"
	controller "alert-forwarder/internal/apps/forwarding/api"
	"alert-forwarder/internal/apps/monitoring"
	monitoringimpl "alert-forwarder/internal/apps/monitoring/impl"
	"alert-forwarder/internal/config"
)

type fakeService struct {
	payload  model.AlertmanagerWebhook
	rawQuery url.Values
}

func TestMonitoringBundleEndpointRequiresTokenAndReturnsPublishedFiles(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "monitoring.db")
	monitoringController := monitoringimpl.NewController(dbPath)
	state, err := monitoringController.State(context.Background())
	if err != nil {
		t.Fatalf("State returned error: %v", err)
	}
	revision, err := monitoringController.Publish(context.Background(), state.Config, "tester", "initial")
	if err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}

	cfg := &config.Config{Server: config.ServerConfig{Listen: ":8080"}}
	handler := controller.NewServer(cfg, &fakeService{}, controller.WithMonitoringController(monitoringController))

	unauthorized := httptest.NewRequest(http.MethodGet, "/api/config/v1/bundle/vmagent", nil)
	unauthorizedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(unauthorizedRecorder, unauthorized)
	if unauthorizedRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauthorizedRecorder.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/config/v1/bundle/vmagent", nil)
	request.Header.Set("Authorization", "Bearer "+state.Config.SyncToken)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var bundle monitoring.SyncBundle
	if err := json.Unmarshal(recorder.Body.Bytes(), &bundle); err != nil {
		t.Fatalf("decode bundle: %v", err)
	}
	if bundle.Version != revision.Version || bundle.Files["vmagent.yml"] == "" {
		t.Fatalf("unexpected bundle: %#v", bundle)
	}

	rulesRequest := httptest.NewRequest(http.MethodGet, "/api/config/v1/vmalert/rules.yml", nil)
	rulesRequest.Header.Set("Authorization", "Bearer "+state.Config.SyncToken)
	rulesRecorder := httptest.NewRecorder()
	handler.ServeHTTP(rulesRecorder, rulesRequest)
	if rulesRecorder.Code != http.StatusOK || !strings.Contains(rulesRecorder.Body.String(), "groups:") {
		t.Fatalf("expected vmalert YAML document, got %d: %s", rulesRecorder.Code, rulesRecorder.Body.String())
	}

	lokiRequest := httptest.NewRequest(http.MethodGet, "/api/config/v1/bundle/loki", nil)
	lokiRequest.Header.Set("Authorization", "Bearer "+state.Config.SyncToken)
	lokiRecorder := httptest.NewRecorder()
	handler.ServeHTTP(lokiRecorder, lokiRequest)
	if lokiRecorder.Code != http.StatusOK {
		t.Fatalf("expected Loki bundle 200, got %d: %s", lokiRecorder.Code, lokiRecorder.Body.String())
	}
	var lokiBundle monitoring.SyncBundle
	if err := json.Unmarshal(lokiRecorder.Body.Bytes(), &lokiBundle); err != nil {
		t.Fatalf("decode Loki bundle: %v", err)
	}
	if lokiBundle.Files["fake/alert_rules.yaml"] == "" {
		t.Fatalf("expected Loki rules file, got %#v", lokiBundle.Files)
	}

	discoveryRequest := httptest.NewRequest(http.MethodGet, "/api/config/v1/http-sd/vmagent", nil)
	discoveryRequest.Header.Set("Authorization", "Bearer "+state.Config.SyncToken)
	discoveryRecorder := httptest.NewRecorder()
	handler.ServeHTTP(discoveryRecorder, discoveryRequest)
	if discoveryRecorder.Code != http.StatusOK {
		t.Fatalf("expected HTTP SD 200, got %d: %s", discoveryRecorder.Code, discoveryRecorder.Body.String())
	}
	var targetGroups []monitoring.HTTPTargetGroup
	if err := json.Unmarshal(discoveryRecorder.Body.Bytes(), &targetGroups); err != nil {
		t.Fatalf("decode HTTP SD response: %v", err)
	}
	if len(targetGroups) != 1 || len(targetGroups[0].Targets) != 1 || targetGroups[0].Targets[0] != "localhost:8429" {
		t.Fatalf("unexpected HTTP SD response: %#v", targetGroups)
	}
}

func (f *fakeService) Handle(_ context.Context, payload model.AlertmanagerWebhook, rawQuery url.Values) (model.DeliveryResult, error) {
	f.payload = payload
	f.rawQuery = rawQuery
	return model.DeliveryResult{
		Received:  len(payload.Alerts),
		Delivered: map[string]int{"feishu": 1, "email": 2},
	}, nil
}

func TestPrometheusAlertEndpointAcceptsAlertmanagerWebhook(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Listen: ":8080"}}
	svc := &fakeService{}
	handler := controller.NewServer(cfg, svc)

	body := map[string]any{
		"receiver": "default",
		"status":   "firing",
		"alerts": []map[string]any{
			{
				"status": "firing",
				"labels": map[string]string{
					"alertname": "NodeDown",
					"severity":  "critical",
				},
				"annotations": map[string]string{
					"summary": "node is down",
				},
				"startsAt": "2026-07-20T14:30:00Z",
				"endsAt":   "0001-01-01T00:00:00Z",
			},
		},
	}

	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/prometheusalert?fsurl=ignored&type=fs", bytes.NewReader(data))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if svc.payload.Status != "firing" {
		t.Fatalf("expected payload status to be firing, got %q", svc.payload.Status)
	}
	if svc.rawQuery.Get("fsurl") != "ignored" {
		t.Fatalf("expected legacy query to be forwarded for warning logging")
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
		t.Fatalf("expected status to be ok, got %q", response.Status)
	}
	if response.Received != 1 {
		t.Fatalf("expected received to be 1, got %d", response.Received)
	}
	if got := response.Delivered["feishu"]; got != 1 {
		t.Fatalf("expected feishu delivered count to be 1, got %d", got)
	}
	if got := response.Delivered["email"]; got != 2 {
		t.Fatalf("expected email delivered count to be 2, got %d", got)
	}
}

func TestPrometheusAlertEndpointRejectsNonPost(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Listen: ":8080"}}
	svc := &fakeService{}
	handler := controller.NewServer(cfg, svc)

	req := httptest.NewRequest(http.MethodGet, "/prometheusalert", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodPost {
		t.Fatalf("expected Allow header to be %q, got %q", http.MethodPost, got)
	}
}

func TestPrometheusAlertEndpointRejectsInvalidJSON(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Listen: ":8080"}}
	svc := &fakeService{}
	handler := controller.NewServer(cfg, svc)

	req := httptest.NewRequest(http.MethodPost, "/prometheusalert", strings.NewReader("{"))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestPrometheusAlertEndpointRejectsTrailingJSONContent(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Listen: ":8080"}}
	svc := &fakeService{}
	handler := controller.NewServer(cfg, svc)

	tests := []struct {
		name string
		body string
	}{
		{
			name: "multiple_json_documents",
			body: `{"receiver":"default","status":"firing","alerts":[]}{"extra":true} `,
		},
		{
			name: "non_whitespace_after_document",
			body: `{"receiver":"default","status":"firing","alerts":[]} x`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/prometheusalert", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", rec.Code)
			}
		})
	}
}

func TestPrometheusAlertEndpointRejectsOversizedBody(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Listen: ":8080"}}
	svc := &fakeService{}
	handler := controller.NewServer(cfg, svc)

	body := `{"receiver":"default","status":"firing","alerts":[{"annotations":{"summary":"` +
		strings.Repeat("a", 2<<20) +
		`"}}]}`

	req := httptest.NewRequest(http.MethodPost, "/prometheusalert", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rec.Code)
	}
	matched, err := regexp.MatchString(`(?i)too large|request body too large`, rec.Body.String())
	if err != nil {
		t.Fatalf("MatchString returned error: %v", err)
	}
	if !matched {
		t.Fatalf("expected oversized body error message, got %q", rec.Body.String())
	}
}

func TestHealthEndpointsReturnOK(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Listen: ":8080"}}
	svc := &fakeService{}
	handler := controller.NewServer(cfg, svc)

	for _, path := range []string{"/healthz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}
			if strings.TrimSpace(rec.Body.String()) != "ok" {
				t.Fatalf("expected body to be ok, got %q", rec.Body.String())
			}
		})
	}
}

func TestStatusEndpointReturnsListenAddress(t *testing.T) {
	cfg := &config.Config{
		Server: config.ServerConfig{Listen: ":8080"},
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{Enabled: true},
			Email:  config.EmailProvider{Enabled: false},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu": {Type: "feishu"},
			"ops_mail":   {Type: "email"},
		},
		Routing: config.RoutingConfig{
			Routes: []config.RouteConfig{
				{Name: "critical"},
			},
		},
	}
	svc := &fakeService{}
	handler := controller.NewServer(cfg, svc, controller.WithVersion("test"), controller.WithConfigPath("/tmp/config.yaml"))

	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var got struct {
		Version    string          `json:"version"`
		ConfigPath string          `json:"config_path"`
		Listen     string          `json:"listen"`
		Providers  map[string]bool `json:"providers"`
		Receivers  []string        `json:"receivers"`
		Routes     []string        `json:"routes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}
	if got.Version != "test" {
		t.Fatalf("expected version to be test, got %q", got.Version)
	}
	if got.ConfigPath != "/tmp/config.yaml" {
		t.Fatalf("expected config path to be /tmp/config.yaml, got %q", got.ConfigPath)
	}
	if got.Listen != ":8080" {
		t.Fatalf("expected listen address to be :8080, got %q", got.Listen)
	}
	if !got.Providers["feishu"] {
		t.Fatalf("expected feishu provider to be enabled")
	}
	if got.Providers["email"] {
		t.Fatalf("expected email provider to be disabled")
	}
	if strings.Join(got.Receivers, ",") != "ops_feishu,ops_mail" {
		t.Fatalf("expected receivers to be sorted, got %v", got.Receivers)
	}
	if strings.Join(got.Routes, ",") != "critical" {
		t.Fatalf("expected routes to contain critical, got %v", got.Routes)
	}
}
