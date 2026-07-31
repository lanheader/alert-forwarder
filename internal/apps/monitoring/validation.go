package monitoring

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	durationPattern       = regexp.MustCompile(`^(0|([0-9]+(ms|s|m|h|d|w|y))+)$`)
	namespacePattern      = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	identifierPattern     = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
	applicationKeyPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
)

func NormalizeConfig(config Config) Config {
	defaults := DefaultConfig()
	rawNamespace := strings.TrimSpace(config.Stack.Namespace)
	rawControlPlaneURL := strings.TrimSpace(config.Stack.ControlPlaneURL)
	rawImageRegistry := strings.TrimSpace(config.Stack.ImageRegistry)
	rawManifestCount := len(config.Stack.Manifests)
	rawApplicationCount := len(config.Stack.Applications)
	rawModules := config.Stack.Modules
	if config.LegacyPrometheus != nil && isEmptyVictoriaMetricsSpec(config.VictoriaMetrics) {
		config.VictoriaMetrics = *config.LegacyPrometheus
	}
	config.LegacyPrometheus = nil
	if config.Stack.Modules.LegacyPrometheus {
		config.Stack.Modules.VMAgent = true
		config.Stack.Modules.VictoriaMetrics = true
		config.Stack.Modules.VMAlert = true
	}
	if config.Stack.Modules.LegacyPromtail {
		config.Stack.Modules.Alloy = true
	}
	config.Stack.Modules.LegacyPrometheus = false
	config.Stack.Modules.LegacyPromtail = false

	config.Stack.Namespace = firstNonEmpty(config.Stack.Namespace, defaults.Stack.Namespace)
	config.Stack.ControlPlaneURL = strings.TrimSuffix(firstNonEmpty(config.Stack.ControlPlaneURL, defaults.Stack.ControlPlaneURL), "/")
	config.Stack.ImageRegistry = strings.TrimSuffix(firstNonEmpty(config.Stack.ImageRegistry, defaults.Stack.ImageRegistry), "/")
	config.Stack.ServiceType = firstNonEmpty(config.Stack.ServiceType, defaults.Stack.ServiceType)
	normalizeCommonConfig(&config.Stack.Common, config.Stack, defaults.Stack)
	config.Stack.RedisExporter.Address = firstNonEmpty(config.Stack.RedisExporter.Address, defaults.Stack.RedisExporter.Address)
	config.Stack.RedisExporter.PasswordSecretKey = firstNonEmpty(config.Stack.RedisExporter.PasswordSecretKey, defaults.Stack.RedisExporter.PasswordSecretKey)
	config.Stack.Storage.VictoriaMetricsSize = firstNonEmpty(config.Stack.Storage.VictoriaMetricsSize, config.Stack.Storage.LegacyPrometheusSize, defaults.Stack.Storage.VictoriaMetricsSize)
	config.Stack.Storage.VMAgentQueueSize = firstNonEmpty(config.Stack.Storage.VMAgentQueueSize, defaults.Stack.Storage.VMAgentQueueSize)
	config.Stack.Storage.LegacyPrometheusSize = ""
	config.Stack.Storage.AlertmanagerSize = firstNonEmpty(config.Stack.Storage.AlertmanagerSize, defaults.Stack.Storage.AlertmanagerSize)
	config.Stack.Storage.LokiSize = firstNonEmpty(config.Stack.Storage.LokiSize, defaults.Stack.Storage.LokiSize)
	config.Stack.Storage.GrafanaSize = firstNonEmpty(config.Stack.Storage.GrafanaSize, defaults.Stack.Storage.GrafanaSize)
	normalizeImages(&config.Stack.Images, defaults.Stack.Images)
	normalizeLimits(&config.Stack.Resources, defaults.Stack.Resources)
	config.Stack.Manifests = normalizeApplicationManifests(config.Stack.Manifests, config.Stack.Namespace)
	config.Stack.MonitoringComponents = normalizeMonitoringComponents(config.Stack.MonitoringComponents, config.Stack)
	migrateLegacyMonitoringManifestOverrides(&config)
	syncMonitoringComponentManifestsToLegacyStack(&config.Stack)
	config.Stack.Applications = normalizeConfiguredApplications(config.Stack.Applications)
	migrateLegacyApplicationManifestOverrides(&config)

	if !hasAnyModule(config.Stack.Modules) && !hasAnyApplicationEnabled(config.Stack.Applications) &&
		rawNamespace == "" && rawControlPlaneURL == "" && rawImageRegistry == "" &&
		rawManifestCount == 0 && rawApplicationCount == 0 && rawModules == (ModuleSpec{}) {
		config.Stack.Modules = defaults.Stack.Modules
	}
	config.VictoriaMetrics.ConfigMode = normalizeMode(firstNonEmpty(config.VictoriaMetrics.ConfigMode, config.VictoriaMetrics.Mode))
	config.VictoriaMetrics.RulesMode = normalizeMode(firstNonEmpty(config.VictoriaMetrics.RulesMode, config.VictoriaMetrics.Mode))
	config.VictoriaMetrics.Mode = ""
	config.VictoriaMetrics.EvaluationInterval = firstNonEmpty(config.VictoriaMetrics.EvaluationInterval, defaults.VictoriaMetrics.EvaluationInterval)
	config.VictoriaMetrics.ScrapeInterval = firstNonEmpty(config.VictoriaMetrics.ScrapeInterval, defaults.VictoriaMetrics.ScrapeInterval)
	config.VictoriaMetrics.ConfigCheckInterval = firstNonEmpty(config.VictoriaMetrics.ConfigCheckInterval, defaults.VictoriaMetrics.ConfigCheckInterval)
	config.VictoriaMetrics.Retention = firstNonEmpty(config.VictoriaMetrics.Retention, defaults.VictoriaMetrics.Retention)
	if config.VictoriaMetrics.Jobs == nil {
		config.VictoriaMetrics.Jobs = defaults.VictoriaMetrics.Jobs
	} else {
		config.VictoriaMetrics.Jobs, _ = reconcileManagedScrapeJobs(config.VictoriaMetrics.Jobs, defaults.VictoriaMetrics.Jobs)
	}
	if config.VictoriaMetrics.RuleGroups == nil {
		config.VictoriaMetrics.RuleGroups = defaults.VictoriaMetrics.RuleGroups
	}
	if config.VictoriaMetrics.RulesMode == ModeForm && len(config.VictoriaMetrics.RuleGroups) == 0 && strings.TrimSpace(config.VictoriaMetrics.RawRulesYAML) != "" {
		if groups, err := ImportRuleGroups(config.VictoriaMetrics.RawRulesYAML); err == nil {
			config.VictoriaMetrics.RuleGroups = groups
		}
	}
	for index := range config.VictoriaMetrics.Jobs {
		normalizeJob(&config.VictoriaMetrics.Jobs[index], index)
	}
	for groupIndex := range config.VictoriaMetrics.RuleGroups {
		normalizeRuleGroup(&config.VictoriaMetrics.RuleGroups[groupIndex], groupIndex)
	}
	config.Loki.RulesMode = normalizeMode(config.Loki.RulesMode)
	config.Loki.EvaluationInterval = firstNonEmpty(config.Loki.EvaluationInterval, defaults.Loki.EvaluationInterval)
	config.Loki.PollInterval = firstNonEmpty(config.Loki.PollInterval, defaults.Loki.PollInterval)
	if config.Loki.RuleGroups == nil {
		config.Loki.RuleGroups = []RuleGroup{}
	}
	if config.Loki.RulesMode == ModeForm && len(config.Loki.RuleGroups) == 0 && strings.TrimSpace(config.Loki.RawRulesYAML) != "" {
		if groups, err := ImportRuleGroups(config.Loki.RawRulesYAML); err == nil {
			config.Loki.RuleGroups = groups
		}
	}
	for groupIndex := range config.Loki.RuleGroups {
		normalizeRuleGroup(&config.Loki.RuleGroups[groupIndex], groupIndex)
	}

	config.Alertmanager.Mode = normalizeMode(config.Alertmanager.Mode)
	config.Alertmanager.ResolveTimeout = firstNonEmpty(config.Alertmanager.ResolveTimeout, defaults.Alertmanager.ResolveTimeout)
	if len(config.Alertmanager.GroupBy) == 0 {
		config.Alertmanager.GroupBy = append([]string(nil), defaults.Alertmanager.GroupBy...)
	}
	config.Alertmanager.GroupWait = firstNonEmpty(config.Alertmanager.GroupWait, defaults.Alertmanager.GroupWait)
	config.Alertmanager.GroupInterval = firstNonEmpty(config.Alertmanager.GroupInterval, defaults.Alertmanager.GroupInterval)
	config.Alertmanager.RepeatInterval = firstNonEmpty(config.Alertmanager.RepeatInterval, defaults.Alertmanager.RepeatInterval)
	config.Alertmanager.DefaultReceiver = firstNonEmpty(config.Alertmanager.DefaultReceiver, defaults.Alertmanager.DefaultReceiver)
	if config.Alertmanager.Receivers == nil {
		config.Alertmanager.Receivers = defaults.Alertmanager.Receivers
	}
	for index := range config.Alertmanager.Receivers {
		receiver := &config.Alertmanager.Receivers[index]
		if receiver.Name == "alert-forwarder" && isManagedForwarderWebhook(receiver.WebhookURL) {
			receiver.WebhookURL = config.Stack.ControlPlaneURL + "/prometheusalert"
		}
	}
	for index := range config.Alertmanager.Routes {
		route := &config.Alertmanager.Routes[index]
		route.Name = firstNonEmpty(route.Name, fmt.Sprintf("路由 %d", index+1))
		route.ID = firstNonEmpty(normalizeID(route.ID), stableID("route", route.Name, index))
		route.Receiver = firstNonEmpty(route.Receiver, config.Alertmanager.DefaultReceiver)
		for matcherIndex := range route.Matchers {
			route.Matchers[matcherIndex].Operator = firstNonEmpty(route.Matchers[matcherIndex].Operator, "=")
		}
	}
	for index := range config.Alertmanager.InhibitRules {
		rule := &config.Alertmanager.InhibitRules[index]
		rule.Name = firstNonEmpty(rule.Name, fmt.Sprintf("抑制规则 %d", index+1))
		rule.ID = firstNonEmpty(normalizeID(rule.ID), stableID("inhibit", rule.Name, index))
	}
	config.SyncToken = strings.TrimSpace(config.SyncToken)

	return config
}

