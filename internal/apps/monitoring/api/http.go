package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"alert-forwarder/internal/apps/monitoring"
)

type monitoringPublishRequest struct {
	Config        monitoring.Config           `json:"config"`
	ChangeSummary string                      `json:"change_summary"`
	Selection     monitoring.InstallSelection `json:"selection"`
}

type monitoringDeployRequest struct {
	RevisionID int64 `json:"revision_id"`
	DryRun     bool  `json:"dry_run"`
}

type monitoringRollbackRequest struct {
	RevisionID int64 `json:"revision_id"`
}

type monitoringUninstallRequest struct {
	Config    monitoring.Config           `json:"config"`
	Selection monitoring.InstallSelection `json:"selection"`
	PurgeData bool                        `json:"purge_data"`
}

type monitoringYAMLRequest struct {
	YAML string `json:"yaml"`
}

type monitoringApplicationManifestRequest struct {
	Config      monitoring.Config `json:"config"`
	Application string            `json:"application"`
	Generated   bool              `json:"generated"`
}

type monitoringApplicationSaveRequest struct {
	Config        monitoring.Config          `json:"config"`
	Application   monitoring.ApplicationSpec `json:"application"`
	ChangeSummary string                     `json:"change_summary"`
}

type monitoringApplicationDeleteRequest struct {
	Config        monitoring.Config `json:"config"`
	Application   string            `json:"application"`
	ChangeSummary string            `json:"change_summary"`
}

type monitoringParameterizeYAMLRequest struct {
	YAML string `json:"yaml"`
}

type monitoringPromQLRequest struct {
	Expression string `json:"expression"`
	Source     string `json:"source"`
}

func (h *Handler) handleAPIMonitoringState(w http.ResponseWriter, r *http.Request) {
	if !h.monitoringAvailable(w) {
		return
	}
	state, err := h.monitoring.State(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "加载监控系统配置失败: "+err.Error())
		return
	}
	state.Config = sanitizeMonitoringConfig(state.Config)
	writeJSON(w, http.StatusOK, state)
}

func (h *Handler) handleAPIMonitoringDraft(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var config monitoring.Config
	if err := decodeJSONBody(w, r, &config); err != nil {
		return
	}
	saved, err := h.monitoring.SaveDraft(r.Context(), config, h.username(r.Context()))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "监控配置草稿已保存", "config": sanitizeMonitoringConfig(saved)})
}

func (h *Handler) handleAPIMonitoringApply(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringPublishRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	revision, err := h.monitoring.Activate(r.Context(), req.Config, h.username(r.Context()), req.ChangeSummary)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	state, err := h.monitoring.State(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "读取生效配置失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "配置已保存并立即生效", "config": sanitizeMonitoringConfig(state.Config), "revision": revision,
	})
}

func (h *Handler) handleAPIMonitoringPreview(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var config monitoring.Config
	if err := decodeJSONBody(w, r, &config); err != nil {
		return
	}
	preview, err := h.monitoring.Preview(r.Context(), config)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	preview.Config = sanitizeMonitoringConfig(preview.Config)
	preview.Bundle.StackYAML = redactMonitoringSecret(preview.Bundle.StackYAML)
	writeJSON(w, http.StatusOK, preview)
}

func (h *Handler) handleAPIMonitoringApplicationManifest(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringApplicationManifestRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	application := strings.TrimSpace(req.Application)
	manifest, err := h.monitoring.ApplicationManifest(r.Context(), req.Config, application, req.Generated)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	source := monitoringApplicationManifestSource(monitoring.NormalizeConfig(req.Config), application, req.Generated)
	writeJSON(w, http.StatusOK, map[string]any{"yaml": manifest, "source": source})
}

func monitoringApplicationManifestSource(config monitoring.Config, application string, generated bool) string {
	if generated {
		return "generated"
	}
	if monitoring.IsApplicationManifestKey(application) {
		if component, ok := config.Stack.MonitoringComponents[application]; ok && strings.TrimSpace(component.Manifest) != "" {
			return "custom"
		}
		if strings.TrimSpace(config.Stack.Manifests[application]) != "" {
			return "custom"
		}
		return "generated"
	}
	if application == "" {
		return "custom"
	}
	app, ok := config.Stack.Applications[application]
	if !ok {
		return "custom"
	}
	if strings.TrimSpace(app.Manifest) == "" {
		return "generated"
	}
	return "custom"
}

func (h *Handler) handleAPIMonitoringApplicationSave(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringApplicationSaveRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	key := strings.TrimSpace(req.Application.Key)
	if key == "" {
		writeAPIError(w, http.StatusBadRequest, "application.key 不能为空")
		return
	}
	next := req.Config
	next.Stack.Applications[key] = req.Application
	summary := strings.TrimSpace(req.ChangeSummary)
	if summary == "" {
		summary = "更新应用目录项 " + firstNonEmpty(req.Application.Name, key)
	}
	revision, err := h.monitoring.Activate(r.Context(), next, h.username(r.Context()), summary)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	state, err := h.monitoring.State(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "读取生效配置失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":     "应用目录已保存",
		"config":      sanitizeMonitoringConfig(state.Config),
		"catalog":     state.Catalog,
		"revision":    revision,
		"application": state.Config.Stack.Applications[key],
	})
}

