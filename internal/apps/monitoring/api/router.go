package api

import (
	"context"
	"net/http"
	"strings"

	"alert-forwarder/internal/apps/monitoring"
	"alert-forwarder/internal/runtimecfg"
)

type RuntimeSettingsProvider interface {
	CurrentRuntimeSettings() runtimecfg.RuntimeSettings
}

type Dependencies struct {
	Service         monitoring.Service
	RuntimeSettings RuntimeSettingsProvider
	VerifyWrite     func(*http.Request) bool
	Username        func(context.Context) string
}

type Handler struct {
	monitoring  monitoring.Service
	service     RuntimeSettingsProvider
	verifyWrite func(*http.Request) bool
	username    func(context.Context) string
}

func New(deps Dependencies) *Handler {
	return &Handler{
		monitoring:  deps.Service,
		service:     deps.RuntimeSettings,
		verifyWrite: deps.VerifyWrite,
		username:    deps.Username,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/web/monitoring":
		h.requireMethod(w, r, http.MethodGet, h.handleAPIMonitoringState)
	case r.URL.Path == "/api/web/monitoring/draft":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringDraft)
	case r.URL.Path == "/api/web/monitoring/apply":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringApply)
	case r.URL.Path == "/api/web/monitoring/preview":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringPreview)
	case r.URL.Path == "/api/web/monitoring/application-manifest":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringApplicationManifest)
	case r.URL.Path == "/api/web/monitoring/application/save":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringApplicationSave)
	case r.URL.Path == "/api/web/monitoring/application/delete":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringApplicationDelete)
	case r.URL.Path == "/api/web/monitoring/application/parameterize":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringApplicationParameterize)
	case r.URL.Path == "/api/web/monitoring/import-rules":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringImportRules)
	case r.URL.Path == "/api/web/monitoring/test-promql":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringTestPromQL)
	case r.URL.Path == "/api/web/monitoring/metricsql-suggestions":
		h.requireMethod(w, r, http.MethodGet, h.handleAPIMonitoringMetricsQLSuggestions)
	case r.URL.Path == "/api/web/monitoring/preflight":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringPreflight)
	case r.URL.Path == "/api/web/monitoring/publish":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringPublish)
	case r.URL.Path == "/api/web/monitoring/deploy":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringDeploy)
	case r.URL.Path == "/api/web/monitoring/install":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringInstall)
	case r.URL.Path == "/api/web/monitoring/rollback":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringRollback)
	case r.URL.Path == "/api/web/monitoring/uninstall":
		h.requireMethod(w, r, http.MethodPost, h.handleAPIMonitoringUninstall)
	case r.URL.Path == "/api/web/monitoring/status":
		h.requireMethod(w, r, http.MethodGet, h.handleAPIMonitoringStatus)
	case strings.HasPrefix(r.URL.Path, "/api/web/monitoring/revisions/"):
		h.requireMethod(w, r, http.MethodGet, h.handleAPIMonitoringRevision)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) requireMethod(w http.ResponseWriter, r *http.Request, method string, next http.HandlerFunc) {
	if r.Method != method {
		w.Header().Set("Allow", method)
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	next(w, r)
}
