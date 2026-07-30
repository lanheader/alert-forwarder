package webauth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionManagerRejectsForgedCookie(t *testing.T) {
	manager := NewSessionManager("test-session-secret")
	rec := httptest.NewRecorder()

	if err := manager.Create(rec, "admin"); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	cookie := findSessionCookie(t, rec)
	cookie.Value = cookie.Value + "tampered"

	req := httptest.NewRequest(http.MethodGet, "/ui/history", nil)
	req.AddCookie(cookie)

	if username, ok := manager.Username(req); ok || username != "" {
		t.Fatalf("expected forged cookie to be rejected, got username=%q ok=%v", username, ok)
	}
}

func TestSessionManagerRejectsExpiredSession(t *testing.T) {
	manager := NewSessionManager("test-session-secret")
	baseTime := time.Date(2026, time.July, 20, 9, 0, 0, 0, time.UTC)
	manager.now = func() time.Time { return baseTime }

	rec := httptest.NewRecorder()
	if err := manager.Create(rec, "admin"); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	cookie := findSessionCookie(t, rec)
	manager.now = func() time.Time { return baseTime.Add(manager.ttl + time.Second) }

	req := httptest.NewRequest(http.MethodGet, "/ui/history", nil)
	req.AddCookie(cookie)

	if username, ok := manager.Username(req); ok || username != "" {
		t.Fatalf("expected expired session to be rejected, got username=%q ok=%v", username, ok)
	}
	if len(manager.sessions) != 0 {
		t.Fatalf("expected expired session to be deleted from store")
	}
}

func TestIsSecureRequest(t *testing.T) {
	tests := []struct {
		name   string
		target string
		header string
		want   bool
	}{
		{
			name:   "plain_http",
			target: "http://example.com/login",
			want:   false,
		},
		{
			name:   "https_request",
			target: "https://example.com/login",
			want:   true,
		},
		{
			name:   "forwarded_proto_https",
			target: "http://example.com/login",
			header: "https",
			want:   true,
		},
		{
			name:   "forwarded_proto_list",
			target: "http://example.com/login",
			header: "https, http",
			want:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.header != "" {
				req.Header.Set("X-Forwarded-Proto", tc.header)
			}

			if got := isSecureRequest(req); got != tc.want {
				t.Fatalf("expected secure=%v, got %v", tc.want, got)
			}
		})
	}
}

func findSessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}

	t.Fatalf("expected cookie %q to be set", sessionCookieName)
	return nil
}
