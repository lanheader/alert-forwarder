package impl

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

type Controller struct {
	store    *Store
	activeMu sync.RWMutex
	active   *activeBundleSnapshot
}

type activeBundleSnapshot struct {
	revision Revision
	config   Config
}

func NewController(sqlitePath string) *Controller {
	return &Controller{store: NewStore(sqlitePath)}
}

func (c *Controller) State(ctx context.Context) (State, error) {
	if c == nil || c.store == nil {
		return State{}, fmt.Errorf("监控配置控制器未初始化")
	}
	return c.store.Load(ctx)
}

func (c *Controller) GetRevision(ctx context.Context, id int64) (Revision, error) {
	if c == nil || c.store == nil {
		return Revision{}, fmt.Errorf("监控配置控制器未初始化")
	}
	return c.store.GetRevision(ctx, id)
}

func (c *Controller) SaveDraft(ctx context.Context, config Config, username string) (Config, error) {
	if c == nil || c.store == nil {
		return Config{}, fmt.Errorf("监控配置控制器未初始化")
	}
	return c.store.SaveDraft(ctx, config, username)
}

func (c *Controller) Preview(ctx context.Context, config Config) (Preview, error) {
	config = NormalizeConfig(config)
	if state, err := c.store.Load(ctx); err == nil && strings.TrimSpace(config.SyncToken) == "" {
		config.SyncToken = state.Config.SyncToken
	}
	bundle, err := Render(config)
	if err != nil {
		return Preview{}, err
	}
	return Preview{Config: config, Bundle: bundle}, nil
}

func (c *Controller) ApplicationManifest(ctx context.Context, config Config, application string, generated bool) (string, error) {
	config = NormalizeConfig(config)
	if state, err := c.store.Load(ctx); err == nil && strings.TrimSpace(config.SyncToken) == "" {
		config.SyncToken = state.Config.SyncToken
	}
	return RenderApplicationManifest(config, application, generated)
}

func (c *Controller) Publish(ctx context.Context, config Config, username, summary string) (Revision, error) {
	if c == nil || c.store == nil {
		return Revision{}, fmt.Errorf("监控配置控制器未初始化")
	}
	config = NormalizeConfig(config)
	state, err := c.store.Load(ctx)
	if err == nil && strings.TrimSpace(config.SyncToken) == "" {
		config.SyncToken = state.Config.SyncToken
	}
	bundle, err := Render(config)
	if err != nil {
		return Revision{}, err
	}
	revision, err := c.store.Publish(ctx, config, bundle, username, summary)
	if err != nil {
		return Revision{}, err
	}
	c.setActiveBundle(revision, config)
	return revision, nil
}

// Activate 校验完整配置并立即提供给动态配置客户端，版本记录仅用于内部审计。
func (c *Controller) Activate(ctx context.Context, config Config, username, summary string) (Revision, error) {
	if strings.TrimSpace(summary) == "" {
		summary = "页面配置自动生效"
	}
	return c.Publish(ctx, config, username, summary)
}

func (c *Controller) Install(ctx context.Context, config Config, access KubernetesAccess, username string, selection InstallSelection) (Revision, Deployment, []ResourceResult, error) {
	resolvedSelection, err := c.resolveInstallSelection(ctx, config, selection)
	if err != nil {
		return Revision{}, Deployment{}, nil, err
	}
	selection = resolvedSelection
	preview, err := c.Preview(ctx, config)
	if err != nil {
		return Revision{}, Deployment{}, nil, err
	}

	manifest := preview.Bundle.StackYAML
	if len(selection.Modules) > 0 || len(selection.Applications) > 0 {
		manifest, err = RenderSelectedManifest(preview.Config, selection)
		if err != nil {
			return Revision{}, Deployment{}, nil, err
		}
	}

	client, err := NewKubernetesClient(access)
	if err != nil {
		return Revision{}, Deployment{}, nil, err
	}
	if _, err := client.Apply(ctx, manifest, true); err != nil {
		return Revision{}, Deployment{}, nil, fmt.Errorf("安装预检失败: %w", err)
	}

	state, _ := c.store.Load(ctx)
	summary := "从应用商店安装监控套件"
	if state.ActiveRevisionID > 0 {
		summary = "从应用商店更新监控套件"
	}
	persistConfig := sanitizeConfigForInstallPersistence(preview.Config, selection)
	revision, err := c.Activate(ctx, persistConfig, username, summary)
	if err != nil {
		return Revision{}, Deployment{}, nil, err
	}
	if len(selection.Modules) > 0 || len(selection.Applications) > 0 {
		deployment, results, err := c.DeployManifest(ctx, revision.ID, manifest, access, username, false)
		return revision, deployment, results, err
	}
	deployment, results, err := c.Deploy(ctx, revision.ID, access, username, false)
	return revision, deployment, results, err
}

