package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"alert-forwarder/internal/apps/forwarding/model"
	"alert-forwarder/internal/apps/monitoring"
	"alert-forwarder/internal/logging"
)

const maxAlertmanagerWebhookBodyBytes = 1 << 20

func (s *server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (s *server) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (s *server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	receiverNames := make([]string, 0, len(s.cfg.Receivers))
	for name := range s.cfg.Receivers {
		receiverNames = append(receiverNames, name)
	}
	sort.Strings(receiverNames)

	routeNames := make([]string, 0, len(s.cfg.Routing.Routes))
	for _, route := range s.cfg.Routing.Routes {
		if route.Name == "" {
			continue
		}
		routeNames = append(routeNames, route.Name)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":     s.version,
		"config_path": s.configPath,
		"listen":      s.cfg.Server.Listen,
		"providers": map[string]bool{
			"feishu": s.cfg.Providers.Feishu.Enabled,
			"email":  s.cfg.Providers.Email.Enabled,
		},
		"receivers": receiverNames,
		"routes":    routeNames,
	})
}

func (s *server) handlePrometheusAlert(w http.ResponseWriter, r *http.Request) {
	requestID := requestIDFromHeaderOrGenerate(r)
	w.Header().Set("X-Request-Id", requestID)

	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if s.svc == nil {
		http.Error(w, "service unavailable", http.StatusInternalServerError)
		return
	}

	ctx := logging.WithRequestID(r.Context(), requestID)

	payload, err := decodeAlertmanagerWebhook(w, r)
	if err != nil {
		s.logger.Warn("alert request rejected", map[string]any{
			"request_id": requestID,
			"error":      err.Error(),
		})
		return
	}

	result, err := s.svc.Handle(ctx, payload, r.URL.Query())
	if err != nil {
		s.logger.Error("alert request failed", map[string]any{
			"request_id": requestID,
			"error":      err.Error(),
		})
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"received": result.Received,
		"delivered": func() map[string]int {
			if result.Delivered == nil {
				return map[string]int{}
			}
			return result.Delivered
		}(),
	})
}

func (s *server) handleMonitoringBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.monitoring == nil {
		http.Error(w, "monitoring configuration is unavailable", http.StatusServiceUnavailable)
		return
	}
	component := strings.TrimPrefix(r.URL.Path, "/api/config/v1/bundle/")
	if component == "" || strings.Contains(component, "/") {
		http.NotFound(w, r)
		return
	}
	authorization := strings.TrimSpace(r.Header.Get("Authorization"))
	token := strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
	bundle, err := s.monitoring.SyncBundle(r.Context(), component, token)
	if errors.Is(err, monitoring.ErrInvalidSyncToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("ETag", `"`+bundle.Checksum+`"`)
	writeJSON(w, http.StatusOK, bundle)
}

func (s *server) handleMonitoringConfigDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.monitoring == nil {
		http.Error(w, "monitoring configuration is unavailable", http.StatusServiceUnavailable)
		return
	}
	component, fileName := "", ""
	switch r.URL.Path {
	case "/api/config/v1/vmagent/scrape.yml":
		component, fileName = "vmagent", "vmagent.yml"
	case "/api/config/v1/vmalert/rules.yml":
		component, fileName = "vmalert", "rules.yml"
	default:
		http.NotFound(w, r)
		return
	}
	authorization := strings.TrimSpace(r.Header.Get("Authorization"))
	token := strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
	bundle, err := s.monitoring.SyncBundle(r.Context(), component, token)
	if errors.Is(err, monitoring.ErrInvalidSyncToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", `"`+bundle.Checksum+`"`)
	_, _ = w.Write([]byte(bundle.Files[fileName]))
}

func (s *server) handleMonitoringHTTPDiscovery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.monitoring == nil {
		http.Error(w, "monitoring configuration is unavailable", http.StatusServiceUnavailable)
		return
	}
	rawJobID := strings.TrimPrefix(r.URL.Path, "/api/config/v1/http-sd/")
	jobID, err := url.PathUnescape(rawJobID)
	if err != nil || jobID == "" || strings.Contains(jobID, "/") {
		http.NotFound(w, r)
		return
	}
	authorization := strings.TrimSpace(r.Header.Get("Authorization"))
	token := strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
	groups, checksum, err := s.monitoring.HTTPDiscovery(r.Context(), jobID, token)
	if errors.Is(err, monitoring.ErrInvalidSyncToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if errors.Is(err, monitoring.ErrDiscoveryJobNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("ETag", `"`+checksum+`"`)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, groups)
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeAlertmanagerWebhook(w http.ResponseWriter, r *http.Request) (model.AlertmanagerWebhook, error) {
	limitedBody := http.MaxBytesReader(w, r.Body, maxAlertmanagerWebhookBodyBytes)
	defer limitedBody.Close()

	decoder := json.NewDecoder(limitedBody)

	var payload model.AlertmanagerWebhook
	if err := decoder.Decode(&payload); err != nil {
		writeDecodeError(w, err)
		return model.AlertmanagerWebhook{}, err
	}

	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return model.AlertmanagerWebhook{}, err
	}

	return payload, nil
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}

	http.Error(w, "invalid json", http.StatusBadRequest)
}
