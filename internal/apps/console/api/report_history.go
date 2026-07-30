package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"alert-forwarder/internal/apps/console"
)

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
	pageData, err := h.history.ListPageData(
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

	detail, err := h.history.Get(r.Context(), id)
	if errors.Is(err, console.ErrHistoryNotFound) {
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
