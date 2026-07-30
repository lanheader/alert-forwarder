package console

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"alert-forwarder/internal/apps/forwarding/model"
	"alert-forwarder/internal/apps/inspection"
	"alert-forwarder/internal/apps/monitoring"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/runtimecfg"
	"alert-forwarder/internal/webauth"
)

type Service interface {
	CurrentRuntimeSettings() runtimecfg.RuntimeSettings
	UpdateRuntimeSettings(ctx context.Context, settings runtimecfg.RuntimeSettings) error
	SendTestMessage(ctx context.Context, receiverName, title, content, level, status string) error
	SendTestMessageWithConfig(ctx context.Context, receiverName, title, content, level, status, configID string) error
	GenerateInspectionReport(ctx context.Context, req inspection.GenerateRequest) (inspection.InspectionReport, error)
	TestInspectionConnection(ctx context.Context, settings runtimecfg.RuntimeSettings, target string) (string, error)
	ListNamespaces(ctx context.Context) ([]string, error)
}

type Deps struct {
	AdminUsername     string
	AdminPasswordHash string
	SessionManager    *webauth.SessionManager
	Config            *config.Config
	Service           Service
	Monitoring        *monitoring.Controller
}

type userContextKey struct{}

type handler struct {
	adminUsername     string
	adminPasswordHash string
	sessions          *webauth.SessionManager
	templates         *templateRenderer
	csrf              *csrfProtector
	cfg               *config.Config
	service           Service
	history           *historyRepository
	monitoring        *monitoring.Controller
}

func RegisterWebUI(mux *http.ServeMux, deps Deps) {
	if mux == nil {
		panic("webui: mux is nil")
	}
	if strings.TrimSpace(deps.AdminUsername) == "" {
		panic("webui: admin username is required")
	}
	if strings.TrimSpace(deps.AdminPasswordHash) == "" {
		panic("webui: admin password hash is required")
	}
	if deps.SessionManager == nil {
		panic("webui: session manager is required")
	}
	if deps.Config == nil {
		panic("webui: config is required")
	}
	if deps.Service == nil {
		panic("webui: service is required")
	}

	h := &handler{
		adminUsername:     deps.AdminUsername,
		adminPasswordHash: deps.AdminPasswordHash,
		sessions:          deps.SessionManager,
		templates:         newTemplateRenderer(),
		csrf:              newCSRFProtector(),
		cfg:               deps.Config,
		service:           deps.Service,
		history:           newHistoryRepository(deps.Config.Storage.SQLitePath),
		monitoring:        deps.Monitoring,
	}

	mux.Handle("/ui/assets/", http.StripPrefix("/ui/assets/", assetHandler()))
	mux.Handle("/web-assets/", http.StripPrefix("/web-assets/", assetHandler()))
	mux.HandleFunc("/api/web/login", h.handleAPILogin)
	mux.HandleFunc("/login", h.handleLogin)
	mux.HandleFunc("/logout", h.handleLogout)
	mux.Handle("/api/web/", h.requireAPILogin(http.HandlerFunc(h.routeAPI)))

	protected := h.requireLogin(http.HandlerFunc(h.routeProtected))
	mux.Handle("/ui", protected)
	mux.Handle("/ui/", protected)
}

func (h *handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := h.sessions.Username(r); ok {
			http.Redirect(w, r, "/ui/report", http.StatusSeeOther)
			return
		}

		h.renderLogin(w, http.StatusOK, loginPageViewModel{
			Title: "Alert Forwarder 登录",
		})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}

		username := strings.TrimSpace(r.FormValue("username"))
		password := r.FormValue("password")

		if username != h.adminUsername || webauth.ComparePasswordHash(h.adminPasswordHash, password) != nil {
			h.renderLogin(w, http.StatusUnauthorized, loginPageViewModel{
				Title:        "Alert Forwarder 登录",
				Username:     username,
				ErrorMessage: "用户名或密码错误",
			})
			return
		}

		if err := h.sessions.CreateForRequest(w, r, username); err != nil {
			http.Error(w, "failed to create session", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/ui/report", http.StatusSeeOther)
	default:
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if !h.csrf.verify(r) {
		http.Error(w, "csrf validation failed", http.StatusForbidden)
		return
	}

	h.sessions.Clear(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *handler) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, ok := h.sessions.Username(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, username)))
	})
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

