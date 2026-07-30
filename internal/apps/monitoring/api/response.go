package api

import (
	"strings"

	"alert-forwarder/internal/httpjson"
)

var decodeJSONBody = httpjson.Decode
var writeJSON = httpjson.Write
var writeAPIError = httpjson.WriteError

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