func reconcileManagedScrapeJobs(jobs, defaults []ScrapeJob) ([]ScrapeJob, bool) {
	result := make([]ScrapeJob, 0, len(jobs)+1)
	hasAlertForwarder := false
	changed := false
	var defaultMicroserviceJob ScrapeJob
	for _, job := range defaults {
		if job.ID == "spring-boot-microservices" {
			defaultMicroserviceJob = job
			break
		}
	}

	for _, job := range jobs {
		if isLegacyStaticRedisExporterJob(job) {
			changed = true
			continue
		}
		if migrated, migratedJob := migrateLegacyMicroserviceScrapeJob(job, defaultMicroserviceJob); migrated {
			job = migratedJob
			changed = true
		}
		if job.ID == "alert-forwarder" || job.Name == "alert-forwarder" {
			hasAlertForwarder = true
			if !job.HonorLabels {
				job.HonorLabels = true
				changed = true
			}
		}
		result = append(result, job)
	}

	if !hasAlertForwarder {
		for _, job := range defaults {
			if job.ID == "alert-forwarder" {
				result = append(result, job)
				changed = true
				break
			}
		}
	}

	return result, changed
}

func migrateLegacyMicroserviceScrapeJob(job, defaults ScrapeJob) (bool, ScrapeJob) {
	if !isLegacyMicroserviceScrapeJob(job) || defaults.ID == "" {
		return false, job
	}

	job.Type = defaults.Type
	job.AppLabel = defaults.AppLabel
	job.AppPattern = defaults.AppPattern
	job.PortName = ""
	job.PortNumber = defaults.PortNumber
	job.MetricsPathAnnotation = ""
	if job.SelectorLabels == nil {
		job.SelectorLabels = map[string]string{}
	}
	if job.SelectorLabels["monitoring.e6yun.com/workload-type"] == "microservice" {
		delete(job.SelectorLabels, "monitoring.e6yun.com/workload-type")
	}
	if job.SelectorLabels["monitoring.e6yun.com/scrape"] == "true" {
		delete(job.SelectorLabels, "monitoring.e6yun.com/scrape")
	}
	if job.LabelMappings == nil {
		job.LabelMappings = map[string]string{}
	}
	if job.LabelMappings["app"] == "app.kubernetes.io/name" {
		delete(job.LabelMappings, "app")
	}
	if job.ExtraLabels == nil {
		job.ExtraLabels = map[string]string{}
	}
	for key, value := range defaults.ExtraLabels {
		if strings.TrimSpace(job.ExtraLabels[key]) == "" {
			job.ExtraLabels[key] = value
		}
	}
	return true, job
}

func isLegacyMicroserviceScrapeJob(job ScrapeJob) bool {
	if job.ID != "spring-boot-microservices" && job.Name != "spring-boot-microservices" {
		return false
	}
	if job.Type != "kubernetes_endpoints" || job.PortNumber != 0 || strings.TrimSpace(job.AppPattern) != "" {
		return false
	}
	legacyPortName := strings.TrimSpace(job.PortName)
	return legacyPortName == "" || strings.Contains(legacyPortName, "8080") || legacyPortName == "http|http-.*"
}

