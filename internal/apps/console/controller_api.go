package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/webauth"
)

const maxWebAPIRequestBodyBytes = 1 << 20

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
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleReportExport(w, r)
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
	case r.URL.Path == "/api/web/monitoring":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIMonitoringState(w, r)
	case r.URL.Path == "/api/web/monitoring/draft":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringDraft(w, r)
	case r.URL.Path == "/api/web/monitoring/apply":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringApply(w, r)
	case r.URL.Path == "/api/web/monitoring/preview":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringPreview(w, r)
	case r.URL.Path == "/api/web/monitoring/application-manifest":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringApplicationManifest(w, r)
	case r.URL.Path == "/api/web/monitoring/application/save":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringApplicationSave(w, r)
	case r.URL.Path == "/api/web/monitoring/application/delete":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringApplicationDelete(w, r)
	case r.URL.Path == "/api/web/monitoring/application/parameterize":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringApplicationParameterize(w, r)
	case r.URL.Path == "/api/web/monitoring/import-rules":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringImportRules(w, r)
	case r.URL.Path == "/api/web/monitoring/test-promql":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringTestPromQL(w, r)
	case r.URL.Path == "/api/web/monitoring/metricsql-suggestions":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIMonitoringMetricsQLSuggestions(w, r)
	case r.URL.Path == "/api/web/monitoring/preflight":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringPreflight(w, r)
	case r.URL.Path == "/api/web/monitoring/publish":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringPublish(w, r)
	case r.URL.Path == "/api/web/monitoring/deploy":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringDeploy(w, r)
	case r.URL.Path == "/api/web/monitoring/install":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringInstall(w, r)
	case r.URL.Path == "/api/web/monitoring/rollback":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringRollback(w, r)
	case r.URL.Path == "/api/web/monitoring/uninstall":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleAPIMonitoringUninstall(w, r)
	case r.URL.Path == "/api/web/monitoring/status":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIMonitoringStatus(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/web/monitoring/revisions/"):
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleAPIMonitoringRevision(w, r)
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

func (h *handler) handleAPIReport(w http.ResponseWriter, r *http.Request) {
	filters := parseReportFilterInput(r.URL.Query(), h.cfg)
	reportData, err := h.service.GenerateInspectionReport(r.Context(), buildReportRequest(filters))
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to generate inspection report")
		return
	}

	namespaceOptions := h.resolveNamespaceOptions(r.Context(), h.service.CurrentRuntimeSettings())
	vm := buildReportPageViewModel(
		h.cfg,
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		filters,
		namespaceOptions,
		r.URL.Query(),
		reportData,
	)

	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPIHistory(w http.ResponseWriter, r *http.Request) {
	filters := parseHistoryFilterInput(r.URL.Query())
	alertPage := parsePositivePage(r.URL.Query(), "alert_page")
	pageData, err := h.history.listPageData(
		r.Context(),
		filters,
		defaultAlertHistoryPageSize,
		(alertPage-1)*defaultAlertHistoryPageSize,
		defaultTestHistoryPageSize,
		0,
	)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to load history")
		return
	}

	records := make([]historyRecordViewModel, 0, len(pageData.Alerts))
	for _, record := range pageData.Alerts {
		records = append(records, historyRecordViewModel{
			ID:         record.ID,
			Time:       formatDisplayTime(record.CreatedAt),
			ConfigName: firstNonEmpty(record.ConfigName, "-"),
			AlertName:  firstNonEmpty(record.AlertName, "-"),
			Level:      displayLevelText(record.Level),
			Status:     displayStatusText(record.Status),
			App:        firstNonEmpty(record.App, "-"),
			Instance:   firstNonEmpty(record.Instance, "-"),
			Summary:    firstNonEmpty(record.Summary, "-"),
			Channels:   firstNonEmpty(strings.Join(displayChannelLines(record.Channels), "\n"), "-"),
			Result:     firstNonEmpty(strings.Join(displayResultLines(record.Results), "\n"), "-"),
			DetailHref: fmt.Sprintf("/ui/history/%d", record.ID),
		})
	}

	vm := historyPageViewModel{
		pageShellViewModel: h.newShellViewModel(
			"告警历史 - Alert Forwarder",
			"告警历史",
			"查看真实告警转发记录，以及各渠道的处理结果。",
			"/ui/history",
			h.csrf.ensureToken(w, r),
			r,
		),
		Filters:         buildHistoryFilterViewModel(h.cfg, filters),
		Records:         records,
		EmptyState:      "当前还没有真实告警记录。",
		AlertPagination: buildPaginationViewModel(r.URL.Query(), "alert_page", alertPage, defaultAlertHistoryPageSize, pageData.AlertTotal),
	}

	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPIHistoryDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAPIHistoryID(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}

	detail, err := h.history.get(r.Context(), id)
	if errors.Is(err, errHistoryNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to load history detail")
		return
	}

	rawLabelsJSON, rawAnnotationsJSON, rawPayloadJSON := extractRawPayloadViews(detail.RawPayloadJSON)
	attempts := make([]deliveryAttemptViewModel, 0, len(detail.Attempts))
	errorMessages := make([]string, 0)
	seenErrors := make(map[string]struct{})

	for _, attempt := range detail.Attempts {
		if !attempt.Success {
			if message := strings.TrimSpace(attempt.ErrorMessage); message != "" {
				if _, exists := seenErrors[message]; !exists {
					seenErrors[message] = struct{}{}
					errorMessages = append(errorMessages, message)
				}
			}
		}

		attempts = append(attempts, deliveryAttemptViewModel{
			DeliveredAt: formatDisplayTime(attempt.DeliveredAt),
			Provider:    displayProviderText(attempt.Provider),
			Receiver:    attempt.ReceiverName,
			Status:      displayResultText(attempt.Success),
			Error:       firstNonEmpty(attempt.ErrorMessage, "-"),
			PayloadJSON: firstNonEmpty(prettyJSONText(attempt.ProviderPayloadJSON), "-"),
		})
	}

	vm := historyDetailPageViewModel{
		pageShellViewModel: h.newShellViewModel(
			"历史详情 - Alert Forwarder",
			"历史详情",
			"查看原始 webhook 内容、发送结果和历史明细。",
			"/ui/history",
			h.csrf.ensureToken(w, r),
			r,
		),
		EventID:            detail.ID,
		RequestID:          detail.RequestID,
		CreatedAt:          formatDisplayTime(detail.CreatedAt),
		Source:             displaySourceText(detail.Source),
		ConfigName:         firstNonEmpty(detail.ConfigName, "-"),
		AlertName:          firstNonEmpty(detail.AlertName, "-"),
		Level:              displayLevelText(detail.Level),
		Status:             displayStatusText(detail.Status),
		Cluster:            firstNonEmpty(detail.Cluster, "-"),
		Namespace:          firstNonEmpty(detail.Namespace, "-"),
		App:                firstNonEmpty(detail.App, "-"),
		Instance:           firstNonEmpty(detail.Instance, "-"),
		Summary:            firstNonEmpty(detail.Summary, "-"),
		Description:        firstNonEmpty(detail.Description, "-"),
		StartsAt:           formatOptionalTime(detail.StartsAt),
		EndsAt:             formatOptionalTime(detail.EndsAt),
		GeneratorURL:       firstNonEmpty(detail.GeneratorURL, "-"),
		RawLabelsJSON:      rawLabelsJSON,
		RawAnnotationsJSON: rawAnnotationsJSON,
		RawPayloadJSON:     rawPayloadJSON,
		Attempts:           attempts,
		ErrorMessages:      errorMessages,
	}

	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPISettingsGet(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	namespaceOptions := h.resolveNamespaceOptions(r.Context(), settings)
	vm := buildSettingsPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		namespaceOptions,
		nil,
	)
	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPISettingsPost(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}

	var req apiSettingsUpdateRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	settings, err := applyAPISettingsUpdate(h.service.CurrentRuntimeSettings(), req)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "基础设置已保存，并已立即生效。",
	})
}

