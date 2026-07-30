package api

import (
	"net/http"

	"alert-forwarder/internal/runtimecfg"
)

func (h *handler) handleAPITemplateList(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	hitCounts, _ := h.history.HitCountsByConfig(r.Context())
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
	hitCounts, _ := h.history.HitCountsByConfig(r.Context())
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
	hitCounts, _ := h.history.HitCountsByConfig(r.Context())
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