func (h *Handler) handleAPIMonitoringApplicationDelete(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringApplicationDeleteRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	key := strings.TrimSpace(req.Application)
	if key == "" {
		writeAPIError(w, http.StatusBadRequest, "application 不能为空")
		return
	}
	if _, ok := req.Config.Stack.Applications[key]; !ok {
		writeAPIError(w, http.StatusNotFound, "应用不存在")
		return
	}
	next := req.Config
	delete(next.Stack.Applications, key)
	summary := strings.TrimSpace(req.ChangeSummary)
	if summary == "" {
		summary = "删除应用目录项 " + key
	}
	revision, err := h.monitoring.Activate(r.Context(), next, h.username(r.Context()), summary)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	state, err := h.monitoring.State(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "读取生效配置失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":  "应用目录已删除",
		"config":   sanitizeMonitoringConfig(state.Config),
		"catalog":  state.Catalog,
		"revision": revision,
	})
}

func (h *Handler) handleAPIMonitoringApplicationParameterize(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringParameterizeYAMLRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	result, err := monitoring.ParameterizeApplicationYAML(req.YAML)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleAPIMonitoringImportRules(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringYAMLRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	groups, err := monitoring.ImportRuleGroups(req.YAML)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "规则 YAML 已解析为表单", "rule_groups": groups})
}