func (c *Controller) resolveInstallSelection(ctx context.Context, config Config, selection InstallSelection) (InstallSelection, error) {
	selection.Applications = cleanStrings(selection.Applications)
	selection.Modules = cleanStrings(selection.Modules)
	if !selection.Empty() {
		return selection, nil
	}
	if c == nil || c.store == nil {
		return InstallSelection{}, fmt.Errorf("%w: 监控配置控制器未初始化", ErrInstallSelectionRequired)
	}

	state, err := c.store.Load(ctx)
	if err != nil {
		return InstallSelection{}, fmt.Errorf("%w: 无法读取当前配置: %v", ErrInstallSelectionRequired, err)
	}
	incoming := NormalizeConfig(config)
	current := NormalizeConfig(state.Config)
	for key, application := range incoming.Stack.Applications {
		if !application.Enabled {
			continue
		}
		if existing, ok := current.Stack.Applications[key]; !ok || !existing.Enabled {
			selection.Applications = append(selection.Applications, key)
		}
	}
	for _, module := range changedModuleKeys(current.Stack.Modules, incoming.Stack.Modules) {
		selection.Modules = append(selection.Modules, module)
	}
	selection.Applications = cleanStrings(selection.Applications)
	selection.Modules = cleanStrings(selection.Modules)
	if selection.Empty() {
		return InstallSelection{}, fmt.Errorf("%w: 请选择要安装或更新的应用；当前请求没有明确选择，也没有可推断的新启用应用，请刷新页面后重试", ErrInstallSelectionRequired)
	}
	return selection, nil
}

func changedModuleKeys(current, incoming ModuleSpec) []string {
	modules := []struct {
		key      string
		current  bool
		incoming bool
	}{
		{key: "victoria_metrics", current: current.VictoriaMetrics, incoming: incoming.VictoriaMetrics},
		{key: "vmagent", current: current.VMAgent, incoming: incoming.VMAgent},
		{key: "vmalert", current: current.VMAlert, incoming: incoming.VMAlert},
		{key: "alertmanager", current: current.Alertmanager, incoming: incoming.Alertmanager},
		{key: "kube_state_metrics", current: current.KubeStateMetrics, incoming: incoming.KubeStateMetrics},
		{key: "node_exporter", current: current.NodeExporter, incoming: incoming.NodeExporter},
		{key: "redis_exporter", current: current.RedisExporter, incoming: incoming.RedisExporter},
		{key: "grafana", current: current.Grafana, incoming: incoming.Grafana},
		{key: "loki", current: current.Loki, incoming: incoming.Loki},
		{key: "alloy", current: current.Alloy, incoming: incoming.Alloy},
		{key: "metrics_server", current: current.MetricsServer, incoming: incoming.MetricsServer},
	}
	result := make([]string, 0, len(modules))
	for _, module := range modules {
		if module.incoming && !module.current {
			result = append(result, module.key)
		}
	}
	return result
}

func sanitizeConfigForInstallPersistence(config Config, selection InstallSelection) Config {
	if len(selection.Applications) == 0 && len(selection.Modules) == 0 {
		return config
	}
	for _, key := range cleanStrings(selection.Modules) {
		setApplicationEnabled(&config.Stack.Modules, key, false)
	}
	for _, key := range cleanStrings(selection.Applications) {
		application, ok := config.Stack.Applications[key]
		if !ok {
			continue
		}
		application.Enabled = false
		config.Stack.Applications[key] = application
	}
	return config
}