func isLegacyStaticRedisExporterJob(job ScrapeJob) bool {
	if job.Type != "static" || (job.ID != "redis-exporter" && job.Name != "redis-exporter") {
		return false
	}
	return len(job.StaticTargets) == 1 && strings.TrimSpace(job.StaticTargets[0]) == "redis-exporter:9121"
}

func isEmptyVictoriaMetricsSpec(spec VictoriaMetricsSpec) bool {
	return spec.Mode == "" &&
		spec.ConfigMode == "" &&
		spec.RulesMode == "" &&
		spec.EvaluationInterval == "" &&
		spec.ScrapeInterval == "" &&
		spec.ConfigCheckInterval == "" &&
		spec.Retention == "" &&
		spec.Jobs == nil &&
		spec.RuleGroups == nil &&
		spec.RawConfigYAML == "" &&
		spec.RawRulesYAML == ""
}

func isManagedForwarderWebhook(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Path != "/prometheusalert" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "alert-forwarder" || (strings.HasPrefix(host, "alert-forwarder.") && strings.HasSuffix(host, ".svc"))
}

func ValidateConfig(config Config) error {
	config = NormalizeConfig(config)
	if len(config.Stack.Namespace) > 63 || !namespacePattern.MatchString(config.Stack.Namespace) {
		return fmt.Errorf("监控命名空间 %q 不符合 Kubernetes 命名规则", config.Stack.Namespace)
	}
	if config.Stack.ServiceType != "ClusterIP" && config.Stack.ServiceType != "NodePort" && config.Stack.ServiceType != "LoadBalancer" {
		return fmt.Errorf("服务类型仅支持 ClusterIP、NodePort 或 LoadBalancer")
	}
	if strings.TrimSpace(config.SyncToken) == "" {
		return fmt.Errorf("监控配置同步令牌不能为空")
	}
	for name, value := range map[string]string{
		"VictoriaMetrics 保留时间":         config.VictoriaMetrics.Retention,
		"vmagent 采集间隔":                 config.VictoriaMetrics.ScrapeInterval,
		"动态配置检查间隔":                     config.VictoriaMetrics.ConfigCheckInterval,
		"vmalert 规则计算间隔":               config.VictoriaMetrics.EvaluationInterval,
		"Loki 规则计算间隔":                  config.Loki.EvaluationInterval,
		"Loki 规则同步间隔":                  config.Loki.PollInterval,
		"Alertmanager resolve_timeout": config.Alertmanager.ResolveTimeout,
		"Alertmanager group_wait":      config.Alertmanager.GroupWait,
		"Alertmanager group_interval":  config.Alertmanager.GroupInterval,
		"Alertmanager repeat_interval": config.Alertmanager.RepeatInterval,
	} {
		if !durationPattern.MatchString(value) {
			return fmt.Errorf("%s %q 不是有效时长", name, value)
		}
	}

	if config.VictoriaMetrics.ConfigMode == ModeYAML {
		if err := validateYAMLDocument("vmagent 配置", config.VictoriaMetrics.RawConfigYAML); err != nil {
			return err
		}
	} else if err := validateScrapeJobs(config.VictoriaMetrics); err != nil {
		return err
	}
	if config.VictoriaMetrics.RulesMode == ModeYAML {
		if err := validateYAMLDocument("vmalert 规则", config.VictoriaMetrics.RawRulesYAML); err != nil {
			return err
		}
	} else if err := validateRuleGroups(config.VictoriaMetrics.RuleGroups, "MetricsQL"); err != nil {
		return err
	}
	if config.Loki.RulesMode == ModeYAML {
		if err := validateYAMLDocument("Loki 规则", config.Loki.RawRulesYAML); err != nil {
			return err
		}
	} else if err := validateRuleGroups(config.Loki.RuleGroups, "LogQL"); err != nil {
		return err
	}

	if config.Alertmanager.Mode == ModeYAML {
		if err := validateYAMLDocument("Alertmanager 配置", config.Alertmanager.RawYAML); err != nil {
			return err
		}
	} else if err := validateAlertmanagerForm(config.Alertmanager); err != nil {
		return err
	}
	if err := validateApplicationManifests(config); err != nil {
		return err
	}

	return nil
}

func normalizeApplicationManifests(values map[string]string, namespace string) map[string]string {
	normalized := make(map[string]string)
	for key, value := range values {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" && value != "" {
			normalizedValue := value + "\n"
			if isApplicationManifestKey(key) {
				if rewritten, err := normalizeManagedApplicationManifestYAML(normalizedValue, namespace, key); err == nil {
					normalizedValue = rewritten
				}
			}
			normalized[key] = normalizedValue
		}
	}
	return normalized
}

func migrateLegacyApplicationManifestOverrides(config *Config) {
	if config == nil || len(config.Stack.Manifests) == 0 {
		return
	}
	if config.Stack.Applications == nil {
		config.Stack.Applications = map[string]ApplicationSpec{}
	}
	seeds := seededApplicationCatalog()
	for key, manifest := range config.Stack.Manifests {
		if isApplicationManifestKey(key) {
			continue
		}
		application, ok := config.Stack.Applications[key]
		if !ok {
			continue
		}
		seedManifest := strings.TrimSpace(seeds[key].Manifest)
		currentManifest := strings.TrimSpace(application.Manifest)
		if currentManifest == "" || currentManifest == seedManifest {
			application.Manifest = strings.TrimSpace(manifest) + "\n"
		}
		config.Stack.Applications[key] = application
		delete(config.Stack.Manifests, key)
	}
}

func migrateLegacyMonitoringManifestOverrides(config *Config) {
	if config == nil || len(config.Stack.Manifests) == 0 {
		return
	}
	if config.Stack.MonitoringComponents == nil {
		config.Stack.MonitoringComponents = map[string]ApplicationSpec{}
	}
	seeds := buildMonitoringComponentCatalogFromStack(config.Stack)
	for key, manifest := range config.Stack.Manifests {
		if !isApplicationManifestKey(key) {
			continue
		}
		component, ok := config.Stack.MonitoringComponents[key]
		if !ok {
			continue
		}
		seedManifest := strings.TrimSpace(seeds[key].Manifest)
		currentManifest := strings.TrimSpace(component.Manifest)
		if currentManifest == "" || currentManifest == seedManifest {
			component.Manifest = strings.TrimSpace(manifest) + "\n"
		}
		config.Stack.MonitoringComponents[key] = component
	}
}

