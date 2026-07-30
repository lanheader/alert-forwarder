package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const maxRequestBodyBytes = 1 << 20

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	limitedBody := http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer limitedBody.Close()
	decoder := json.NewDecoder(limitedBody)
	if err := decoder.Decode(target); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json")
		return err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "invalid json")
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, map[string]any{
		"error":   strings.TrimSpace(message),
		"status":  "error",
		"ts_unix": time.Now().Unix(),
	})
}