func (h *handler) routeProtected(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/ui" || r.URL.Path == "/ui/":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		http.Redirect(w, r, "/ui/report", http.StatusSeeOther)
	case r.URL.Path == "/ui/report":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleReport(w, r)
	case r.URL.Path == "/ui/report/export":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleReportExport(w, r)
	case r.URL.Path == "/ui/history":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleHistory(w, r)
	case strings.HasPrefix(r.URL.Path, "/ui/history/"):
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleHistoryDetail(w, r)
	case r.URL.Path == "/ui/settings":
		switch r.Method {
		case http.MethodGet:
			h.handleSettingsGet(w, r)
		case http.MethodPost:
			h.handleSettingsPost(w, r)
		default:
			h.methodNotAllowed(w, http.MethodGet, http.MethodPost)
		}
	case r.URL.Path == "/ui/template":
		switch r.Method {
		case http.MethodGet:
			h.handleTemplateList(w, r)
		case http.MethodPost:
			h.handleTemplatePost(w, r)
		default:
			h.methodNotAllowed(w, http.MethodGet, http.MethodPost)
		}
	case r.URL.Path == "/ui/template/default":
		switch r.Method {
		case http.MethodGet:
			h.handleTemplateGet(w, r)
		case http.MethodPost:
			h.handleTemplatePost(w, r)
		default:
			h.methodNotAllowed(w, http.MethodGet, http.MethodPost)
		}
	case r.URL.Path == "/ui/template/new":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleTemplateProfileNew(w, r)
	case r.URL.Path == "/ui/template/profile/save":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleTemplateProfileSave(w, r)
	case r.URL.Path == "/ui/template/profile/delete":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleTemplateProfileDelete(w, r)
	case strings.HasPrefix(r.URL.Path, "/ui/template/profile/"):
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleTemplateProfileGet(w, r)
	case r.URL.Path == "/ui/test":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		h.handleTestSendGet(w, r)
	case r.URL.Path == "/ui/test/send":
		if r.Method != http.MethodPost {
			h.methodNotAllowed(w, http.MethodPost)
			return
		}
		h.handleTestSendPost(w, r)
	case r.URL.Path == "/ui/test-send":
		if r.Method != http.MethodGet {
			h.methodNotAllowed(w, http.MethodGet)
			return
		}
		http.Redirect(w, r, "/ui/test", http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

func (h *handler) handleHistory(w http.ResponseWriter, r *http.Request) {
	filters := parseHistoryFilterInput(r.URL.Query())
	alertPage := parsePositivePage(r.URL.Query(), "alert_page")
	testPage := parsePositivePage(r.URL.Query(), "test_page")
	pageData, err := h.history.listPageData(
		r.Context(),
		filters,
		defaultAlertHistoryPageSize,
		(alertPage-1)*defaultAlertHistoryPageSize,
		defaultTestHistoryPageSize,
		(testPage-1)*defaultTestHistoryPageSize,
	)
	if err != nil {
		http.Error(w, "failed to load history", http.StatusInternalServerError)
		return
	}

	vmRecords := make([]historyRecordViewModel, 0, len(pageData.Alerts))
	for _, record := range pageData.Alerts {
		vmRecords = append(vmRecords, historyRecordViewModel{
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

	vmTestRecords := make([]testHistoryRecordViewModel, 0, len(pageData.Tests))
	for _, record := range pageData.Tests {
		vmTestRecords = append(vmTestRecords, testHistoryRecordViewModel{
			Time:     formatDisplayTime(record.CreatedAt),
			Title:    firstNonEmpty(record.TestTitle, "测试消息"),
			Level:    displayLevelText(record.MockLevel),
			Status:   displayStatusText(record.MockStatus),
			Receiver: firstNonEmpty(record.ReceiverName, "-"),
			Provider: displayProviderText(record.Provider),
			Result:   displayResultText(record.Success),
			Error:    firstNonEmpty(record.ErrorMessage, "-"),
			Content:  firstNonEmpty(record.TestContent, "-"),
		})
	}

	vm := historyPageViewModel{
		pageShellViewModel: h.newShellViewModel(
			"告警历史 - Alert Forwarder",
			"告警历史",
			"查看真实告警、测试发送记录，以及各渠道的处理结果。",
			"/ui/history",
			h.csrf.ensureToken(w, r),
			r,
		),
		Filters:         buildHistoryFilterViewModel(h.cfg, filters),
		Records:         vmRecords,
		EmptyState:      "当前还没有真实告警记录。",
		AlertPagination: buildPaginationViewModel(r.URL.Query(), "alert_page", alertPage, defaultAlertHistoryPageSize, pageData.AlertTotal),
		TestRecords:     vmTestRecords,
		TestEmptyState:  "当前还没有测试发送记录。",
		TestPagination:  buildPaginationViewModel(r.URL.Query(), "test_page", testPage, defaultTestHistoryPageSize, pageData.TestTotal),
	}

	h.renderPage(w, historyTemplateName, vm)
}

func (h *handler) handleHistoryDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := parseHistoryID(r.URL.Path)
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
		http.Error(w, "failed to load history detail", http.StatusInternalServerError)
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

	h.renderPage(w, historyDetailTemplateName, vm)
}

func (h *handler) handleReport(w http.ResponseWriter, r *http.Request) {
	filters := parseReportFilterInput(r.URL.Query(), h.cfg)
	reportData, err := h.service.GenerateInspectionReport(r.Context(), buildReportRequest(filters))
	if err != nil {
		http.Error(w, "failed to generate inspection report", http.StatusInternalServerError)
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

	h.renderPage(w, reportTemplateName, vm)
}

func (h *handler) handleReportExport(w http.ResponseWriter, r *http.Request) {
	filters := parseReportFilterInput(r.URL.Query(), h.cfg)
	reportData, err := h.service.GenerateInspectionReport(r.Context(), buildReportRequest(filters))
	if err != nil {
		http.Error(w, "failed to export inspection report", http.StatusInternalServerError)
		return
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	switch format {
	case "", "markdown", "md":
		filename := fmt.Sprintf("inspection-report-%s-%s.md", filters.Namespace, time.Now().UTC().Format("20060102-150405"))
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		_, _ = w.Write([]byte(inspection.RenderMarkdown(reportData)))
	case "json":
		filename := fmt.Sprintf("inspection-report-%s-%s.json", filters.Namespace, time.Now().UTC().Format("20060102-150405"))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(reportData)
	default:
		http.Error(w, "unsupported export format", http.StatusBadRequest)
	}
}

func (h *handler) handleTemplateGet(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	hitCounts, _ := h.history.hitCountsByConfig(r.Context())
	var notice *noticeViewModel
	if r.URL.Query().Get("saved") == "1" {
		notice = &noticeViewModel{Message: "告警配置已保存，并已立即生效。"}
	}

	vm := buildTemplatePageViewModel(
		h.cfg,
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		hitCounts[runtimecfg.DefaultAlertConfigID],
		notice,
	)

	h.renderPage(w, templateDefaultTemplateName, vm)
}

func (h *handler) handleTemplateList(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	hitCounts, _ := h.history.hitCountsByConfig(r.Context())
	var notice *noticeViewModel
	if r.URL.Query().Get("saved") == "1" {
		notice = &noticeViewModel{Message: "告警配置已保存，并已立即生效。"}
	}

	vm := buildTemplateListPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		hitCounts,
		notice,
	)
	h.renderPage(w, templateListTemplateName, vm)
}

func (h *handler) handleTemplatePost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if !h.csrf.verify(r) {
		http.Error(w, "csrf validation failed", http.StatusForbidden)
		return
	}

	settings, err := parseTemplateSettings(r.Form, h.cfg, h.service.CurrentRuntimeSettings())
	if err != nil {
		current := h.service.CurrentRuntimeSettings()
		hitCounts, _ := h.history.hitCountsByConfig(r.Context())
		vm := buildTemplatePageViewModel(
			h.cfg,
			usernameFromContext(r.Context()),
			h.csrf.ensureToken(w, r),
			current,
			hitCounts[runtimecfg.DefaultAlertConfigID],
			&noticeViewModel{Message: err.Error(), IsError: true},
		)
		h.renderPageStatus(w, templateDefaultTemplateName, http.StatusBadRequest, vm)
		return
	}

	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		hitCounts, _ := h.history.hitCountsByConfig(r.Context())
		vm := buildTemplatePageViewModel(
			h.cfg,
			usernameFromContext(r.Context()),
			h.csrf.ensureToken(w, r),
			h.service.CurrentRuntimeSettings(),
			hitCounts[runtimecfg.DefaultAlertConfigID],
			&noticeViewModel{Message: err.Error(), IsError: true},
		)
		h.renderPageStatus(w, templateDefaultTemplateName, http.StatusInternalServerError, vm)
		return
	}

	http.Redirect(w, r, "/ui/template?saved=1", http.StatusSeeOther)
}

func (h *handler) handleTemplateProfileNew(w http.ResponseWriter, r *http.Request) {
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
	h.renderPage(w, templateProfileTemplateName, vm)
}

func (h *handler) handleTemplateProfileGet(w http.ResponseWriter, r *http.Request) {
	index, ok := parseTemplateProfileIndex(r.URL.Path)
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
	h.renderPage(w, templateProfileTemplateName, vm)
}

func (h *handler) handleTemplateProfileSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if !h.csrf.verify(r) {
		http.Error(w, "csrf validation failed", http.StatusForbidden)
		return
	}

	current := h.service.CurrentRuntimeSettings()
	profile, index, err := parseRuntimeProfileDetail(r.Form)
	if err != nil {
		hitCounts, _ := h.history.hitCountsByConfig(r.Context())
		vm := buildRuntimeProfileDetailPageViewModel(
			usernameFromContext(r.Context()),
			h.csrf.ensureToken(w, r),
			profile,
			current,
			h.resolveNamespaceOptions(r.Context(), current),
			hitCounts[profile.ID],
			index < 0,
			&noticeViewModel{Message: err.Error(), IsError: true},
		)
		vm.Index = index
		h.renderPageStatus(w, templateProfileTemplateName, http.StatusBadRequest, vm)
		return
	}

	if index < 0 {
		current.RuntimeProfiles = append(current.RuntimeProfiles, profile)
	} else if index < len(current.RuntimeProfiles) {
		current.RuntimeProfiles[index] = profile
	} else {
		current.RuntimeProfiles = append(current.RuntimeProfiles, profile)
	}

	if err := h.service.UpdateRuntimeSettings(r.Context(), current); err != nil {
		hitCounts, _ := h.history.hitCountsByConfig(r.Context())
		vm := buildRuntimeProfileDetailPageViewModel(
			usernameFromContext(r.Context()),
			h.csrf.ensureToken(w, r),
			profile,
			current,
			h.resolveNamespaceOptions(r.Context(), current),
			hitCounts[profile.ID],
			index < 0,
			&noticeViewModel{Message: err.Error(), IsError: true},
		)
		vm.Index = index
		h.renderPageStatus(w, templateProfileTemplateName, http.StatusInternalServerError, vm)
		return
	}

	http.Redirect(w, r, "/ui/template?saved=1", http.StatusSeeOther)
}

func (h *handler) handleTemplateProfileDelete(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if !h.csrf.verify(r) {
		http.Error(w, "csrf validation failed", http.StatusForbidden)
		return
	}

	index, err := strconv.Atoi(strings.TrimSpace(r.Form.Get("profile_index")))
	if err != nil || index < 0 {
		http.Error(w, "invalid profile index", http.StatusBadRequest)
		return
	}

	settings := h.service.CurrentRuntimeSettings()
	if index >= len(settings.RuntimeProfiles) {
		http.NotFound(w, r)
		return
	}
	settings.RuntimeProfiles = append(settings.RuntimeProfiles[:index], settings.RuntimeProfiles[index+1:]...)
	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		http.Error(w, "failed to delete runtime profile", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/ui/template?saved=1", http.StatusSeeOther)
}

func (h *handler) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	var notice *noticeViewModel
	if r.URL.Query().Get("saved") == "1" {
		notice = &noticeViewModel{Message: "基础设置已保存，并已立即生效。"}
	}
	namespaceOptions := h.resolveNamespaceOptions(r.Context(), settings)

	vm := buildSettingsPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		namespaceOptions,
		notice,
	)
	h.renderPage(w, settingsTemplateName, vm)
}

func (h *handler) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if !h.csrf.verify(r) {
		http.Error(w, "csrf validation failed", http.StatusForbidden)
		return
	}

	current := h.service.CurrentRuntimeSettings()
	settings, err := parseSettingsPage(r.Form, current)
	if err != nil {
		vm := buildSettingsPageViewModel(usernameFromContext(r.Context()), h.csrf.ensureToken(w, r), current, h.resolveNamespaceOptions(r.Context(), current), &noticeViewModel{Message: err.Error(), IsError: true})
		h.renderPageStatus(w, settingsTemplateName, http.StatusBadRequest, vm)
		return
	}

	action := strings.ToLower(strings.TrimSpace(r.Form.Get("action")))
	if strings.HasPrefix(action, "test_") {
		target := strings.TrimPrefix(action, "test_")
		message, err := h.service.TestInspectionConnection(r.Context(), settings, target)
		notice := &noticeViewModel{Message: message}
		if err != nil {
			notice = &noticeViewModel{Message: err.Error(), IsError: true}
		}
		vm := buildSettingsPageViewModel(usernameFromContext(r.Context()), h.csrf.ensureToken(w, r), settings, h.resolveNamespaceOptions(r.Context(), settings), notice)
		h.renderPageStatus(w, settingsTemplateName, http.StatusOK, vm)
		return
	}

	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		vm := buildSettingsPageViewModel(usernameFromContext(r.Context()), h.csrf.ensureToken(w, r), settings, h.resolveNamespaceOptions(r.Context(), settings), &noticeViewModel{Message: err.Error(), IsError: true})
		h.renderPageStatus(w, settingsTemplateName, http.StatusInternalServerError, vm)
		return
	}

	http.Redirect(w, r, "/ui/settings?saved=1", http.StatusSeeOther)
}