func validateApplicationManifests(config Config) error {
	if len(config.Stack.Manifests) == 0 && len(config.Stack.Applications) == 0 {
		return nil
	}

	resourceOwners := make(map[string]string)
	for _, application := range applicationManifestKeys {
		generated, err := renderedApplicationManifest(config, application)
		if err != nil {
			return fmt.Errorf("生成应用 %s 的默认安装清单失败: %w", application, err)
		}
		documents, err := parseResourceDocuments(generated)
		if err != nil {
			return err
		}
		for _, document := range documents {
			resourceOwners[document.identity()] = application
		}
	}

	customOwners := make(map[string]string)
	for application, manifest := range config.Stack.Manifests {
		if !isApplicationManifestKey(application) {
			return fmt.Errorf("不支持应用 %q 的安装清单", application)
		}
		_, documents, err := monitoringComponentManifestDocuments(config, application, manifest)
		if err != nil {
			return fmt.Errorf("应用 %s 的安装清单无效: %w", application, err)
		}
		for _, document := range documents {
			if isSharedStackResource(document) {
				return fmt.Errorf("应用 %s 的安装清单不能覆盖平台共享资源 %s/%s", application, document.Kind, document.Name)
			}
			if document.Namespace != "" && document.Namespace != config.Stack.Namespace && !isMetricsServerSystemBinding(application, document) {
				return fmt.Errorf("应用 %s 的资源 %s/%s 必须部署在命名空间 %s", application, document.Kind, document.Name, config.Stack.Namespace)
			}
			if owner := resourceOwners[document.identity()]; owner != "" && owner != application {
				return fmt.Errorf("应用 %s 的安装清单不能覆盖应用 %s 的资源 %s/%s", application, owner, document.Kind, document.Name)
			}
			if owner := customOwners[document.identity()]; owner != "" {
				return fmt.Errorf("应用 %s 与应用 %s 的安装清单包含重复资源 %s/%s", application, owner, document.Kind, document.Name)
			}
			customOwners[document.identity()] = application
		}
	}
	for key, application := range config.Stack.Applications {
		if isApplicationManifestKey(key) {
			return fmt.Errorf("应用 %q 是平台内置组件，不能作为自定义应用保存", key)
		}
		if len(key) > 63 || !applicationKeyPattern.MatchString(key) {
			return fmt.Errorf("应用标识 %q 不符合 Kubernetes 命名规则", key)
		}
		if strings.TrimSpace(application.Name) == "" {
			return fmt.Errorf("应用 %q 的名称不能为空", key)
		}
		if strings.TrimSpace(application.Manifest) == "" {
			if application.Enabled {
				return fmt.Errorf("应用 %q 已启用但安装清单为空", application.Name)
			}
			continue
		}
		if !application.Enabled {
			continue
		}
		targetNamespace := applicationTargetNamespace(config, application)
		_, documents, err := applicationManifestDocuments(config, application)
		if err != nil {
			return fmt.Errorf("应用 %s 的安装清单无效: %w", application.Name, err)
		}
		for _, document := range documents {
			if isSharedStackResource(document) {
				return fmt.Errorf("应用 %s 的安装清单不能覆盖平台共享资源 %s/%s", application.Name, document.Kind, document.Name)
			}
			if document.Namespace != "" && document.Namespace != targetNamespace && !isMetricsServerSystemBinding(key, document) {
				return fmt.Errorf("应用 %s 的资源 %s/%s 必须部署在命名空间 %s", application.Name, document.Kind, document.Name, targetNamespace)
			}
			if owner := resourceOwners[document.identity()]; owner != "" && owner != key {
				return fmt.Errorf("应用 %s 的安装清单不能覆盖应用 %s 的资源 %s/%s", application.Name, owner, document.Kind, document.Name)
			}
			if owner := customOwners[document.identity()]; owner != "" && owner != key {
				return fmt.Errorf("应用 %s 与应用 %s 的安装清单包含重复资源 %s/%s", application.Name, owner, document.Kind, document.Name)
			}
			customOwners[document.identity()] = key
		}
	}
	return nil
}

func isMetricsServerSystemBinding(application string, document resourceDocument) bool {
	return application == "metrics_server" && document.Kind == "RoleBinding" &&
		document.Namespace == "kube-system" && document.Name == "alert-forwarder-metrics-server-auth-reader"
}

func validateScrapeJobs(spec VictoriaMetricsSpec) error {
	jobNames := map[string]struct{}{}
	for _, job := range spec.Jobs {
		if !job.Enabled {
			continue
		}
		if strings.TrimSpace(job.Name) == "" {
			return fmt.Errorf("采集任务名称不能为空")
		}
		if _, exists := jobNames[job.Name]; exists {
			return fmt.Errorf("采集任务名称 %q 重复", job.Name)
		}
		jobNames[job.Name] = struct{}{}
		if !durationPattern.MatchString(job.Interval) || !durationPattern.MatchString(job.Timeout) {
			return fmt.Errorf("采集任务 %q 的采集间隔或超时时间无效", job.Name)
		}
		switch job.Type {
		case "static":
			if len(job.StaticTargets) == 0 {
				return fmt.Errorf("静态采集任务 %q 至少需要一个目标", job.Name)
			}
		case "kubernetes_endpoints", "kubernetes_pods":
			if job.PortNumber < 0 || job.PortNumber > 65535 {
				return fmt.Errorf("采集任务 %q 的端口号必须在 1-65535 之间", job.Name)
			}
		default:
			return fmt.Errorf("采集任务 %q 使用了不支持的类型 %q", job.Name, job.Type)
		}
	}

	return nil
}

func validateRuleGroups(groups []RuleGroup, queryLanguage string) error {
	for _, group := range groups {
		if !group.Enabled {
			continue
		}
		if strings.TrimSpace(group.Name) == "" {
			return fmt.Errorf("规则组名称不能为空")
		}
		if group.Interval != "" && !durationPattern.MatchString(group.Interval) {
			return fmt.Errorf("规则组 %q 的计算间隔无效", group.Name)
		}
		for _, rule := range group.Rules {
			if !rule.Enabled {
				continue
			}
			if strings.TrimSpace(rule.Name) == "" || strings.TrimSpace(rule.Expr) == "" {
				return fmt.Errorf("规则组 %q 中的规则名称和 %s 不能为空", group.Name, queryLanguage)
			}
			if rule.For != "" && !durationPattern.MatchString(rule.For) {
				return fmt.Errorf("告警规则 %q 的持续时间无效", rule.Name)
			}
		}
	}
	return nil
}

