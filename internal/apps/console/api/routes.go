package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"alert-forwarder/internal/httpjson"
	"alert-forwarder/internal/kubeaccess"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/webauth"
)

var decodeJSONBody = httpjson.Decode
var writeJSON = httpjson.Write
var writeAPIError = httpjson.WriteError

type apiSessionResponse struct {
	Username   string             `json:"username"`
	CSRFToken  string             `json:"csrf_token"`
	Navigation []navItemViewModel `json:"navigation"`
	LoginURL   string             `json:"login_url"`
	LogoutURL  string             `json:"logout_url"`
	HomeURL    string             `json:"home_url"`
}

type apiLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type apiInspectEndpointRequest struct {
	ConnectionMode     string `json:"connection_mode"`
	URL                string `json:"url"`
	Timeout            string `json:"timeout"`
	BearerToken        string `json:"bearer_token"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	CAFile             string `json:"ca_file"`
}

type apiSettingsUpdateRequest struct {
	ClusterName           string                    `json:"cluster_name"`
	DefaultNamespace      string                    `json:"default_namespace"`
	DefaultWindowHours    int                       `json:"default_window_hours"`
	MicroserviceJob       string                    `json:"microservice_job"`
	MiddlewareApps        []string                  `json:"middleware_apps"`
	Prometheus            apiInspectEndpointRequest `json:"prometheus"`
	Loki                  apiInspectEndpointRequest `json:"loki"`
	Kubernetes            apiInspectEndpointRequest `json:"kubernetes"`
	AlertFilterEnabled    bool                      `json:"alert_filter_enabled"`
	AlertFilterNamespaces []string                  `json:"alert_filter_namespaces"`
}

type apiConnectionTestRequest struct {
	Target   string                   `json:"target"`
	Settings apiSettingsUpdateRequest `json:"settings"`
}

type apiDefaultTemplateRequest struct {
	DefaultEnabled       bool              `json:"default_enabled"`
	TemplateTitlePrefix  string            `json:"template_title_prefix"`
	MessageTitleTemplate string            `json:"message_title_template"`
	MessageBodyTemplate  string            `json:"message_body_template"`
	ShowAlertButton      bool              `json:"show_alert_button"`
	AlertLinkEnabled     bool              `json:"alert_link_enabled"`
	AlertLinkLabel       string            `json:"alert_link_label"`
	ColorOverrides       map[string]string `json:"color_overrides"`
	TestMessageDefaults  struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Level   string `json:"level"`
		Status  string `json:"status"`
	} `json:"test_message_defaults"`
	RetentionDays int `json:"retention_days"`
}

type apiRuntimeProfileRequest struct {
	Index                int               `json:"index"`
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	Priority             int               `json:"priority"`
	Enabled              bool              `json:"enabled"`
	Namespace            string            `json:"namespace"`
	TemplateTitlePrefix  string            `json:"template_title_prefix"`
	MessageTitleTemplate string            `json:"message_title_template"`
	MessageBodyTemplate  string            `json:"message_body_template"`
	ShowAlertButton      bool              `json:"show_alert_button"`
	AlertLinkEnabled     bool              `json:"alert_link_enabled"`
	AlertLinkLabel       string            `json:"alert_link_label"`
	ColorOverrides       map[string]string `json:"color_overrides"`
	ReceiverIDs          []string          `json:"receiver_ids"`
}

type apiRuntimeProfileDeleteRequest struct {
	Index int `json:"index"`
}

type apiTestSendRequest struct {
	ConfigID     string `json:"config_id"`
	ReceiverName string `json:"receiver_name"`
	Title        string `json:"title"`
	Content      string `json:"content"`
	Level        string `json:"level"`
	Status       string `json:"status"`
}

func (h *handler) routeAPI(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/web/monitoring") {
		h.monitoringAPI.ServeHTTP(w, r)
		return
	}
	switch {
	case r.URL.Path == "/api/web/session":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPISession(w, r)
	case r.URL.Path == "/api/web/logout":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPILogout(w, r)
	case r.URL.Path == "/api/web/report":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIReport(w, r)
	case r.URL.Path == "/api/web/report/export":
		h.inspectionAPI.ServeHTTP(w, r)
	case r.URL.Path == "/api/web/history":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIHistory(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/web/history/"):
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIHistoryDetail(w, r)
	case r.URL.Path == "/api/web/settings":
		switch r.Method {
		case http.MethodGet:
			h.handleAPISettingsGet(w, r)
		case http.MethodPost:
			h.handleAPISettingsPost(w, r)
		default:
			h.methodNotAllowed(w, http.MethodGet, http.MethodPost)
		}
	case r.URL.Path == "/api/web/settings/test-connection":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPISettingsConnectionTest(w, r)
	case r.URL.Path == "/api/web/receivers":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIReceiverList(w, r)
	case r.URL.Path == "/api/web/receivers/new":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIReceiverNew(w, r)
	case r.URL.Path == "/api/web/receivers/save":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIReceiverSave(w, r)
	case r.URL.Path == "/api/web/receivers/delete":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIReceiverDelete(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/web/receivers/"):
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIReceiverGet(w, r)
	case r.URL.Path == "/api/web/template":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPITemplateList(w, r)
	case r.URL.Path == "/api/web/template/default":
		switch r.Method {
		case http.MethodGet:
			h.handleAPITemplateDefaultGet(w, r)
		case http.MethodPost:
			h.handleAPITemplateDefaultPost(w, r)
		default:
			h.methodNotAllowed(w, http.MethodGet, http.MethodPost)
		}
	case r.URL.Path == "/api/web/template/profile/new":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPITemplateProfileNew(w, r)
	case r.URL.Path == "/api/web/template/profile/save":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPITemplateProfileSave(w, r)
	case r.URL.Path == "/api/web/template/profile/delete":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPITemplateProfileDelete(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/web/template/profile/"):
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPITemplateProfileGet(w, r)
	case r.URL.Path == "/api/web/test":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPITestSendGet(w, r)
	case r.URL.Path == "/api/web/test/send":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPITestSendPost(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *handler) handleAPILogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req apiLoginRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	username := strings.TrimSpace(req.Username)
	password := req.Password

	if username != h.adminUsername || webauth.ComparePasswordHash(h.adminPasswordHash, password) != nil {
		writeAPIError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}

	if err := h.sessions.CreateForRequest(w, r, username); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "ok",
		"message":      "登录成功",
		"redirect_url": "/ui/report",
	})
}

func (h *handler) handleAPISession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, apiSessionResponse{
		Username:   usernameFromContext(r.Context()),
		CSRFToken:  h.csrf.ensureToken(w, r),
		Navigation: buildNavigation(""),
		LoginURL:   "/login",
		LogoutURL:  "/logout",
		HomeURL:    "/ui/report",
	})
}

func (h *handler) handleAPILogout(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}

	h.sessions.Clear(w, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "已退出登录",
	})
}

func applyAPISettingsUpdate(current runtimecfg.RuntimeSettings, req apiSettingsUpdateRequest) (runtimecfg.RuntimeSettings, error) {
	settings := current
	settings.Inspect.ClusterName = strings.TrimSpace(req.ClusterName)
	settings.Inspect.DefaultNamespace = strings.TrimSpace(req.DefaultNamespace)
	settings.Inspect.MicroserviceJob = strings.TrimSpace(req.MicroserviceJob)
	settings.Inspect.MiddlewareApps = uniqueNormalizedStrings(req.MiddlewareApps)

	if req.DefaultWindowHours <= 0 {
		return runtimecfg.RuntimeSettings{}, fmt.Errorf("default_window_hours must be a positive integer")
	}
	settings.Inspect.DefaultWindowHours = req.DefaultWindowHours

	settings.Inspect.Prometheus = runtimecfg.InspectEndpointSettings{
		URL:                strings.TrimSpace(req.Prometheus.URL),
		Timeout:            strings.TrimSpace(req.Prometheus.Timeout),
		BearerToken:        strings.TrimSpace(req.Prometheus.BearerToken),
		InsecureSkipVerify: req.Prometheus.InsecureSkipVerify,
		CAFile:             strings.TrimSpace(req.Prometheus.CAFile),
	}
	settings.Inspect.Loki = runtimecfg.InspectEndpointSettings{
		URL:                strings.TrimSpace(req.Loki.URL),
		Timeout:            strings.TrimSpace(req.Loki.Timeout),
		BearerToken:        strings.TrimSpace(req.Loki.BearerToken),
		InsecureSkipVerify: req.Loki.InsecureSkipVerify,
		CAFile:             strings.TrimSpace(req.Loki.CAFile),
	}
	settings.Inspect.Kubernetes = runtimecfg.InspectEndpointSettings{
		ConnectionMode:     kubeaccess.NormalizeMode(req.Kubernetes.ConnectionMode, req.Kubernetes.URL),
		URL:                strings.TrimSpace(req.Kubernetes.URL),
		Timeout:            strings.TrimSpace(req.Kubernetes.Timeout),
		BearerToken:        strings.TrimSpace(req.Kubernetes.BearerToken),
		InsecureSkipVerify: req.Kubernetes.InsecureSkipVerify,
		CAFile:             strings.TrimSpace(req.Kubernetes.CAFile),
	}
	if err := kubeaccess.ValidateMode(settings.Inspect.Kubernetes.ConnectionMode); err != nil {
		return runtimecfg.RuntimeSettings{}, err
	}
	if settings.Inspect.Kubernetes.ConnectionMode == kubeaccess.ModeConfigured && settings.Inspect.Kubernetes.URL == "" {
		return runtimecfg.RuntimeSettings{}, fmt.Errorf("使用基础设置中的 Kubernetes 连接时，Kubernetes API 地址不能为空")
	}
	settings.AlertFilters = runtimecfg.AlertFilterSettings{
		Enabled:            req.AlertFilterEnabled,
		ExcludedNamespaces: uniqueNormalizedStrings(req.AlertFilterNamespaces),
	}
	return settings, nil
}

func applyAPIDefaultTemplateUpdate(current runtimecfg.RuntimeSettings, req apiDefaultTemplateRequest) (runtimecfg.RuntimeSettings, error) {
	settings := current
	settings.DefaultEnabled = req.DefaultEnabled
	settings.TemplateTitlePrefix = strings.TrimSpace(req.TemplateTitlePrefix)
	settings.MessageTitleTemplate = strings.TrimSpace(req.MessageTitleTemplate)
	settings.MessageBodyTemplate = strings.TrimSpace(req.MessageBodyTemplate)
	settings.ShowAlertButton = req.ShowAlertButton
	settings.AlertLink = runtimecfg.AlertLinkSettings{
		Enabled: req.AlertLinkEnabled,
		Label:   defaultAlertLinkLabel(req.AlertLinkLabel),
	}
	settings.ColorOverrides = sanitizeColorOverrides(req.ColorOverrides)
	settings.TestMessageDefaults = runtimecfg.TestMessageDefaults{
		Title:   strings.TrimSpace(req.TestMessageDefaults.Title),
		Content: strings.TrimSpace(req.TestMessageDefaults.Content),
		Level:   strings.TrimSpace(req.TestMessageDefaults.Level),
		Status:  strings.TrimSpace(req.TestMessageDefaults.Status),
	}

	if req.RetentionDays <= 0 {
		return runtimecfg.RuntimeSettings{}, fmt.Errorf("retention_days must be a positive integer")
	}
	settings.RetentionDays = req.RetentionDays

	return settings, nil
}

func buildRuntimeProfileFromAPIRequest(req apiRuntimeProfileRequest) (runtimecfg.RuntimeProfile, int, error) {
	namespace := strings.TrimSpace(req.Namespace)
	if namespace == "" {
		return runtimecfg.RuntimeProfile{}, 0, fmt.Errorf("namespace is required")
	}

	profile := runtimecfg.RuntimeProfile{
		ID:                   strings.TrimSpace(req.ID),
		Name:                 strings.TrimSpace(req.Name),
		Priority:             req.Priority,
		Enabled:              req.Enabled,
		Namespaces:           []string{namespace},
		TemplateTitlePrefix:  strings.TrimSpace(req.TemplateTitlePrefix),
		MessageTitleTemplate: strings.TrimSpace(req.MessageTitleTemplate),
		MessageBodyTemplate:  strings.TrimSpace(req.MessageBodyTemplate),
		ShowAlertButton:      req.ShowAlertButton,
		AlertLink: runtimecfg.AlertLinkSettings{
			Enabled: req.AlertLinkEnabled,
			Label:   defaultAlertLinkLabel(req.AlertLinkLabel),
		},
		ColorOverrides: sanitizeColorOverrides(req.ColorOverrides),
		ReceiverIDs:    normalizeAPIStringSlice(req.ReceiverIDs),
	}

	return profile, req.Index, nil
}

func cloneAPIStringMap(source map[string]string) map[string]string {
	cloned := make(map[string]string, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func normalizeAPIStringSlice(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

func defaultAlertLinkLabel(value string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return "定位链接"
}

func sanitizeColorOverrides(raw map[string]string) map[string]string {
	if len(raw) == 0 {
		return map[string]string{}
	}

	normalized := make(map[string]string, len(raw))
	for key, value := range raw {
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		normalized[key] = value
	}
	return normalized
}

func parseAPIHistoryID(path string) (int64, bool) {
	rawID := strings.TrimSpace(strings.TrimPrefix(path, "/api/web/history/"))
	if rawID == "" || strings.Contains(rawID, "/") {
		return 0, false
	}

	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}

	return id, true
}

func parseAPITemplateProfileIndex(path string) (int, bool) {
	raw := strings.TrimSpace(strings.TrimPrefix(path, "/api/web/template/profile/"))
	if raw == "" || strings.Contains(raw, "/") {
		return 0, false
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, false
	}

	return value, true
}
