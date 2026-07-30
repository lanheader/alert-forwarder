package console

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"alert-forwarder/internal/runtimecfg"
)

type apiReceiverResponse struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Type               string   `json:"type"`
	Enabled            bool     `json:"enabled"`
	Default            bool     `json:"default"`
	Timeout            string   `json:"timeout"`
	Target             string   `json:"target,omitempty"`
	Webhook            string   `json:"webhook,omitempty"`
	Secret             string   `json:"secret,omitempty"`
	InsecureSkipVerify bool     `json:"insecure_skip_verify"`
	CAFile             string   `json:"ca_file,omitempty"`
	SMTPHost           string   `json:"smtp_host,omitempty"`
	SMTPPort           int      `json:"smtp_port,omitempty"`
	SMTPUsername       string   `json:"smtp_username,omitempty"`
	SMTPPassword       string   `json:"smtp_password,omitempty"`
	SMTPFrom           string   `json:"smtp_from,omitempty"`
	SMTPTo             []string `json:"smtp_to,omitempty"`
	SMTPUseTLS         bool     `json:"smtp_use_tls"`
}

type apiReceiverDeleteRequest struct {
	ID string `json:"id"`
}

func (h *handler) handleAPIReceiverList(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	items := make([]apiReceiverResponse, 0, len(settings.NotificationReceivers))
	for _, receiver := range settings.NotificationReceivers {
		items = append(items, receiverAPIResponse(receiver, false))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) handleAPIReceiverNew(w http.ResponseWriter, r *http.Request) {
	settings := h.service.CurrentRuntimeSettings()
	writeJSON(w, http.StatusOK, receiverAPIResponse(runtimecfg.NotificationReceiver{
		Type:    runtimecfg.ReceiverTypeFeishu,
		Enabled: true,
		Default: len(settings.NotificationReceivers) == 0,
		Timeout: "10s",
	}, true))
}

func (h *handler) handleAPIReceiverGet(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAPIReceiverID(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	receiver, found := h.service.CurrentRuntimeSettings().FindNotificationReceiver(id)
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, receiverAPIResponse(receiver, true))
}

func (h *handler) handleAPIReceiverSave(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}
	var req apiReceiverResponse
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}

	receiver := runtimecfg.NormalizeNotificationReceiver(runtimecfg.NotificationReceiver{
		ID:      req.ID,
		Name:    req.Name,
		Type:    req.Type,
		Enabled: req.Enabled,
		Default: req.Default,
		Timeout: req.Timeout,
		Feishu: runtimecfg.FeishuReceiverSettings{
			Webhook:            req.Webhook,
			Secret:             req.Secret,
			InsecureSkipVerify: req.InsecureSkipVerify,
			CAFile:             req.CAFile,
		},
		Email: runtimecfg.EmailReceiverSettings{
			Host:     req.SMTPHost,
			Port:     req.SMTPPort,
			Username: req.SMTPUsername,
			Password: req.SMTPPassword,
			From:     req.SMTPFrom,
			To:       req.SMTPTo,
			UseTLS:   req.SMTPUseTLS,
		},
	})

	settings := h.service.CurrentRuntimeSettings()
	updated := false
	for index := range settings.NotificationReceivers {
		if strings.EqualFold(settings.NotificationReceivers[index].ID, receiver.ID) {
			settings.NotificationReceivers[index] = receiver
			updated = true
			break
		}
	}
	if !updated {
		settings.NotificationReceivers = append(settings.NotificationReceivers, receiver)
	}
	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "接收器已保存，并已立即生效。",
		"id":      receiver.ID,
	})
}

func (h *handler) handleAPIReceiverDelete(w http.ResponseWriter, r *http.Request) {
	if !h.csrf.verify(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return
	}
	var req apiReceiverDeleteRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "接收器 ID 不能为空")
		return
	}

	settings := h.service.CurrentRuntimeSettings()
	for _, profile := range settings.RuntimeProfiles {
		for _, receiverID := range profile.ReceiverIDs {
			if strings.EqualFold(receiverID, id) {
				writeAPIError(w, http.StatusConflict, fmt.Sprintf("接收器正在被告警配置 %q 使用，请先调整告警配置", profile.Name))
				return
			}
		}
	}

	index := -1
	for currentIndex, receiver := range settings.NotificationReceivers {
		if strings.EqualFold(receiver.ID, id) {
			index = currentIndex
			break
		}
	}
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	settings.NotificationReceivers = append(settings.NotificationReceivers[:index], settings.NotificationReceivers[index+1:]...)
	if err := h.service.UpdateRuntimeSettings(r.Context(), settings); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "message": "接收器已删除。"})
}

func receiverAPIResponse(receiver runtimecfg.NotificationReceiver, includeSecrets bool) apiReceiverResponse {
	response := apiReceiverResponse{
		ID:                 receiver.ID,
		Name:               receiver.Name,
		Type:               receiver.Type,
		Enabled:            receiver.Enabled,
		Default:            receiver.Default,
		Timeout:            receiver.Timeout,
		Target:             runtimeReceiverTarget(receiver),
		InsecureSkipVerify: receiver.Feishu.InsecureSkipVerify,
		CAFile:             receiver.Feishu.CAFile,
		SMTPHost:           receiver.Email.Host,
		SMTPPort:           receiver.Email.Port,
		SMTPFrom:           receiver.Email.From,
		SMTPTo:             append([]string(nil), receiver.Email.To...),
		SMTPUseTLS:         receiver.Email.UseTLS,
	}
	if includeSecrets {
		response.Webhook = receiver.Feishu.Webhook
		response.Secret = receiver.Feishu.Secret
		response.SMTPUsername = receiver.Email.Username
		response.SMTPPassword = receiver.Email.Password
	}
	return response
}

func runtimeReceiverTarget(receiver runtimecfg.NotificationReceiver) string {
	switch receiver.Type {
	case runtimecfg.ReceiverTypeFeishu:
		if parsed, err := url.Parse(receiver.Feishu.Webhook); err == nil && parsed.Host != "" {
			return parsed.Host
		}
		return "飞书机器人"
	case runtimecfg.ReceiverTypeEmail:
		return strings.Join(receiver.Email.To, ", ")
	default:
		return receiver.Type
	}
}

func parseAPIReceiverID(path string) (string, bool) {
	raw := strings.TrimSpace(strings.TrimPrefix(path, "/api/web/receivers/"))
	if raw == "" || strings.Contains(raw, "/") {
		return "", false
	}
	id, err := url.PathUnescape(raw)
	return id, err == nil && strings.TrimSpace(id) != ""
}

func parseSMTPPort(value string) int {
	port, _ := strconv.Atoi(strings.TrimSpace(value))
	return port
}
