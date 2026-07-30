package httpjson

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alert-forwarder"}`))
	recorder := httptest.NewRecorder()
	var payload struct {
		Name string `json:"name"`
	}

	if err := Decode(recorder, request, &payload); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if payload.Name != "alert-forwarder" {
		t.Fatalf("Decode() name = %q, want alert-forwarder", payload.Name)
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("Decode() status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestDecodeRejectsTrailingJSON(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"first"} {"name":"second"}`))
	recorder := httptest.NewRecorder()
	var payload map[string]any

	if err := Decode(recorder, request, &payload); err == nil {
		t.Fatal("Decode() error = nil, want trailing JSON error")
	}
	assertErrorResponse(t, recorder, http.StatusBadRequest, "invalid json")
}

func TestDecodeRejectsOversizedBody(t *testing.T) {
	body := `{"value":"` + strings.Repeat("x", DefaultMaxBodyBytes) + `"}`
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	var payload map[string]any

	if err := Decode(recorder, request, &payload); err == nil {
		t.Fatal("Decode() error = nil, want request body too large error")
	}
	assertErrorResponse(t, recorder, http.StatusBadRequest, "invalid json")
}

func TestWriteError(t *testing.T) {
	recorder := httptest.NewRecorder()
	WriteError(recorder, http.StatusUnprocessableEntity, "  invalid manifest  ")

	assertErrorResponse(t, recorder, http.StatusUnprocessableEntity, "invalid manifest")
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", contentType)
	}
}

func assertErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int, wantMessage string) {
	t.Helper()
	if recorder.Code != wantStatus {
		t.Fatalf("status = %d, want %d", recorder.Code, wantStatus)
	}
	var response struct {
		Error  string `json:"error"`
		Status string `json:"status"`
		TSUnix int64  `json:"ts_unix"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error != wantMessage || response.Status != "error" || response.TSUnix <= 0 {
		t.Fatalf("response = %+v", response)
	}
}
