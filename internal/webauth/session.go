package webauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

const sessionCookieName = "alert_forwarder_session"

type SessionManager struct {
	secret     []byte
	cookieName string
	ttl        time.Duration
	now        func() time.Time

	mu       sync.RWMutex
	sessions map[string]session
}

type session struct {
	Username  string
	ExpiresAt time.Time
}

func NewSessionManager(secret string) *SessionManager {
	return &SessionManager{
		secret:     []byte(secret),
		cookieName: sessionCookieName,
		ttl:        12 * time.Hour,
		now:        time.Now,
		sessions:   make(map[string]session),
	}
}

func (m *SessionManager) Create(w http.ResponseWriter, username string) error {
	return m.create(w, username, false)
}

func (m *SessionManager) CreateForRequest(w http.ResponseWriter, r *http.Request, username string) error {
	return m.create(w, username, isSecureRequest(r))
}

func (m *SessionManager) create(w http.ResponseWriter, username string, secure bool) error {
	sessionID, err := randomToken(32)
	if err != nil {
		return err
	}

	expiresAt := m.now().Add(m.ttl)

	m.mu.Lock()
	m.sessions[sessionID] = session{
		Username:  username,
		ExpiresAt: expiresAt,
	}
	m.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     m.cookieName,
		Value:    m.cookieValue(sessionID),
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
		MaxAge:   int(m.ttl.Seconds()),
	})

	return nil
}

func (m *SessionManager) Username(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(m.cookieName)
	if err != nil {
		return "", false
	}

	sessionID, ok := m.parseCookieValue(cookie.Value)
	if !ok {
		return "", false
	}

	m.mu.RLock()
	current, exists := m.sessions[sessionID]
	m.mu.RUnlock()
	if !exists {
		return "", false
	}

	if m.now().After(current.ExpiresAt) {
		m.mu.Lock()
		delete(m.sessions, sessionID)
		m.mu.Unlock()
		return "", false
	}

	return current.Username, true
}

func (m *SessionManager) Clear(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(m.cookieName); err == nil {
		if sessionID, ok := m.parseCookieValue(cookie.Value); ok {
			m.mu.Lock()
			delete(m.sessions, sessionID)
			m.mu.Unlock()
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name:     m.cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

func (m *SessionManager) cookieValue(sessionID string) string {
	return sessionID + "." + m.sign(sessionID)
}

func (m *SessionManager) parseCookieValue(value string) (string, bool) {
	sessionID, signature, ok := strings.Cut(value, ".")
	if !ok || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(signature) == "" {
		return "", false
	}

	expected := m.sign(sessionID)
	if !hmac.Equal([]byte(signature), []byte(expected)) {
		return "", false
	}

	return sessionID, true
}

func (m *SessionManager) sign(sessionID string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(sessionID))
	return hex.EncodeToString(mac.Sum(nil))
}

func randomToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}

func isSecureRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}

	forwardedProto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if forwardedProto == "" {
		return false
	}

	firstValue, _, _ := strings.Cut(forwardedProto, ",")
	return strings.EqualFold(strings.TrimSpace(firstValue), "https")
}