func (h *handler) handleAPISettingsConnectionTest(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}

	var req apiConnectionTestRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	settings, err := applyAPISettingsUpdate(h.service.CurrentRuntimeSettings(), req.Settings)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	target := strings.ToLower(strings.TrimSpace(req.Target))
	if target == "" {
		writeAPIError(w, http.StatusBadRequest, "target is required")
		return
	}

	message, err := h.service.TestInspectionConnection(r.Context(), settings, target)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": message,
	})
}

func (h *handler) handleAPITemplateList(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	hitCounts, _ := h.history.hitCountsByConfig(r.Context())
	vm := buildTemplateListPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		hitCounts,
		nil,
	)
	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPITemplateDefaultGet(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	hitCounts, _ := h.history.hitCountsByConfig(r.Context())
	vm := buildTemplatePageViewModel(
		h.cfg,
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		hitCounts[runtimecfg.DefaultAlertConfigID],
		nil,
	)
	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPITemplateDefaultPost(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}

	var req apiDefaultTemplateRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	settings, err := applyAPIDefaultTemplateUpdate(h.service.CurrentRuntimeSettings(), req)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "默认告警配置已保存，并已立即生效。",
	})
}

func (h *handler) handleAPITemplateProfileNew(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	namespaceOptions := h.resolveNamespaceOptions(r.Context(), settings)
	vm := buildRuntimeProfileDetailPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		newRuntimeProfile(settings),
		settings,
		namespaceOptions,
		0,
		true,
		nil,
	)
	vm.Index = -1
	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPITemplateProfileGet(w http.ResponseWriter, r *http.Request) {
	index, ok := parseAPITemplateProfileIndex(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}

	settings := h.service.CurrentRuntimeSettings()
	if index < 0 || index >= len(settings.RuntimeProfiles) {
		http.NotFound(w, r)
		return
	}

	namespaceOptions := h.resolveNamespaceOptions(r.Context(), settings)
	hitCounts, _ := h.history.hitCountsByConfig(r.Context())
	vm := buildRuntimeProfileDetailPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings.RuntimeProfiles[index],
		settings,
		namespaceOptions,
		hitCounts[settings.RuntimeProfiles[index].ID],
		false,
		nil,
	)
	vm.Index = index
	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPITemplateProfileSave(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}

	var req apiRuntimeProfileRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	profile, index, err := buildRuntimeProfileFromAPIRequest(req)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	current := h.service.CurrentRuntimeSettings()
	if index < 0 {
		current.RuntimeProfiles = append(current.RuntimeProfiles, profile)
	} else if index < len(current.RuntimeProfiles) {
		current.RuntimeProfiles[index] = profile
	} else {
		current.RuntimeProfiles = append(current.RuntimeProfiles, profile)
	}

	if err := h.service.UpdateRuntimeSettings(r.Context(), current); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "告警配置已保存，并已立即生效。",
	})
}