func (c *Controller) UninstallSelection(ctx context.Context, config Config, access KubernetesAccess, username string, selection InstallSelection, purgeData bool) (Deployment, []ResourceResult, error) {
	preview, err := c.Preview(ctx, config)
	if err != nil {
		return Deployment{}, nil, err
	}
	manifest, err := RenderSelectedManifest(preview.Config, selection)
	if err != nil {
		return Deployment{}, nil, err
	}
	return c.DeleteManifest(ctx, manifest, access, username, purgeData)
}

func (c *Controller) Deploy(ctx context.Context, revisionID int64, access KubernetesAccess, username string, dryRun bool) (Deployment, []ResourceResult, error) {
	if c == nil || c.store == nil {
		return Deployment{}, nil, fmt.Errorf("监控配置控制器未初始化")
	}
	revision, err := c.store.GetRevision(ctx, revisionID)
	if err != nil {
		return Deployment{}, nil, fmt.Errorf("读取发布版本失败: %w", err)
	}
	operation := "deploy"
	if dryRun {
		operation = "dry-run"
	}
	deployment, err := c.store.StartDeployment(ctx, revision.ID, operation, username)
	if err != nil {
		return Deployment{}, nil, err
	}

	client, err := NewKubernetesClient(access)
	if err != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", err.Error(), nil)
		return deployment, nil, err
	}
	var previous Revision
	if !dryRun {
		previous, err = c.store.LatestSuccessfulDeploymentRevision(ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", err.Error(), nil)
			return deployment, nil, fmt.Errorf("读取上次安装记录失败: %w", err)
		}
	}

	results, applyErr := client.Apply(ctx, revision.StackYAML, dryRun)
	details := map[string]any{"resources": results, "revision_version": revision.Version}
	if applyErr != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", applyErr.Error(), details)
		deployment.Status = "failed"
		deployment.Summary = applyErr.Error()
		deployment.Details = details
		return deployment, results, applyErr
	}
	if !dryRun && previous.ID > 0 && previous.ID != revision.ID {
		removedYAML, removedCount, diffErr := removedResourceYAML(previous.StackYAML, revision.StackYAML)
		if diffErr != nil {
			_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", diffErr.Error(), details)
			return deployment, results, diffErr
		}
		if removedCount > 0 {
			removedResults, deleteErr := client.Delete(ctx, removedYAML, false)
			results = append(results, removedResults...)
			details["resources"] = results
			details["removed_resources"] = removedCount
			if deleteErr != nil {
				message := fmt.Sprintf("新配置已应用，但清理已停用组件失败: %v", deleteErr)
				_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", message, details)
				deployment.Status = "failed"
				deployment.Summary = message
				deployment.Details = details
				return deployment, results, errors.New(message)
			}
		}
	}

	status := "success"
	summary := fmt.Sprintf("版本 v%d 已成功应用 %d 个资源", revision.Version, len(results))
	if dryRun {
		summary = fmt.Sprintf("版本 v%d 的 %d 个资源服务端预检通过", revision.Version, len(results))
	}
	_ = c.store.FinishDeployment(ctx, deployment.ID, status, summary, details)
	deployment.Status = status
	deployment.Summary = summary
	deployment.Details = details
	return deployment, results, nil
}

func (c *Controller) Rollback(ctx context.Context, sourceRevisionID int64, access KubernetesAccess, username string) (Revision, Deployment, []ResourceResult, error) {
	config, err := c.store.GetRevisionConfig(ctx, sourceRevisionID)
	if err != nil {
		return Revision{}, Deployment{}, nil, fmt.Errorf("读取回滚版本失败: %w", err)
	}
	revision, err := c.Publish(ctx, config, username, fmt.Sprintf("回滚到历史版本 ID %d", sourceRevisionID))
	if err != nil {
		return Revision{}, Deployment{}, nil, err
	}
	deployment, results, err := c.Deploy(ctx, revision.ID, access, username, false)
	return revision, deployment, results, err
}