func validateAlertmanagerForm(spec AlertmanagerSpec) error {
	receivers := map[string]struct{}{}
	for _, receiver := range spec.Receivers {
		name := strings.TrimSpace(receiver.Name)
		if name == "" || strings.TrimSpace(receiver.WebhookURL) == "" {
			return fmt.Errorf("Alertmanager 接收器名称和 Webhook 地址不能为空")
		}
		if _, exists := receivers[name]; exists {
			return fmt.Errorf("Alertmanager 接收器 %q 重复", name)
		}
		receivers[name] = struct{}{}
	}
	if _, exists := receivers[spec.DefaultReceiver]; !exists {
		return fmt.Errorf("默认接收器 %q 不存在", spec.DefaultReceiver)
	}
	for _, route := range spec.Routes {
		if !route.Enabled {
			continue
		}
		if _, exists := receivers[route.Receiver]; !exists {
			return fmt.Errorf("路由 %q 引用了不存在的接收器 %q", route.Name, route.Receiver)
		}
		for _, matcher := range route.Matchers {
			if strings.TrimSpace(matcher.Label) == "" {
				return fmt.Errorf("路由 %q 存在空标签匹配条件", route.Name)
			}
			if !validMatcherOperator(matcher.Operator) {
				return fmt.Errorf("路由 %q 使用了不支持的匹配操作符 %q", route.Name, matcher.Operator)
			}
		}
	}
	return nil
}

func validateYAMLDocument(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s不能为空", name)
	}
	var decoded any
	if err := yaml.Unmarshal([]byte(value), &decoded); err != nil {
		return fmt.Errorf("%s YAML 无效: %w", name, err)
	}
	return nil
}

func normalizeJob(job *ScrapeJob, index int) {
	job.Name = strings.TrimSpace(job.Name)
	job.ID = firstNonEmpty(normalizeID(job.ID), stableID("job", job.Name, index))
	job.Type = firstNonEmpty(job.Type, "static")
	job.Scheme = firstNonEmpty(job.Scheme, "http")
	job.MetricsPath = firstNonEmpty(job.MetricsPath, "/metrics")
	job.Interval = firstNonEmpty(job.Interval, "30s")
	job.Timeout = firstNonEmpty(job.Timeout, "10s")
	job.AppLabel = firstNonEmpty(job.AppLabel, "app")
	if job.PortNumber < 0 {
		job.PortNumber = 0
	}
	job.PortNameLabel = strings.TrimSpace(job.PortNameLabel)
	job.MetricsPathAnnotation = strings.TrimSpace(job.MetricsPathAnnotation)
	if job.SelectorLabels == nil {
		job.SelectorLabels = map[string]string{}
	}
	if job.LabelMappings == nil {
		job.LabelMappings = map[string]string{}
	}
	if job.ExtraLabels == nil {
		job.ExtraLabels = map[string]string{}
	}
	job.StaticTargets = cleanStrings(job.StaticTargets)
	job.Namespaces = cleanStrings(job.Namespaces)
}

func normalizeRuleGroup(group *RuleGroup, index int) {
	group.Name = strings.TrimSpace(group.Name)
	group.ID = firstNonEmpty(normalizeID(group.ID), stableID("group", group.Name, index))
	group.Interval = firstNonEmpty(group.Interval, "30s")
	if group.Rules == nil {
		group.Rules = []AlertRule{}
	}
	for ruleIndex := range group.Rules {
		rule := &group.Rules[ruleIndex]
		rule.Name = strings.TrimSpace(rule.Name)
		rule.ID = firstNonEmpty(normalizeID(rule.ID), stableID("rule", rule.Name, ruleIndex))
		rule.Expr = strings.TrimSpace(rule.Expr)
		rule.For = firstNonEmpty(rule.For, "1m")
		rule.Severity = firstNonEmpty(strings.ToLower(rule.Severity), "warning")
		rule.Dimension = firstNonEmpty(rule.Dimension, "service")
		if rule.Labels == nil {
			rule.Labels = map[string]string{}
		}
		if rule.Annotations == nil {
			rule.Annotations = map[string]string{}
		}
	}
}

func normalizeImages(target *ImageSpec, defaults ImageSpec) {
	target.VMAgent = firstNonEmpty(target.VMAgent, defaults.VMAgent)
	target.VictoriaMetrics = firstNonEmpty(target.VictoriaMetrics, defaults.VictoriaMetrics)
	target.VMAlert = firstNonEmpty(target.VMAlert, defaults.VMAlert)
	target.Alertmanager = firstNonEmpty(target.Alertmanager, defaults.Alertmanager)
	target.KubeStateMetrics = firstNonEmpty(target.KubeStateMetrics, defaults.KubeStateMetrics)
	target.NodeExporter = firstNonEmpty(target.NodeExporter, defaults.NodeExporter)
	target.Grafana = firstNonEmpty(target.Grafana, defaults.Grafana)
	target.Loki = firstNonEmpty(target.Loki, defaults.Loki)
	target.Alloy = firstNonEmpty(target.Alloy, defaults.Alloy)
	target.MetricsServer = firstNonEmpty(target.MetricsServer, defaults.MetricsServer)
	target.RedisExporter = firstNonEmpty(target.RedisExporter, defaults.RedisExporter)
	target.ConfigSync = firstNonEmpty(target.ConfigSync, defaults.ConfigSync)
	target.LegacyPrometheus = ""
	target.LegacyPromtail = ""
}

func normalizeLimits(target *ComponentLimits, defaults ComponentLimits) {
	legacy := ResourceSpec{}
	if target.LegacyPrometheus != nil {
		legacy = *target.LegacyPrometheus
	}
	normalizeResource(&target.VMAgent, defaults.VMAgent)
	if target.VictoriaMetrics.RequestCPU == "" {
		target.VictoriaMetrics = legacy
	}
	normalizeResource(&target.VictoriaMetrics, defaults.VictoriaMetrics)
	normalizeResource(&target.VMAlert, defaults.VMAlert)
	normalizeResource(&target.Alertmanager, defaults.Alertmanager)
	normalizeResource(&target.KubeStateMetrics, defaults.KubeStateMetrics)
	normalizeResource(&target.NodeExporter, defaults.NodeExporter)
	normalizeResource(&target.Grafana, defaults.Grafana)
	normalizeResource(&target.Loki, defaults.Loki)
	normalizeResource(&target.Alloy, defaults.Alloy)
	normalizeResource(&target.MetricsServer, defaults.MetricsServer)
	normalizeResource(&target.RedisExporter, defaults.RedisExporter)
	target.LegacyPrometheus = nil
}

