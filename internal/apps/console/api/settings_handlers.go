package api

import (
	"net/http"
	"strings"
)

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