func (c *Controller) Uninstall(ctx context.Context, access KubernetesAccess, username string, purgeData bool) (Deployment, []ResourceResult, error) {
	revision, err := c.store.LatestSuccessfulDeploymentRevision(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		revision, _, err = c.store.ActiveBundle(ctx)
	}
	if err != nil {
		return Deployment{}, nil, fmt.Errorf("当前没有可卸载的监控系统版本: %w", err)
	}
	deployment, err := c.store.StartDeployment(ctx, revision.ID, "uninstall", username)
	if err != nil {
		return Deployment{}, nil, err
	}
	client, err := NewKubernetesClient(access)
	if err != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", err.Error(), nil)
		return deployment, nil, err
	}
	results, deleteErr := client.Delete(ctx, revision.StackYAML, purgeData)
	details := map[string]any{"resources": results, "revision_version": revision.Version}
	if deleteErr != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", deleteErr.Error(), details)
		return deployment, results, deleteErr
	}
	summary := fmt.Sprintf("监控系统版本 v%d 的资源已卸载", revision.Version)
	_ = c.store.FinishDeployment(ctx, deployment.ID, "success", summary, details)
	deployment.Status = "success"
	deployment.Summary = summary
	deployment.Details = details
	return deployment, results, nil
}

func (c *Controller) DeployManifest(ctx context.Context, revisionID int64, manifest string, access KubernetesAccess, username string, dryRun bool) (Deployment, []ResourceResult, error) {
	if c == nil || c.store == nil {
		return Deployment{}, nil, fmt.Errorf("监控配置控制器未初始化")
	}
	revision, err := c.store.GetRevision(ctx, revisionID)
	if err != nil {
		return Deployment{}, nil, fmt.Errorf("读取发布版本失败: %w", err)
	}
	operation := "deploy"
	if dryRun {
		operation = "dry-run"
	}
	deployment, err := c.store.StartDeployment(ctx, revision.ID, operation, username)
	if err != nil {
		return Deployment{}, nil, err
	}

	client, err := NewKubernetesClient(access)
	if err != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", err.Error(), nil)
		return deployment, nil, err
	}
	results, applyErr := client.Apply(ctx, manifest, dryRun)
	details := map[string]any{"resources": results, "revision_version": revision.Version, "targeted": true}
	if applyErr != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", applyErr.Error(), details)
		deployment.Status = "failed"
		deployment.Summary = applyErr.Error()
		deployment.Details = details
		return deployment, results, applyErr
	}
	summary := fmt.Sprintf("版本 v%d 已成功应用 %d 个目标资源", revision.Version, len(results))
	if dryRun {
		summary = fmt.Sprintf("版本 v%d 的 %d 个目标资源服务端预检通过", revision.Version, len(results))
	}
	_ = c.store.FinishDeployment(ctx, deployment.ID, "success", summary, details)
	deployment.Status = "success"
	deployment.Summary = summary
	deployment.Details = details
	return deployment, results, nil
}

func (c *Controller) DeleteManifest(ctx context.Context, manifest string, access KubernetesAccess, username string, purgeData bool) (Deployment, []ResourceResult, error) {
	if c == nil || c.store == nil {
		return Deployment{}, nil, fmt.Errorf("监控配置控制器未初始化")
	}
	deployment, err := c.store.StartDeployment(ctx, 0, "uninstall", username)
	if err != nil {
		return Deployment{}, nil, err
	}
	client, err := NewKubernetesClient(access)
	if err != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", err.Error(), nil)
		return deployment, nil, err
	}
	results, deleteErr := client.Delete(ctx, manifest, purgeData)
	details := map[string]any{"resources": results, "targeted": true}
	if deleteErr != nil {
		_ = c.store.FinishDeployment(ctx, deployment.ID, "failed", deleteErr.Error(), details)
		deployment.Status = "failed"
		deployment.Summary = deleteErr.Error()
		deployment.Details = details
		return deployment, results, deleteErr
	}
	summary := fmt.Sprintf("已成功卸载 %d 个目标资源", len(results))
	_ = c.store.FinishDeployment(ctx, deployment.ID, "success", summary, details)
	deployment.Status = "success"
	deployment.Summary = summary
	deployment.Details = details
	return deployment, results, nil
}