func normalizeCommonConfig(target *CommonConfigSpec, stack StackSpec, defaults StackSpec) {
	if target == nil {
		return
	}
	target.SelectedEnvironment = strings.TrimSpace(target.SelectedEnvironment)
	legacyDatabase := target.Database
	legacyNamespace := strings.TrimSpace(target.DefaultNamespace)
	environments := make([]CommonEnvironmentSpec, 0, len(target.Environments))
	seenKeys := make(map[string]int, len(target.Environments))

	for index, item := range target.Environments {
		environment := normalizeCommonEnvironment(item, defaults.Common.Database)
		environment.Key = normalizeCommonEnvironmentKey(environment.Key, environment.Name, index)
		if count := seenKeys[environment.Key]; count > 0 {
			environment.Key = fmt.Sprintf("%s-%d", environment.Key, count+1)
		}
		seenKeys[environment.Key]++
		if environment.Name == "" {
			environment.Name = fmt.Sprintf("环境 %d", index+1)
		}
		environments = append(environments, environment)
	}

	if len(environments) == 0 {
		environment := normalizeCommonEnvironment(CommonEnvironmentSpec{
			Key:             normalizeCommonEnvironmentKey(target.SelectedEnvironment, target.SelectedEnvironment, 0),
			Name:            firstNonEmpty(target.SelectedEnvironment, "默认环境"),
			Namespace:       firstNonEmpty(legacyNamespace, stack.Namespace),
			ControlPlaneURL: stack.ControlPlaneURL,
			ImageRegistry:   stack.ImageRegistry,
			ImagePullSecret: stack.ImagePullSecret,
			StorageClass:    stack.StorageClass,
			ServiceType:     stack.ServiceType,
			Database:        legacyDatabase,
		}, defaults.Common.Database)
		environments = append(environments, environment)
	}

	selectedIndex := 0
	if target.SelectedEnvironment != "" {
		for index, item := range environments {
			if item.Key == target.SelectedEnvironment {
				selectedIndex = index
				break
			}
		}
	}
	target.SelectedEnvironment = environments[selectedIndex].Key
	target.Environments = environments
	target.DefaultNamespace = environments[selectedIndex].Namespace
	target.Database = environments[selectedIndex].Database
}

func normalizeCommonEnvironment(value CommonEnvironmentSpec, databaseDefaults CommonDatabaseSpec) CommonEnvironmentSpec {
	value.Key = strings.TrimSpace(value.Key)
	value.Name = strings.TrimSpace(value.Name)
	value.Namespace = strings.TrimSpace(value.Namespace)
	value.ControlPlaneURL = strings.TrimSuffix(strings.TrimSpace(value.ControlPlaneURL), "/")
	value.ImageRegistry = strings.TrimSuffix(strings.TrimSpace(value.ImageRegistry), "/")
	value.ImagePullSecret = strings.TrimSpace(value.ImagePullSecret)
	value.StorageClass = strings.TrimSpace(value.StorageClass)
	value.ServiceType = firstNonEmpty(strings.TrimSpace(value.ServiceType), "ClusterIP")
	value.Database.Host = strings.TrimSpace(value.Database.Host)
	value.Database.Port = firstNonEmpty(strings.TrimSpace(value.Database.Port), databaseDefaults.Port)
	value.Database.User = firstNonEmpty(strings.TrimSpace(value.Database.User), databaseDefaults.User)
	value.Database.Password = strings.TrimSpace(value.Database.Password)
	value.Database.NacosDBName = firstNonEmpty(strings.TrimSpace(value.Database.NacosDBName), databaseDefaults.NacosDBName)
	value.Database.XXLJobDBName = firstNonEmpty(strings.TrimSpace(value.Database.XXLJobDBName), databaseDefaults.XXLJobDBName)
	value.Database.ApolloConfigDBName = firstNonEmpty(strings.TrimSpace(value.Database.ApolloConfigDBName), databaseDefaults.ApolloConfigDBName)
	value.Database.ApolloPortalDBName = firstNonEmpty(strings.TrimSpace(value.Database.ApolloPortalDBName), databaseDefaults.ApolloPortalDBName)
	return value
}

func normalizeCommonEnvironmentKey(key, name string, index int) string {
	normalized := strings.ToLower(normalizeID(firstNonEmpty(strings.TrimSpace(key), strings.TrimSpace(name))))
	if normalized == "" {
		return fmt.Sprintf("environment-%d", index+1)
	}
	return normalized
}

func normalizeResource(target *ResourceSpec, defaults ResourceSpec) {
	target.RequestCPU = firstNonEmpty(target.RequestCPU, defaults.RequestCPU)
	target.RequestMemory = firstNonEmpty(target.RequestMemory, defaults.RequestMemory)
	target.LimitCPU = firstNonEmpty(target.LimitCPU, defaults.LimitCPU)
	target.LimitMemory = firstNonEmpty(target.LimitMemory, defaults.LimitMemory)
}

func normalizeMode(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), ModeYAML) {
		return ModeYAML
	}
	return ModeForm
}

func normalizeID(value string) string {
	return strings.Trim(identifierPattern.ReplaceAllString(strings.TrimSpace(value), "-"), "-")
}

func stableID(prefix, value string, index int) string {
	hash := sha1.Sum([]byte(fmt.Sprintf("%s:%s:%d", prefix, value, index)))
	return prefix + "-" + hex.EncodeToString(hash[:4])
}

