package api

import (
	"net/http"
	"strings"

	"alert-forwarder/internal/runtimecfg"
)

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