func (c *Controller) Preflight(ctx context.Context, access KubernetesAccess, namespace string, requestedConfig *Config) (ClusterCheck, error) {
	state, err := c.store.Load(ctx)
	if err != nil {
		return ClusterCheck{}, err
	}
	config := state.Config
	if requestedConfig != nil {
		config = *requestedConfig
		if strings.TrimSpace(config.SyncToken) == "" {
			config.SyncToken = state.Config.SyncToken
		}
	}
	config, _ = ensureBuiltInApplicationsSeeded(config)
	config = NormalizeConfig(config)
	if strings.TrimSpace(namespace) != "" {
		config.Stack.Namespace = strings.TrimSpace(namespace)
		for index := range config.Stack.Common.Environments {
			if config.Stack.Common.Environments[index].Key == config.Stack.Common.SelectedEnvironment {
				config.Stack.Common.Environments[index].Namespace = config.Stack.Namespace
				break
			}
		}
	}

	client, err := NewKubernetesClient(access)
	if err != nil {
		return ClusterCheck{}, err
	}
	check, err := client.Preflight(ctx, config.Stack.Namespace)
	if err != nil {
		return ClusterCheck{}, err
	}
	check.ApplicationPreflights = preflightBuiltInApplications(ctx, client, config)
	check.MonitoringPreflights = preflightMonitoringComponents(ctx, client, config)
	return check, nil
}