func (h *handler) handleAPITemplateProfileDelete(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}

	var req apiRuntimeProfileDeleteRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	if req.Index < 0 {
		writeAPIError(w, http.StatusBadRequest, "invalid profile index")
		return
	}

	settings := h.service.CurrentRuntimeSettings()
	if req.Index >= len(settings.RuntimeProfiles) {
		http.NotFound(w, r)
		return
	}

	settings.RuntimeProfiles = append(settings.RuntimeProfiles[:req.Index], settings.RuntimeProfiles[req.Index+1:]...)
	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to delete runtime profile")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "告警配置已删除。",
	})
}

func (h *handler) handleAPITestSendGet(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	vm := buildTestSendPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		testSendFormInput{},
		nil,
	)

	writeJSON(w, http.StatusOK, vm)
}

func (h *handler) handleAPITestSendPost(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}

	var req apiTestSendRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	settings := h.service.CurrentRuntimeSettings()
	input := normalizeTestSendInput(testSendFormInput{
		ReceiverName: strings.TrimSpace(req.ReceiverName),
		Title:        strings.TrimSpace(req.Title),
		Content:      strings.TrimSpace(req.Content),
		Level:        strings.TrimSpace(req.Level),
		Status:       strings.TrimSpace(req.Status),
	}, settings)

	if err := validateReceiverSelection(settings, input.ReceiverName); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	configID := strings.TrimSpace(req.ConfigID)
	if configID == "" {
		configID = runtimecfg.DefaultAlertConfigID
	}

	if err := h.service.SendTestMessageWithConfig(r.Context(), input.ReceiverName, input.Title, input.Content, input.Level, input.Status, configID); err != nil {
		writeAPIError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "测试消息已发送。",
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
		URL:                strings.TrimSpace(req.Kubernetes.URL),
		Timeout:            strings.TrimSpace(req.Kubernetes.Timeout),
		BearerToken:        strings.TrimSpace(req.Kubernetes.BearerToken),
		InsecureSkipVerify: req.Kubernetes.InsecureSkipVerify,
		CAFile:             strings.TrimSpace(req.Kubernetes.CAFile),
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

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	limitedBody := http.MaxBytesReader(w, r.Body, maxWebAPIRequestBodyBytes)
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