func cleanStrings(values []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func validMatcherOperator(value string) bool {
	switch strings.TrimSpace(value) {
	case "=", "!=", "=~", "!~":
		return true
	default:
		return false
	}
}

func hasAnyModule(modules ModuleSpec) bool {
	return modules.VMAgent || modules.VictoriaMetrics || modules.VMAlert || modules.Alertmanager ||
		modules.KubeStateMetrics || modules.NodeExporter || modules.Grafana || modules.Loki || modules.Alloy || modules.MetricsServer || modules.RedisExporter
}

func seededApplicationCatalog() map[string]ApplicationSpec {
	seeds := DefaultApplicationCatalog()
	result := make(map[string]ApplicationSpec, len(seeds))
	for key, application := range seeds {
		application.Key = key
		application.BuiltIn = true
		if application.Values == nil {
			application.Values = map[string]string{}
		}
		if application.Parameters == nil {
			application.Parameters = []ApplicationParameter{}
		}
		if strings.TrimSpace(application.Manifest) != "" {
			application.Manifest = strings.TrimSpace(application.Manifest) + "\n"
		}
		result[key] = applyApplicationValueDefaults(application)
	}
	return result
}

func ensureBuiltInApplicationsSeeded(config Config) (Config, bool) {
	seeds := seededApplicationCatalog()
	if config.Stack.Applications == nil {
		config.Stack.Applications = map[string]ApplicationSpec{}
	}
	changed := false
	for key, seed := range seeds {
		existing, ok := config.Stack.Applications[key]
		if !ok {
			config.Stack.Applications[key] = cloneApplicationSpec(seed)
			changed = true
			continue
		}
		merged := mergeBuiltinApplicationSpec(key, seed, existing)
		if !reflect.DeepEqual(existing, merged) {
			config.Stack.Applications[key] = merged
			changed = true
		}
	}
	return config, changed
}

func catalogApplications(values map[string]ApplicationSpec) map[string]ApplicationSpec {
	normalized := normalizeConfiguredApplications(values)
	result := make(map[string]ApplicationSpec)
	for key, application := range normalized {
		if !application.BuiltIn {
			continue
		}
		result[key] = cloneApplicationSpec(application)
	}
	return result
}

func normalizeConfiguredApplications(values map[string]ApplicationSpec) map[string]ApplicationSpec {
	result := make(map[string]ApplicationSpec, len(values))
	for key, application := range values {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		application.Key = key
		if application.Values == nil {
			application.Values = map[string]string{}
		}
		if application.Parameters == nil {
			application.Parameters = []ApplicationParameter{}
		}
		if strings.TrimSpace(application.Manifest) != "" {
			application.Manifest = strings.TrimSpace(application.Manifest) + "\n"
		}
		result[key] = applyApplicationValueDefaults(application)
	}
	for key, application := range result {
		result[key] = applyApplicationValueDefaults(application)
	}
	return result
}

func cloneApplicationSpec(application ApplicationSpec) ApplicationSpec {
	application.Dependencies = append([]string(nil), application.Dependencies...)
	application.Parameters = append([]ApplicationParameter(nil), application.Parameters...)
	application.Values = cloneStringMap(application.Values)
	return application
}

func hasAnyApplicationEnabled(values map[string]ApplicationSpec) bool {
	for _, application := range values {
		if application.Enabled {
			return true
		}
	}
	return false
}

func mergeBuiltinApplicationSpec(key string, base, override ApplicationSpec) ApplicationSpec {
	merged := cloneApplicationSpec(base)
	merged.Key = firstNonEmpty(strings.TrimSpace(override.Key), merged.Key)
	merged.Name = firstNonEmpty(strings.TrimSpace(override.Name), merged.Name)
	merged.Category = firstNonEmpty(strings.TrimSpace(override.Category), merged.Category)
	merged.Description = firstNonEmpty(strings.TrimSpace(override.Description), merged.Description)
	merged.Enabled = override.Enabled
	merged.BuiltIn = true
	merged.Dependencies = cleanStrings(append(merged.Dependencies, override.Dependencies...))
	merged.Parameters = mergeApplicationParameters(key, base.Parameters, override.Parameters)
	merged.Values = cloneStringMap(base.Values)
	allowedValueKeys := make(map[string]struct{}, len(merged.Parameters))
	for _, item := range merged.Parameters {
		valueKey := strings.TrimSpace(item.Key)
		if valueKey != "" {
			allowedValueKeys[valueKey] = struct{}{}
		}
	}
	for valueKey, value := range override.Values {
		valueKey = strings.TrimSpace(valueKey)
		if valueKey != "" {
			if _, ok := allowedValueKeys[valueKey]; !ok {
				continue
			}
			merged.Values[valueKey] = normalizeBuiltinOverrideValue(key, valueKey, strings.TrimSpace(value))
		}
	}
	overrideManifest := strings.TrimSpace(override.Manifest)
	if overrideManifest != "" {
		if (key == "apollo" && looksLikeLegacyBuiltinApolloManifest(overrideManifest)) ||
			(key == "nacos" && looksLikeLegacyBuiltinNacosManifest(overrideManifest)) ||
			(key == "rabbitmq" && looksLikeLegacyBuiltinRabbitMQManifest(overrideManifest)) ||
			(key == "redis" && looksLikeLegacyBuiltinRedisManifest(overrideManifest)) ||
			(key == "zookeeper" && looksLikeLegacyBuiltinZookeeperManifest(overrideManifest)) ||
			(key == "nginx" && looksLikeLegacyBuiltinNginxManifest(overrideManifest)) ||
			(key == "storm" && looksLikeLegacyBuiltinStormManifest(overrideManifest)) ||
			(key == "xxljob" && looksLikeLegacyBuiltinXXLJobManifest(overrideManifest)) {
			merged.Manifest = base.Manifest
		} else {
			merged.Manifest = overrideManifest + "\n"
		}
	}
	return applyApplicationValueDefaults(merged)
}

func mergeApplicationParameters(appKey string, base, override []ApplicationParameter) []ApplicationParameter {
	if len(base) == 0 {
		return append([]ApplicationParameter(nil), override...)
	}
	merged := make([]ApplicationParameter, 0, len(base)+len(override))
	seen := make(map[string]ApplicationParameter, len(base)+len(override))
	order := make([]string, 0, len(base)+len(override))
	allowed := make(map[string]struct{}, len(base))

	for _, item := range base {
		key := strings.TrimSpace(item.Key)
		if key == "" {
			continue
		}
		allowed[key] = struct{}{}
		seen[key] = item
		order = append(order, key)
	}
	for _, item := range override {
		key := strings.TrimSpace(item.Key)
		if key == "" {
			continue
		}
		if _, ok := allowed[key]; !ok {
			if shouldDropLegacyBuiltinParameter(appKey, key) {
				continue
			}
			continue
		}
		if baseItem, ok := seen[key]; ok {
			if strings.TrimSpace(item.Label) != "" {
				baseItem.Label = item.Label
			}
			if strings.TrimSpace(item.Type) != "" {
				baseItem.Type = item.Type
			}
			if strings.TrimSpace(item.Description) != "" {
				baseItem.Description = item.Description
			}
			if strings.TrimSpace(item.Default) != "" {
				baseItem.Default = item.Default
			}
			baseItem.Required = item.Required
			baseItem = normalizeBuiltinMergedParameter(appKey, key, baseItem)
			seen[key] = baseItem
			continue
		}
		seen[key] = normalizeBuiltinMergedParameter(appKey, key, item)
		order = append(order, key)
	}
	for _, key := range order {
		merged = append(merged, normalizeBuiltinMergedParameter(appKey, key, seen[key]))
	}
	return merged
}

func shouldDropLegacyBuiltinParameter(appKey, key string) bool {
	switch appKey {
	case "apollo":
		switch strings.TrimSpace(key) {
		case "image", "config_db", "portal_db", "db_password_secret", "config_db_url", "portal_db_url":
			return true
		}
	}
	return false
}

func looksLikeLegacyBuiltinApolloManifest(value string) bool {
	return strings.Contains(value, "{{APP_PARAM:config_db_url}}") ||
		strings.Contains(value, "{{APP_PARAM:portal_db_url}}") ||
		strings.Contains(value, "apolloconfig/apollo-adminservice:2.3.0") ||
		strings.Contains(value, "apolloconfig/apollo-configservice:2.3.0") ||
		strings.Contains(value, "apolloconfig/apollo-portal:2.3.0")
}

func looksLikeLegacyBuiltinNacosManifest(value string) bool {
	return (strings.Contains(value, "{{APP_PARAM:nacos_servers}}") ||
		strings.Contains(value, "MYSQL_SERVICE_HOST") ||
		strings.Contains(value, "MYSQL_SERVICE_PASSWORD")) &&
		!strings.Contains(value, "configMapKeyRef")
}

func looksLikeLegacyBuiltinRabbitMQManifest(value string) bool {
	return !strings.Contains(value, "rabbitmq-headless") || !strings.Contains(value, "15692")
}

func looksLikeLegacyBuiltinRedisManifest(value string) bool {
	return !strings.Contains(value, "redis-headless")
}

func looksLikeLegacyBuiltinZookeeperManifest(value string) bool {
	return strings.Contains(value, "/start-zookeeper") ||
		strings.Contains(value, "/zookeeper-ready") ||
		(strings.Contains(value, "serviceName: zookeeper\n") && strings.Contains(value, "zookeeper-headless"))
}

func looksLikeLegacyBuiltinNginxManifest(value string) bool {
	return !strings.Contains(value, "{{APP_PARAM:config_default_conf}}")
}

func looksLikeLegacyBuiltinStormManifest(value string) bool {
	return !strings.Contains(value, "storm-nimbus-headless") || !strings.Contains(value, "storm-config")
}

func looksLikeLegacyBuiltinXXLJobManifest(value string) bool {
	return strings.Contains(value, "name: PARAMS")
}

func normalizeBuiltinOverrideValue(appKey, valueKey, value string) string {
	if appKey == "apollo" && valueKey == "dev_meta" && value == "http://localhost:8080" {
		return "http://localhost:8080/"
	}
	if appKey == "apollo" && valueKey == "portal_java_opts" && value == "-Dapollo_profile=github,auth" {
		return "-Dapollo_profile=github,auth -Deureka.service.url=http://localhost:8080/eureka"
	}
	if appKey == "apollo" && valueKey == "jdbc_options" && value == "useSSL=false&characterEncoding=utf8" {
		return "useSSL=false"
	}
	if valueKey == "image" {
		return normalizeBuiltinImageValue(appKey, value)
	}
	return value
}

func normalizeBuiltinMergedParameter(appKey, key string, parameter ApplicationParameter) ApplicationParameter {
	switch appKey {
	case "apollo":
		switch key {
		case "dev_meta":
			if strings.TrimSpace(parameter.Default) == "http://localhost:8080" {
				parameter.Default = "http://localhost:8080/"
			}
		case "portal_java_opts":
			if strings.TrimSpace(parameter.Default) == "-Dapollo_profile=github,auth" {
				parameter.Default = "-Dapollo_profile=github,auth -Deureka.service.url=http://localhost:8080/eureka"
			}
		case "jdbc_options":
			if strings.TrimSpace(parameter.Default) == "useSSL=false&characterEncoding=utf8" {
				parameter.Default = "useSSL=false"
			}
		}
	case "rabbitmq":
		switch key {
		case "image":
			if normalized := normalizeBuiltinImageValue(appKey, strings.TrimSpace(parameter.Default)); normalized != "" {
				parameter.Default = normalized
			}
		case "replicas":
			if strings.TrimSpace(parameter.Default) == "" {
				parameter.Default = "1"
			}
		case "storage_size":
			if strings.TrimSpace(parameter.Default) == "" {
				parameter.Default = "20Gi"
			}
		}
	case "nacos", "redis", "zookeeper", "zkui", "storm", "xxljob", "vsftpd", "nginx":
		if key == "image" {
			if normalized := normalizeBuiltinImageValue(appKey, strings.TrimSpace(parameter.Default)); normalized != "" {
				parameter.Default = normalized
			}
		}
	}
	return parameter
}

func normalizeBuiltinImageValue(appKey, value string) string {
	value = strings.TrimSpace(value)
	switch appKey {
	case "nacos":
		return normalizeLegacyImage(value, "nacos:v2.2.3",
			"nacos/nacos-server:v2.3.2",
			"docker.e6gpshk.com:8443/e6yun-common/nacos:v2.3.2",
			"docker.e6gpshk.com:8443/e6yun-common/nacos/nacos-server:v2.3.2",
		)
	case "redis":
		return normalizeLegacyImage(value, "e6-redis:v5.0.13",
			"redis:7.2.5",
			"docker.e6gpshk.com:8443/e6yun-common/redis:7.2.5",
			"docker.e6gpshk.com:8443/e6yun-common/e6-redis:v5.0.13",
		)
	case "rabbitmq":
		return normalizeLegacyImage(value, "e6-rabbitmq:3.11-management",
			"rabbitmq:3.13-management",
			"rabbitmq:3.11-management",
			"docker.e6gpshk.com:8443/e6yun-common/rabbitmq:3.13-management",
			"docker.e6gpshk.com:8443/e6yun-common/rabbitmq:3.11-management",
			"docker.e6gpshk.com:8443/e6yun-common/e6-rabbitmq:3.11-management",
		)
	case "zookeeper":
		return normalizeLegacyImage(value, "e6-zookeeper:3.9",
			"bitnami/zookeeper:3.9.3",
			"docker.e6gpshk.com:8443/e6yun-common/bitnami/zookeeper:3.9.3",
			"docker.e6gpshk.com:8443/e6yun-common/zookeeper:3.9",
			"docker.e6gpshk.com:8443/e6yun-common/e6-zookeeper:3.9",
			"e6-zookeeper:3.9",
		)
	case "zkui":
		return normalizeLegacyImage(value, "zkui:v2.0",
			"qnib/plain-zkui:latest",
			"docker.e6gpshk.com:8443/e6yun-common/zkui:v2.0",
		)
	case "storm":
		return normalizeLegacyImage(value, "base-storm:v1.2.4",
			"storm:2.6.2",
			"docker.e6gpshk.com:8443/e6yun-common/base-storm:v1.2.4",
		)
	case "xxljob":
		return normalizeLegacyImage(value, "xxl-job:v2.2.1",
			"xuxueli/xxl-job-admin:2.4.1",
			"docker.e6gpshk.com:8443/e6yun-common/xxl-job:v2.2.1",
		)
	case "vsftpd":
		return normalizeLegacyImage(value, "vsftpd:v1.0",
			"fauria/vsftpd:latest",
			"docker.e6gpshk.com:8443/e6yun-common/vsftpd:v1.0",
		)
	case "nginx":
		return normalizeLegacyImage(value, "nginx:v1.23.1",
			"nginx:1.27.0",
			"docker.e6gpshk.com:8443/e6yun-common/nginx:1.27.0",
			"docker.e6gpshk.com:8443/e6yun-common/nginx:v1.23.1",
		)
	default:
		return value
	}
}

func normalizeLegacyImage(value, fallback string, legacy ...string) string {
	if value == "" {
		return fallback
	}
	for _, item := range legacy {
		if value == item {
			return fallback
		}
	}
	return value
}