func preflightBuiltInApplications(ctx context.Context, client *KubernetesClient, config Config) []ApplicationPreflightCheck {
	applications := catalogApplications(config.Stack.Applications)
	keys := make([]string, 0, len(applications))
	for key := range applications {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	candidates := make([]installPreflightCandidate, 0, len(keys))
	for _, key := range keys {
		application := applications[key]
		candidates = append(candidates, installPreflightCandidate{
			Key: key, Name: application.Name, Category: application.Category,
			Selection: InstallSelection{Applications: []string{key}},
		})
	}
	return preflightInstallCandidates(ctx, client, config, candidates)
}

func preflightMonitoringComponents(ctx context.Context, client *KubernetesClient, config Config) []ApplicationPreflightCheck {
	keys := make([]string, 0, len(config.Stack.MonitoringComponents))
	for key := range config.Stack.MonitoringComponents {
		if IsApplicationManifestKey(key) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	candidates := make([]installPreflightCandidate, 0, len(keys))
	for _, key := range keys {
		component := config.Stack.MonitoringComponents[key]
		candidates = append(candidates, installPreflightCandidate{
			Key: key, Name: component.Name, Category: component.Category,
			Selection: InstallSelection{Modules: []string{key}},
		})
	}
	return preflightInstallCandidates(ctx, client, config, candidates)
}

type installPreflightCandidate struct {
	Key       string
	Name      string
	Category  string
	Selection InstallSelection
}

func preflightInstallCandidates(ctx context.Context, client *KubernetesClient, config Config, candidates []installPreflightCandidate) []ApplicationPreflightCheck {
	checks := make([]ApplicationPreflightCheck, 0, len(candidates))
	for _, candidate := range candidates {
		check := ApplicationPreflightCheck{
			Application: candidate.Key,
			Name:        firstNonEmpty(strings.TrimSpace(candidate.Name), candidate.Key),
			Category:    strings.TrimSpace(candidate.Category),
			Namespace:   config.Stack.Namespace,
			Resources:   []ResourceResult{},
		}
		manifest, err := RenderSelectedManifest(config, candidate.Selection)
		if err != nil {
			check.Error = err.Error()
			checks = append(checks, check)
			continue
		}
		documents, err := parseResourceDocuments(manifest)
		if err != nil {
			check.Error = err.Error()
			checks = append(checks, check)
			continue
		}
		check.ResourceCount = len(documents)
		for _, document := range documents {
			if strings.TrimSpace(document.Namespace) != "" {
				check.Namespace = document.Namespace
				break
			}
		}

		resources, applyErr := client.Apply(ctx, manifest, true)
		check.Resources = resources
		check.CheckedResource = len(resources)
		check.Success = applyErr == nil
		if applyErr != nil {
			check.Error = applyErr.Error()
		}
		checks = append(checks, check)
	}
	return checks
}

func (c *Controller) StackStatus(ctx context.Context, access KubernetesAccess) (map[string]any, error) {
	state, err := c.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	client, err := NewKubernetesClient(access)
	if err != nil {
		return nil, err
	}
	return client.StackStatus(ctx, state.Config.Stack.Namespace)
}

func (c *Controller) SyncBundle(ctx context.Context, component, token string) (SyncBundle, error) {
	if c == nil || c.store == nil {
		return SyncBundle{}, fmt.Errorf("监控配置控制器未初始化")
	}
	revision, config, err := c.activeBundle(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncBundle{}, fmt.Errorf("尚未保存监控配置")
	}
	if err != nil {
		return SyncBundle{}, err
	}
	if !constantTimeEqual(strings.TrimSpace(token), strings.TrimSpace(config.SyncToken)) {
		return SyncBundle{}, ErrInvalidSyncToken
	}

	files := map[string]string{}
	switch strings.ToLower(strings.TrimSpace(component)) {
	case "vmagent":
		files["vmagent.yml"] = revision.VMAgentYAML
	case "vmalert":
		files["rules.yml"] = revision.VMAlertRulesYAML
	case "alertmanager":
		files["alertmanager.yml"] = revision.AlertmanagerYAML
	case "loki":
		files["fake/alert_rules.yaml"] = firstNonEmpty(revision.LokiRulesYAML, "groups: []\n")
	default:
		return SyncBundle{}, fmt.Errorf("不支持的配置同步组件 %q", component)
	}
	return SyncBundle{Version: revision.Version, Checksum: checksumFiles(files), Files: files}, nil
}

func (c *Controller) HTTPDiscovery(ctx context.Context, jobID, token string) ([]HTTPTargetGroup, string, error) {
	if c == nil || c.store == nil {
		return nil, "", fmt.Errorf("监控配置控制器未初始化")
	}
	revision, config, err := c.activeBundle(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", fmt.Errorf("尚未保存监控配置")
	}
	if err != nil {
		return nil, "", err
	}
	if !constantTimeEqual(strings.TrimSpace(token), strings.TrimSpace(config.SyncToken)) {
		return nil, "", ErrInvalidSyncToken
	}
	jobID = strings.TrimSpace(jobID)
	for _, job := range config.VictoriaMetrics.Jobs {
		if job.ID != jobID || !job.Enabled || job.Type != "static" {
			continue
		}
		return []HTTPTargetGroup{{
			Targets: append([]string(nil), job.StaticTargets...),
			Labels:  cloneStringMap(job.ExtraLabels),
		}}, revision.Checksum, nil
	}
	return nil, revision.Checksum, ErrDiscoveryJobNotFound
}

func (c *Controller) activeBundle(ctx context.Context) (Revision, Config, error) {
	c.activeMu.RLock()
	if c.active != nil {
		revision, config := c.active.revision, c.active.config
		c.activeMu.RUnlock()
		return revision, config, nil
	}
	c.activeMu.RUnlock()

	revision, config, err := c.store.ActiveBundle(ctx)
	if err != nil {
		return Revision{}, Config{}, err
	}
	c.activeMu.Lock()
	if c.active == nil {
		c.active = &activeBundleSnapshot{revision: revision, config: config}
	}
	revision, config = c.active.revision, c.active.config
	c.activeMu.Unlock()
	return revision, config, nil
}

func (c *Controller) setActiveBundle(revision Revision, config Config) {
	c.activeMu.Lock()
	c.active = &activeBundleSnapshot{revision: revision, config: config}
	c.activeMu.Unlock()
}

func constantTimeEqual(left, right string) bool {
	if left == "" || right == "" || len(left) != len(right) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func checksumFiles(files map[string]string) string {
	keys := make([]string, 0, len(files))
	for key := range files {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	hash := sha256.New()
	for _, key := range keys {
		_, _ = hash.Write([]byte(key))
		_, _ = hash.Write([]byte{0})
		_, _ = hash.Write([]byte(files[key]))
		_, _ = hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}
