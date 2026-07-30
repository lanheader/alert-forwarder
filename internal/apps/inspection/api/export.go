package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"alert-forwarder/internal/apps/inspection"
)

type ReportService interface {
	GenerateInspectionReport(context.Context, inspection.GenerateRequest) (inspection.InspectionReport, error)
}

type RequestBuilder func(*http.Request) (inspection.GenerateRequest, string)

type Handler struct {
	service      ReportService
	buildRequest RequestBuilder
}

func New(service ReportService, buildRequest RequestBuilder) *Handler {
	return &Handler{service: service, buildRequest: buildRequest}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.service == nil || h.buildRequest == nil {
		http.Error(w, "inspection api is unavailable", http.StatusServiceUnavailable)
		return
	}

	request, namespace := h.buildRequest(r)
	report, err := h.service.GenerateInspectionReport(r.Context(), request)
	if err != nil {
		http.Error(w, "failed to export inspection report", http.StatusInternalServerError)
		return
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	timestamp := time.Now().UTC().Format("20060102-150405")
	switch format {
	case "", "markdown", "md":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fmt.Sprintf("inspection-report-%s-%s.md", namespace, timestamp)))
		_, _ = w.Write([]byte(inspection.RenderMarkdown(report)))
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fmt.Sprintf("inspection-report-%s-%s.json", namespace, timestamp)))
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(report)
	default:
		http.Error(w, "unsupported export format", http.StatusBadRequest)
	}
}