func (h *Handler) handleAPIMonitoringTestPromQL(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringPromQLRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	source, apiName, access, err := h.monitoringRuleQueryAccess(r.Context(), req.Source)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	var result monitoring.PromQLCheck
	if source == "loki" {
		result, err = h.monitoring.TestLogQL(r.Context(), access, req.Expression)
	} else {
		result, err = h.monitoring.TestPromQL(r.Context(), access, req.Expression)
	}
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, apiName+" 规则测试失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleAPIMonitoringMetricsQLSuggestions(w http.ResponseWriter, r *http.Request) {
	if !h.monitoringAvailable(w) {
		return
	}
	source, _, access, err := h.monitoringRuleQueryAccess(r.Context(), r.URL.Query().Get("source"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if source == "loki" {
		writeAPIError(w, http.StatusBadRequest, "MetricsQL 联想仅支持 VictoriaMetrics 数据源")
		return
	}
	suggestions, err := h.monitoring.LoadMetricsQLSuggestions(r.Context(), access)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "加载 MetricsQL 联想失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, suggestions)
}

func (h *Handler) monitoringRuleQueryAccess(ctx context.Context, rawSource string) (string, string, monitoring.PrometheusAccess, error) {
	source := normalizeMonitoringRuleSource(rawSource)
	if source == "" || source == "prometheus" {
		source = "victoria-metrics"
	}
	runtimeInspect := h.service.CurrentRuntimeSettings().Inspect
	settings := runtimeInspect.Prometheus
	queryURL := strings.TrimSpace(settings.URL)
	apiName := "VictoriaMetrics"
	if source == "loki" {
		settings = runtimeInspect.Loki
		queryURL = strings.TrimSpace(settings.URL)
		apiName = "Loki"
	} else if source != "victoria-metrics" {
		return "", "", monitoring.PrometheusAccess{}, fmt.Errorf("不支持的规则数据源")
	}
	if queryURL == "" {
		state, err := h.monitoring.State(ctx)
		if err != nil {
			return "", "", monitoring.PrometheusAccess{}, fmt.Errorf("读取监控系统配置失败: %w", err)
		}
		if source == "loki" {
			queryURL = "http://loki." + state.Config.Stack.Namespace + ".svc:3100"
		} else {
			queryURL = "http://victoria-metrics." + state.Config.Stack.Namespace + ".svc:8428"
		}
	}
	return source, apiName, monitoring.PrometheusAccess{
		URL: queryURL, BearerToken: settings.BearerToken, CAFile: settings.CAFile,
		InsecureSkipVerify: settings.InsecureSkipVerify, Timeout: settings.Timeout,
	}, nil
}

func normalizeMonitoringRuleSource(value string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "_", "-")
}

func (h *Handler) handleAPIMonitoringPreflight(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req struct {
		Namespace string             `json:"namespace"`
		Config    *monitoring.Config `json:"config"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	check, err := h.monitoring.Preflight(r.Context(), h.monitoringKubernetesAccess(), req.Namespace, req.Config)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "Kubernetes 集群预检失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, check)
}

func (h *Handler) handleAPIMonitoringPublish(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringPublishRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	revision, err := h.monitoring.Publish(r.Context(), req.Config, h.username(r.Context()), req.ChangeSummary)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	revision.StackYAML = redactMonitoringSecret(revision.StackYAML)
	writeJSON(w, http.StatusOK, map[string]any{"message": "监控配置版本已发布", "revision": revision})
}

func (h *Handler) handleAPIMonitoringDeploy(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringDeployRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	if req.RevisionID <= 0 {
		writeAPIError(w, http.StatusBadRequest, "revision_id 必须大于 0")
		return
	}
	deployment, resources, err := h.monitoring.Deploy(r.Context(), req.RevisionID, h.monitoringKubernetesAccess(), h.username(r.Context()), req.DryRun)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "deployment": deployment, "resources": resources})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": deployment.Summary, "deployment": deployment, "resources": resources})
}

func (h *Handler) handleAPIMonitoringInstall(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringPublishRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	revision, deployment, resources, err := h.monitoring.Install(
		r.Context(), req.Config, h.monitoringKubernetesAccess(), h.username(r.Context()), req.Selection,
	)
	if err != nil {
		if errors.Is(err, monitoring.ErrInstallSelectionRequired) {
			writeAPIError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": err.Error(), "revision": revision, "deployment": deployment, "resources": resources,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": deployment.Summary, "revision": revision, "deployment": deployment, "resources": resources,
	})
}

func (h *Handler) handleAPIMonitoringRollback(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringRollbackRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	if req.RevisionID <= 0 {
		writeAPIError(w, http.StatusBadRequest, "revision_id 必须大于 0")
		return
	}
	revision, deployment, resources, err := h.monitoring.Rollback(r.Context(), req.RevisionID, h.monitoringKubernetesAccess(), h.username(r.Context()))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "revision": revision, "deployment": deployment, "resources": resources})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": deployment.Summary, "revision": revision, "deployment": deployment, "resources": resources})
}

func (h *Handler) handleAPIMonitoringUninstall(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMonitoringWrite(w, r) {
		return
	}
	var req monitoringUninstallRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		return
	}
	if len(req.Selection.Modules) > 0 || len(req.Selection.Applications) > 0 {
		deployment, resources, err := h.monitoring.UninstallSelection(
			r.Context(), req.Config, h.monitoringKubernetesAccess(), h.username(r.Context()), req.Selection, req.PurgeData,
		)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "deployment": deployment, "resources": resources})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"message": deployment.Summary, "deployment": deployment, "resources": resources})
		return
	}
	deployment, resources, err := h.monitoring.Uninstall(r.Context(), h.monitoringKubernetesAccess(), h.username(r.Context()), req.PurgeData)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "deployment": deployment, "resources": resources})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": deployment.Summary, "deployment": deployment, "resources": resources})
}

func (h *Handler) handleAPIMonitoringStatus(w http.ResponseWriter, r *http.Request) {
	if !h.monitoringAvailable(w) {
		return
	}
	status, err := h.monitoring.StackStatus(r.Context(), h.monitoringKubernetesAccess())
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "读取监控系统状态失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) handleAPIMonitoringRevision(w http.ResponseWriter, r *http.Request) {
	if !h.monitoringAvailable(w) {
		return
	}
	rawID := strings.TrimPrefix(r.URL.Path, "/api/web/monitoring/revisions/")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	full, err := h.monitoringRevision(r, id)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "发布版本不存在")
		return
	}
	full.StackYAML = redactMonitoringSecret(full.StackYAML)
	writeJSON(w, http.StatusOK, full)
}

func (h *Handler) monitoringRevision(r *http.Request, id int64) (monitoring.Revision, error) {
	return h.monitoring.GetRevision(r.Context(), id)
}

func (h *Handler) monitoringAvailable(w http.ResponseWriter) bool {
	if h.monitoring != nil {
		return true
	}
	writeAPIError(w, http.StatusServiceUnavailable, "未配置 SQLite，监控系统管理功能不可用")
	return false
}

func (h *Handler) verifyMonitoringWrite(w http.ResponseWriter, r *http.Request) bool {
	if !h.monitoringAvailable(w) {
		return false
	}
	if !h.verifyWrite(r) {
		writeAPIError(w, http.StatusForbidden, "csrf validation failed")
		return false
	}
	return true
}

func (h *Handler) monitoringKubernetesAccess() monitoring.KubernetesAccess {
	settings := h.service.CurrentRuntimeSettings().Inspect.Kubernetes
	return monitoring.KubernetesAccess{
		ConnectionMode: settings.ConnectionMode,
		URL:            settings.URL, BearerToken: settings.BearerToken, CAFile: settings.CAFile,
		InsecureSkipVerify: settings.InsecureSkipVerify, Timeout: settings.Timeout,
	}
}

func sanitizeMonitoringConfig(config monitoring.Config) monitoring.Config {
	config.SyncToken = ""
	return config
}

func redactMonitoringSecret(value string) string {
	lines := strings.Split(value, "\n")
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "token:") || strings.HasPrefix(trimmed, "grafana-admin-password:") {
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			key := strings.SplitN(trimmed, ":", 2)[0]
			lines[index] = indent + key + ": \"******\""
		}
	}
	return strings.Join(lines, "\n")
}
