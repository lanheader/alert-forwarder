package redact

import (
	"net/url"
	"strings"
)

const (
	redactedValue = "[redacted]"
	redactedURL   = "[redacted-url]"
)

func URL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil {
		return redactedURL
	}

	if parsed.Scheme == "" || parsed.Host == "" {
		return redactedURL
	}

	return parsed.Scheme + "://" + parsed.Host + "/..."
}

func Secret(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	return redactedValue
}

func ErrorText(err error, secrets ...string) string {
	if err == nil {
		return ""
	}

	message := err.Error()
	for _, secret := range secrets {
		secret = strings.TrimSpace(secret)
		if secret == "" {
			continue
		}

		replacement := Secret(secret)
		if strings.Contains(secret, "://") {
			replacement = URL(secret)
		}

		message = strings.ReplaceAll(message, secret, replacement)
	}

	return message
}