func (h *handler) handleTestSendGet(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	vm := buildTestSendPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		testSendFormInput{},
		nil,
	)

	h.renderPage(w, testSendTemplateName, vm)
}

func (h *handler) handleTestSendPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if !h.csrf.verify(r) {
		http.Error(w, "csrf validation failed", http.StatusForbidden)
		return
	}

	settings := h.service.CurrentRuntimeSettings()
	input := normalizeTestSendInput(parseTestSendInput(r.Form), settings)
	if err := validateReceiverSelection(settings, input.ReceiverName); err != nil {
		vm := buildTestSendPageViewModel(
			usernameFromContext(r.Context()),
			h.csrf.ensureToken(w, r),
			settings,
			input,
			&noticeViewModel{Message: err.Error(), IsError: true},
		)
		h.renderPageStatus(w, testSendTemplateName, http.StatusBadRequest, vm)
		return
	}

	if err := h.service.SendTestMessageWithConfig(r.Context(), input.ReceiverName, input.Title, input.Content, input.Level, input.Status, runtimecfg.DefaultAlertConfigID); err != nil {
		vm := buildTestSendPageViewModel(
			usernameFromContext(r.Context()),
			h.csrf.ensureToken(w, r),
			settings,
			input,
			&noticeViewModel{Message: err.Error(), IsError: true},
		)
		h.renderPageStatus(w, testSendTemplateName, http.StatusBadGateway, vm)
		return
	}

	vm := buildTestSendPageViewModel(
		usernameFromContext(r.Context()),
		h.csrf.ensureToken(w, r),
		settings,
		input,
		&noticeViewModel{Message: "测试消息已发送，结果已写入 test_messages。"},
	)
	h.renderPageStatus(w, testSendTemplateName, http.StatusOK, vm)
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

