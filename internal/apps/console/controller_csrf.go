package console

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
)

const (
	csrfCookieName = "alert_forwarder_csrf"
	csrfFieldName  = "csrf_token"
)

type csrfProtector struct{}

func newCSRFProtector() *csrfProtector {
	return &csrfProtector{}
}

func (p *csrfProtector) ensureToken(w http.ResponseWriter, r *http.Request) string {
	if r != nil {
		if cookie, err := r.Cookie(csrfCookieName); err == nil {
			if token := strings.TrimSpace(cookie.Value); token != "" {
				return token
			}
		}
	}

	token, err := randomCSRFToken()
	if err != nil {
		return ""
	}

	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: false,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})

	return token
}

func (p *csrfProtector) verify(r *http.Request) bool {
	if r == nil {
		return false
	}

	cookie, err := r.Cookie(csrfCookieName)
	if err != nil {
		return false
	}

	expected := strings.TrimSpace(cookie.Value)
	if expected == "" {
		return false
	}

	actual := strings.TrimSpace(r.FormValue(csrfFieldName))
	if actual == "" {
		actual = strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
	}

	return actual != "" && expected == actual
}

func randomCSRFToken() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf[:]), nil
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
