package httpjson

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const DefaultMaxBodyBytes = 1 << 20

func Decode(w http.ResponseWriter, r *http.Request, target any) error {
	limitedBody := http.MaxBytesReader(w, r.Body, DefaultMaxBodyBytes)
	defer limitedBody.Close()

	decoder := json.NewDecoder(limitedBody)
	if err := decoder.Decode(target); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid json")
		return err
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		WriteError(w, http.StatusBadRequest, "invalid json")
		if err == nil {
			return errors.New("request body must contain a single JSON value")
		}
		return err
	}
	return nil
}

func Write(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteError(w http.ResponseWriter, statusCode int, message string) {
	Write(w, statusCode, map[string]any{
		"error":   strings.TrimSpace(message),
		"status":  "error",
		"ts_unix": time.Now().Unix(),
	})
}
