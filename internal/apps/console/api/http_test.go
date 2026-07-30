package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	consoleapi "alert-forwarder/internal/apps/console/api"
	"alert-forwarder/internal/apps/inspection"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/webauth"

	"golang.org/x/crypto/bcrypt"
)

type fakeService struct {
	settings runtimecfg.RuntimeSettings
}

func (s *fakeService) CurrentRuntimeSettings() runtimecfg.RuntimeSettings { return s.settings }
func (s *fakeService) UpdateRuntimeSettings(_ context.Context, settings runtimecfg.RuntimeSettings) error {
	s.settings = settings
	return nil
}
func (s *fakeService) SendTestMessage(context.Context, string, string, string, string, string) error {
	return nil
}
func (s *fakeService) SendTestMessageWithConfig(context.Context, string, string, string, string, string, string) error {
	return nil
}
func (s *fakeService) GenerateInspectionReport(context.Context, inspection.GenerateRequest) (inspection.InspectionReport, error) {
	return inspection.InspectionReport{}, nil
}
func (s *fakeService) TestInspectionConnection(context.Context, runtimecfg.RuntimeSettings, string) (string, error) {
	return "ok", nil
}
func (s *fakeService) ListNamespaces(context.Context) ([]string, error) {
	return []string{"default"}, nil
}

func TestConsoleAPIRequiresLogin(t *testing.T) {
	handler := newConsoleHandler(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/web/session", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", recorder.Code)
	}
}

func TestConsoleAPILoginCreatesSession(t *testing.T) {
	handler := newConsoleHandler(t)
	body, _ := json.Marshal(map[string]string{"username": "admin", "password": "correct-password"})
	loginRecorder := httptest.NewRecorder()
	handler.ServeHTTP(loginRecorder, httptest.NewRequest(http.MethodPost, "/api/web/login", bytes.NewReader(body)))
	if loginRecorder.Code != http.StatusOK {
		t.Fatalf("expected login 200, got %d: %s", loginRecorder.Code, loginRecorder.Body.String())
	}

	sessionCookie := findCookie(t, loginRecorder.Result().Cookies(), "alert_forwarder_session")
	sessionRequest := httptest.NewRequest(http.MethodGet, "/api/web/session", nil)
	sessionRequest.AddCookie(sessionCookie)
	sessionRecorder := httptest.NewRecorder()
	handler.ServeHTTP(sessionRecorder, sessionRequest)
	if sessionRecorder.Code != http.StatusOK {
		t.Fatalf("expected session 200, got %d: %s", sessionRecorder.Code, sessionRecorder.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(sessionRecorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode session response: %v", err)
	}
	if payload["username"] != "admin" || payload["csrf_token"] == "" {
		t.Fatalf("unexpected session response: %#v", payload)
	}
}

func newConsoleHandler(t *testing.T) http.Handler {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	cfg := &config.Config{Storage: config.StorageConfig{SQLitePath: filepath.Join(t.TempDir(), "console.db")}}
	mux := http.NewServeMux()
	consoleapi.RegisterWebUI(mux, consoleapi.Deps{
		AdminUsername:     "admin",
		AdminPasswordHash: string(hash),
		SessionManager:    webauth.NewSessionManager("test-session-secret"),
		Config:            cfg,
		Service:           &fakeService{settings: runtimecfg.DefaultRuntimeSettings(cfg)},
	})
	return mux
}

func findCookie(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("cookie %q not found", name)
	return nil
}