func (h *handler) renderLogin(w http.ResponseWriter, statusCode int, vm loginPageViewModel) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	if err := h.templates.renderStatus(w, loginTemplateName, statusCode, vm); err != nil {
		http.Error(w, "failed to render login page", http.StatusInternalServerError)
	}
}

func (h *handler) renderPage(w http.ResponseWriter, name string, vm any) {
	h.renderPageStatus(w, name, http.StatusOK, vm)
}

func (h *handler) renderPageStatus(w http.ResponseWriter, name string, statusCode int, vm any) {
	if err := h.templates.renderStatus(w, name, statusCode, vm); err != nil {
		http.Error(w, "failed to render page", http.StatusInternalServerError)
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

func parseHistoryID(path string) (int64, bool) {
	rawID := strings.TrimSpace(strings.TrimPrefix(path, "/ui/history/"))
	if rawID == "" || strings.Contains(rawID, "/") {
		return 0, false
	}

	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}

	return id, true
}

func parseTemplateProfileIndex(path string) (int, bool) {
	raw := strings.TrimSpace(strings.TrimPrefix(path, "/ui/template/profile/"))
	if raw == "" || strings.Contains(raw, "/") {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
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

		result = strings.TrimSpace(result)
		switch strings.ToLower(result) {
		case "success":
			displayed = append(displayed, fmt.Sprintf("%s：成功", receiver))
		case "failed":
			displayed = append(displayed, fmt.Sprintf("%s：失败", receiver))
		default:
			displayed = append(displayed, fmt.Sprintf("%s：失败（%s）", receiver, result))
		}
	}

	return displayed
}
