package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"alert-forwarder/internal/apps/console"
	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/apps/inspection"
	inspectionapi "alert-forwarder/internal/apps/inspection/api"
	"alert-forwarder/internal/apps/monitoring"
	monitoringapi "alert-forwarder/internal/apps/monitoring/api"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/webauth"
)

type Deps struct {
	AdminUsername     string
	AdminPasswordHash string
	SessionManager    *webauth.SessionManager
	Config            *config.Config
	Service           console.Service
	Monitoring        monitoring.Service
	History           console.HistoryRepository
}

type userContextKey struct{}

type handler struct {
	adminUsername     string
	adminPasswordHash string
	sessions          *webauth.SessionManager
	csrf              *csrfProtector
	cfg               *config.Config
	service           console.Service
	history           console.HistoryRepository
	monitoring        monitoring.Service
	monitoringAPI     http.Handler
	inspectionAPI     http.Handler
}

func RegisterWebUI(mux *http.ServeMux, deps Deps) {
	if mux == nil {
		panic("console api: mux is nil")
	}
	if strings.TrimSpace(deps.AdminUsername) == "" {
		panic("console api: admin username is required")
	}
	if strings.TrimSpace(deps.AdminPasswordHash) == "" {
		panic("console api: admin password hash is required")
	}
	if deps.SessionManager == nil {
		panic("console api: session manager is required")
	}
	if deps.Config == nil {
		panic("console api: config is required")
	}
	if deps.Service == nil {
		panic("console api: service is required")
	}

	h := &handler{
		adminUsername:     deps.AdminUsername,
		adminPasswordHash: deps.AdminPasswordHash,
		sessions:          deps.SessionManager,
		csrf:              newCSRFProtector(),
		cfg:               deps.Config,
		service:           deps.Service,
		history:           deps.History,
		monitoring:        deps.Monitoring,
	}
	h.monitoringAPI = monitoringapi.New(monitoringapi.Dependencies{
		Service:         deps.Monitoring,
		RuntimeSettings: deps.Service,
		VerifyWrite:     h.csrf.verify,
		Username:        usernameFromContext,
	})
	h.inspectionAPI = inspectionapi.New(deps.Service, func(r *http.Request) (inspection.GenerateRequest, string) {
		filters := parseReportFilterInput(r.URL.Query(), h.cfg)
		return buildReportRequest(filters), filters.Namespace
	})
	if h.history == nil {
		h.history = emptyHistoryRepository{}
	}

	mux.HandleFunc("/api/web/login", h.handleAPILogin)
	mux.Handle("/api/web/", h.requireAPILogin(http.HandlerFunc(h.routeAPI)))
}

type emptyHistoryRepository struct{}

func (emptyHistoryRepository) ListPageData(context.Context, console.HistoryFilter, int, int, int, int) (console.HistoryPageData, error) {
	return console.HistoryPageData{}, nil
}

func (emptyHistoryRepository) Get(context.Context, int64) (console.HistoryDetail, error) {
	return console.HistoryDetail{}, console.ErrHistoryNotFound
}

func (emptyHistoryRepository) HitCountsByConfig(context.Context) (map[string]int, error) {
	return map[string]int{}, nil
}

func (h *handler) requireAPILogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, ok := h.sessions.Username(r)
		if !ok {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, username)))
	})
}

func (h *handler) newShellViewModel(title, heading, description, activePath, csrfToken string, r *http.Request) pageShellViewModel {
	return pageShellViewModel{
		Title:       title,
		Heading:     heading,
		Description: description,
		Username:    usernameFromContext(r.Context()),
		CSRFToken:   csrfToken,
		Navigation:  buildNavigation(activePath),
	}
}

func (h *handler) methodNotAllowed(w http.ResponseWriter, methods ...string) {
	w.Header().Set("Allow", strings.Join(methods, ", "))
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func usernameFromContext(ctx context.Context) string {
	username, _ := ctx.Value(userContextKey{}).(string)
	return username
}

func (h *handler) resolveNamespaceOptions(ctx context.Context, settings runtimecfg.RuntimeSettings) []string {
	namespaces, err := h.service.ListNamespaces(ctx)
	if err == nil && len(namespaces) > 0 {
		return namespaces
	}
	fallback := make([]string, 0, 1+len(settings.RuntimeProfiles)+len(settings.AlertFilters.ExcludedNamespaces))
	fallback = append(fallback, settings.Inspect.DefaultNamespace)
	fallback = append(fallback, settings.AlertFilters.ExcludedNamespaces...)
	for _, profile := range settings.RuntimeProfiles {
		fallback = append(fallback, profile.Namespaces...)
	}
	return uniqueNormalizedStrings(fallback)
}

func validateReceiverSelection(settings runtimecfg.RuntimeSettings, receiverName string) error {
	receiverName = strings.TrimSpace(receiverName)
	if receiverName == "" {
		return fmt.Errorf("请选择接收器")
	}
	receiver, ok := settings.FindNotificationReceiver(receiverName)
	if !ok {
		return fmt.Errorf("接收器 %q 不存在", receiverName)
	}
	if !receiver.Enabled {
		return fmt.Errorf("接收器 %q 已停用", receiver.Name)
	}
	return nil
}

func extractRawPayloadViews(raw string) (string, string, string) {
	var payload model.AlertmanagerWebhook
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw, raw, prettyJSONText(raw)
	}
	labels := payload.CommonLabels
	annotations := payload.CommonAnnotations
	if len(labels) == 0 && len(payload.Alerts) > 0 {
		labels = payload.Alerts[0].Labels
	}
	if len(annotations) == 0 && len(payload.Alerts) > 0 {
		annotations = payload.Alerts[0].Annotations
	}
	payloadJSON, _ := json.MarshalIndent(payload, "", "  ")
	return prettyJSONMap(labels), prettyJSONMap(annotations), string(payloadJSON)
}

func prettyJSONMap(values map[string]string) string {
	if len(values) == 0 {
		return "{}"
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(data)
}

func prettyJSONText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var decoded any
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return trimmed
	}
	data, err := json.MarshalIndent(decoded, "", "  ")
	if err != nil {
		return trimmed
	}
	return string(data)
}

func formatDisplayTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	loc := time.FixedZone("CST", 8*60*60)
	return value.In(loc).Format("2006-01-02 15:04:05") + " 北京时间"
}

func formatOptionalTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return formatDisplayTime(value)
}

func displayChannelLines(lines []string) []string {
	displayed := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		receiver, rest, ok := strings.Cut(line, " (")
		if ok && strings.HasSuffix(rest, ")") {
			provider := strings.TrimSuffix(rest, ")")
			displayed = append(displayed, fmt.Sprintf("%s（%s）", receiver, displayProviderText(provider)))
			continue
		}
		displayed = append(displayed, line)
	}
	return displayed
}

func displayResultLines(lines []string) []string {
	displayed := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		receiver, result, ok := strings.Cut(line, ":")
		if !ok {
			displayed = append(displayed, line)
			continue
		}
		switch strings.ToLower(strings.TrimSpace(result)) {
		case "success":
			displayed = append(displayed, fmt.Sprintf("%s：成功", receiver))
		case "failed":
			displayed = append(displayed, fmt.Sprintf("%s：失败", receiver))
		default:
			displayed = append(displayed, fmt.Sprintf("%s：失败（%s）", receiver, strings.TrimSpace(result)))
		}
	}
	return displayed
}
