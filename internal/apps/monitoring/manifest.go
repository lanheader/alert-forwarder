package monitoring

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type vmagentConfigYAML struct {
	Global        map[string]any   `yaml:"global"`
	ScrapeConfigs []map[string]any `yaml:"scrape_configs"`
}

type ruleFileYAML struct {
	Groups []ruleGroupYAML `yaml:"groups"`
}

type ruleGroupYAML struct {
	Name     string          `yaml:"name"`
	Interval string          `yaml:"interval,omitempty"`
	Rules    []alertRuleYAML `yaml:"rules"`
}

type alertRuleYAML struct {
	Alert       string            `yaml:"alert"`
	Expr        string            `yaml:"expr"`
	For         string            `yaml:"for,omitempty"`
	Labels      map[string]string `yaml:"labels,omitempty"`
	Annotations map[string]string `yaml:"annotations,omitempty"`
}

type alertmanagerConfigYAML struct {
	Global       map[string]any      `yaml:"global"`
	Route        amRouteYAML         `yaml:"route"`
	Receivers    []amReceiverYAML    `yaml:"receivers"`
	InhibitRules []amInhibitRuleYAML `yaml:"inhibit_rules,omitempty"`
}

type amRouteYAML struct {
	Receiver       string        `yaml:"receiver"`
	GroupBy        []string      `yaml:"group_by,omitempty"`
	GroupWait      string        `yaml:"group_wait,omitempty"`
	GroupInterval  string        `yaml:"group_interval,omitempty"`
	RepeatInterval string        `yaml:"repeat_interval,omitempty"`
	Matchers       []string      `yaml:"matchers,omitempty"`
	Continue       bool          `yaml:"continue,omitempty"`
	Routes         []amRouteYAML `yaml:"routes,omitempty"`
}

type amReceiverYAML struct {
	Name           string          `yaml:"name"`
	WebhookConfigs []amWebhookYAML `yaml:"webhook_configs,omitempty"`
}

type amWebhookYAML struct {
	URL          string `yaml:"url"`
	SendResolved bool   `yaml:"send_resolved"`
}

type amInhibitRuleYAML struct {
	SourceMatchers []string `yaml:"source_matchers"`
	TargetMatchers []string `yaml:"target_matchers"`
	Equal          []string `yaml:"equal,omitempty"`
}

func Render(config Config) (Bundle, error) {
	config = NormalizeConfig(config)
	if err := ValidateConfig(config); err != nil {
		return Bundle{}, err
	}

	vmagentYAML, vmalertRulesYAML, err := renderVictoriaMetrics(config)
	if err != nil {
		return Bundle{}, err
	}
	lokiRulesYAML, err := renderLokiRules(config.Loki)
	if err != nil {
		return Bundle{}, err
	}
	alertmanagerYAML, err := renderAlertmanager(config)
	if err != nil {
		return Bundle{}, err
	}
	stackYAML, err := renderStackWithApplicationManifests(config)
	if err != nil {
		return Bundle{}, err
	}

	hash := sha256.New()
	configJSON, err := json.Marshal(config)
	if err != nil {
		return Bundle{}, fmt.Errorf("计算监控配置校验值失败: %w", err)
	}
	_, _ = hash.Write(configJSON)
	_, _ = hash.Write([]byte{0})
	for _, value := range []string{stackYAML, vmagentYAML, vmalertRulesYAML, lokiRulesYAML, alertmanagerYAML} {
		_, _ = hash.Write([]byte(value))
		_, _ = hash.Write([]byte{0})
	}

	return Bundle{
		StackYAML: stackYAML, VMAgentYAML: vmagentYAML, VMAlertRulesYAML: vmalertRulesYAML,
		LokiRulesYAML: lokiRulesYAML, AlertmanagerYAML: alertmanagerYAML, Checksum: hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

var applicationManifestKeys = []string{
	"victoria_metrics", "vmagent", "alertmanager", "vmalert", "kube_state_metrics",
	"node_exporter", "redis_exporter", "metrics_server", "loki", "alloy", "grafana",
}

func RenderApplicationManifest(config Config, application string, generated bool) (string, error) {
	config = NormalizeConfig(config)
	if err := ValidateConfig(config); err != nil {
		return "", err
	}
	if isApplicationManifestKey(application) {
		if !generated {
			if component, ok := monitoringComponentSpec(config, application); ok && strings.TrimSpace(component.Manifest) != "" {
				return normalizeManagedApplicationManifestYAML(component.Manifest, config.Stack.Namespace, application)
			}
			if manifest := strings.TrimSpace(config.Stack.Manifests[application]); manifest != "" {
				return normalizeManagedApplicationManifestYAML(manifest, config.Stack.Namespace, application)
			}
		}
		manifest, err := renderedApplicationManifest(config, application)
		if err != nil {
			return "", err
		}
		return parameterizeMonitoringComponentManifest(config, application, manifest)
	}
	if app, ok := config.Stack.Applications[application]; ok {
		if !generated && strings.TrimSpace(app.Manifest) != "" {
			return normalizeYAML(app.Manifest), nil
		}
		if strings.TrimSpace(app.Manifest) == "" {
			return "", nil
		}
		manifest, _, err := applicationManifestDocuments(config, app)
		return manifest, err
	}
	return "", fmt.Errorf("不支持的应用 %q", application)
}

func renderStackWithApplicationManifests(config Config) (string, error) {
	baseYAML, err := renderStack(config)
	if err != nil {
		return baseYAML, err
	}
	if len(config.Stack.Manifests) == 0 && !hasAnyApplicationEnabled(config.Stack.Applications) {
		return baseYAML, nil
	}
	baseDocuments, err := parseResourceDocuments(baseYAML)
	if err != nil {
		return "", err
	}

	replaced := make(map[string]struct{})
	customDocuments := make([]resourceDocument, 0)
	for _, application := range applicationManifestKeys {
		manifest := strings.TrimSpace(config.Stack.Manifests[application])
		if manifest == "" || !applicationEnabled(config.Stack.Modules, application) {
			continue
		}
		generatedManifest, err := renderedApplicationManifest(config, application)
		if err != nil {
			return "", err
		}
		generatedDocuments, err := parseResourceDocuments(generatedManifest)
		if err != nil {
			return "", err
		}
		for _, document := range generatedDocuments {
			replaced[document.identity()] = struct{}{}
		}
		_, parsedCustom, err := monitoringComponentManifestDocuments(config, application, manifest)
		if err != nil {
			return "", fmt.Errorf("解析应用 %s 的安装清单失败: %w", application, err)
		}
		customDocuments = append(customDocuments, parsedCustom...)
	}
	for key, app := range config.Stack.Applications {
		if !app.Enabled || strings.TrimSpace(app.Manifest) == "" {
			continue
		}
		_, documents, err := applicationManifestDocuments(config, app)
		if err != nil {
			return "", fmt.Errorf("解析应用 %s 的安装清单失败: %w", key, err)
		}
		customDocuments = append(customDocuments, documents...)
	}

	merged := make([]resourceDocument, 0, len(baseDocuments)+len(customDocuments))
	for _, document := range baseDocuments {
		if _, exists := replaced[document.identity()]; !exists {
			merged = append(merged, document)
		}
	}
	merged = append(merged, customDocuments...)
	return joinResourceDocuments(merged), nil
}

func renderedApplicationManifest(config Config, application string) (string, error) {
	if !isApplicationManifestKey(application) {
		return "", fmt.Errorf("不支持的应用 %q", application)
	}
	config.Stack.Manifests = map[string]string{}
	config.Stack.Modules = ModuleSpec{}
	setApplicationEnabled(&config.Stack.Modules, application, true)
	raw, err := renderStack(config)
	if err != nil {
		return "", err
	}
	documents, err := parseResourceDocuments(raw)
	if err != nil {
		return "", err
	}
	filtered := documents[:0]
	for _, document := range documents {
		if !isSharedStackResource(document) {
			filtered = append(filtered, document)
		}
	}
	if len(filtered) == 0 {
		return "", fmt.Errorf("应用 %s 没有可部署资源", application)
	}
	return joinResourceDocuments(filtered), nil
}

func RenderSelectedManifest(config Config, selection InstallSelection) (string, error) {
	config = NormalizeConfig(config)
	moduleKeys := cleanStrings(selection.Modules)
	applicationKeys := cleanStrings(selection.Applications)
	if len(moduleKeys) == 0 && len(applicationKeys) == 0 {
		bundle, err := Render(config)
		if err != nil {
			return "", err
		}
		return bundle.StackYAML, nil
	}

	collected := make([]resourceDocument, 0)
	seen := make(map[string]struct{})
	appendDocuments := func(documents []resourceDocument) {
		for _, document := range documents {
			identity := document.identity()
			if _, exists := seen[identity]; exists {
				continue
			}
			seen[identity] = struct{}{}
			collected = append(collected, document)
		}
	}
	if len(moduleKeys) > 0 {
		sharedYAML, err := renderStack(config)
		if err != nil {
			return "", err
		}
		sharedDocuments, err := parseResourceDocuments(sharedYAML)
		if err != nil {
			return "", err
		}
		for _, document := range sharedDocuments {
			if isMonitoringSyncSecret(document) {
				appendDocuments([]resourceDocument{document})
			}
		}
	}

	for _, key := range moduleKeys {
		if !isApplicationManifestKey(key) {
			return "", fmt.Errorf("不支持的监控组件 %q", key)
		}
		manifest := strings.TrimSpace(config.Stack.Manifests[key])
		if manifest == "" {
			generated, err := renderedApplicationManifest(config, key)
			if err != nil {
				return "", err
			}
			manifest = generated
		}
		_, documents, err := monitoringComponentManifestDocuments(config, key, manifest)
		if err != nil {
			return "", fmt.Errorf("解析应用 %s 的安装清单失败: %w", key, err)
		}
		appendDocuments(documents)
	}

	for _, key := range applicationKeys {
		app, ok := config.Stack.Applications[key]
		if !ok {
			return "", fmt.Errorf("应用 %q 不存在", key)
		}
		if strings.TrimSpace(app.Manifest) == "" {
			continue
		}
		_, documents, err := applicationManifestDocuments(config, app)
		if err != nil {
			return "", fmt.Errorf("解析应用 %s 的安装清单失败: %w", key, err)
		}
		appendDocuments(documents)
	}

	if len(collected) == 0 {
		return "", fmt.Errorf("当前选择没有可下发资源")
	}
	return joinResourceDocuments(collected), nil
}

func isSharedStackResource(document resourceDocument) bool {
	return document.Kind == "Namespace" || isMonitoringSyncSecret(document)
}

func isMonitoringSyncSecret(document resourceDocument) bool {
	return document.Kind == "Secret" && document.Name == "alert-forwarder-monitoring-sync"
}

func isApplicationManifestKey(application string) bool {
	for _, key := range applicationManifestKeys {
		if key == application {
			return true
		}
	}
	return false
}

func IsApplicationManifestKey(application string) bool {
	return isApplicationManifestKey(application)
}

func applicationEnabled(modules ModuleSpec, application string) bool {
	switch application {
	case "vmagent":
		return modules.VMAgent
	case "victoria_metrics":
		return modules.VictoriaMetrics
	case "vmalert":
		return modules.VMAlert
	case "alertmanager":
		return modules.Alertmanager
	case "kube_state_metrics":
		return modules.KubeStateMetrics
	case "node_exporter":
		return modules.NodeExporter
	case "redis_exporter":
		return modules.RedisExporter
	case "grafana":
		return modules.Grafana
	case "loki":
		return modules.Loki
	case "alloy":
		return modules.Alloy
	case "metrics_server":
		return modules.MetricsServer
	default:
		return false
	}
}

func setApplicationEnabled(modules *ModuleSpec, application string, enabled bool) {
	switch application {
	case "vmagent":
		modules.VMAgent = enabled
	case "victoria_metrics":
		modules.VictoriaMetrics = enabled
	case "vmalert":
		modules.VMAlert = enabled
	case "alertmanager":
		modules.Alertmanager = enabled
	case "kube_state_metrics":
		modules.KubeStateMetrics = enabled
	case "node_exporter":
		modules.NodeExporter = enabled
	case "redis_exporter":
		modules.RedisExporter = enabled
	case "grafana":
		modules.Grafana = enabled
	case "loki":
		modules.Loki = enabled
	case "alloy":
		modules.Alloy = enabled
	case "metrics_server":
		modules.MetricsServer = enabled
	}
}

func joinResourceDocuments(documents []resourceDocument) string {
	var output strings.Builder
	for index, document := range documents {
		if index > 0 {
			output.WriteString("---\n")
		}
		output.Write(bytes.TrimSpace(document.Body))
		output.WriteByte('\n')
	}
	return output.String()
}

func renderVictoriaMetrics(config Config) (string, string, error) {
	var vmagentYAML string
	if config.VictoriaMetrics.ConfigMode == ModeYAML {
		vmagentYAML = normalizeYAML(config.VictoriaMetrics.RawConfigYAML)
	} else {
		jobs := make([]map[string]any, 0, len(config.VictoriaMetrics.Jobs))
		for _, job := range config.VictoriaMetrics.Jobs {
			if !job.Enabled {
				continue
			}
			jobs = append(jobs, renderScrapeJob(job))
		}
		vmagentConfig := vmagentConfigYAML{
			Global: map[string]any{
				"scrape_interval": config.VictoriaMetrics.ScrapeInterval,
			},
			ScrapeConfigs: jobs,
		}
		vmagentBytes, err := yaml.Marshal(vmagentConfig)
		if err != nil {
			return "", "", fmt.Errorf("生成 vmagent 配置失败: %w", err)
		}
		vmagentYAML = string(vmagentBytes)
	}

	var rulesYAML string
	if config.VictoriaMetrics.RulesMode == ModeYAML {
		rulesYAML = normalizeYAML(config.VictoriaMetrics.RawRulesYAML)
	} else {
		var err error
		rulesYAML, err = renderRuleGroups(config.VictoriaMetrics.RuleGroups)
		if err != nil {
			return "", "", fmt.Errorf("生成 vmalert 告警规则失败: %w", err)
		}
	}

	return vmagentYAML, rulesYAML, nil
}

func renderLokiRules(spec LokiSpec) (string, error) {
	if spec.RulesMode == ModeYAML {
		return normalizeYAML(spec.RawRulesYAML), nil
	}
	rulesYAML, err := renderRuleGroups(spec.RuleGroups)
	if err != nil {
		return "", fmt.Errorf("生成 Loki 告警规则失败: %w", err)
	}
	return rulesYAML, nil
}

func renderRuleGroups(groups []RuleGroup) (string, error) {
	rules := ruleFileYAML{Groups: make([]ruleGroupYAML, 0, len(groups))}
	for _, group := range groups {
		if !group.Enabled {
			continue
		}
		renderedGroup := ruleGroupYAML{Name: group.Name, Interval: group.Interval}
		for _, rule := range group.Rules {
			if !rule.Enabled {
				continue
			}
			labels := cloneStringMap(rule.Labels)
			labels["severity"] = rule.Severity
			labels["dimension"] = rule.Dimension
			annotations := cloneStringMap(rule.Annotations)
			annotations["summary"] = rule.Summary
			annotations["description"] = rule.Description
			renderedGroup.Rules = append(renderedGroup.Rules, alertRuleYAML{
				Alert: rule.Name, Expr: rule.Expr, For: rule.For, Labels: labels, Annotations: annotations,
			})
		}
		if len(renderedGroup.Rules) > 0 {
			rules.Groups = append(rules.Groups, renderedGroup)
		}
	}
	rulesBytes, err := yaml.Marshal(rules)
	if err != nil {
		return "", err
	}
	return string(rulesBytes), nil
}

func renderScrapeJob(job ScrapeJob) map[string]any {
	result := map[string]any{
		"job_name":        job.Name,
		"scheme":          job.Scheme,
		"metrics_path":    job.MetricsPath,
		"scrape_interval": job.Interval,
		"scrape_timeout":  job.Timeout,
	}
	if job.HonorLabels {
		result["honor_labels"] = true
	}

	switch job.Type {
	case "static":
		staticConfig := map[string]any{"targets": job.StaticTargets}
		if len(job.ExtraLabels) > 0 {
			staticConfig["labels"] = job.ExtraLabels
		}
		result["static_configs"] = []any{staticConfig}
	case "kubernetes_pods":
		result["kubernetes_sd_configs"] = []any{kubernetesSD("pod", job.Namespaces)}
		result["relabel_configs"] = kubernetesRelabelConfigs(job, "pod")
	default:
		result["kubernetes_sd_configs"] = []any{kubernetesSD("endpoints", job.Namespaces)}
		result["relabel_configs"] = kubernetesRelabelConfigs(job, "endpoints")
	}
	return result
}

func vmagentYAMLHasLegacyMicroserviceJob(raw string) bool {
	var config vmagentConfigYAML
	if err := yaml.Unmarshal([]byte(raw), &config); err != nil {
		return false
	}
	for _, job := range config.ScrapeConfigs {
		if strings.TrimSpace(fmt.Sprint(job["job_name"])) != "spring-boot-microservices" {
			continue
		}
		discovery, _ := job["kubernetes_sd_configs"].([]any)
		for _, item := range discovery {
			settings, _ := item.(map[string]any)
			if strings.TrimSpace(fmt.Sprint(settings["role"])) == "endpoints" {
				return true
			}
		}
		return false
	}
	return false
}

func kubernetesSD(role string, namespaces []string) map[string]any {
	result := map[string]any{"role": role}
	if len(namespaces) > 0 {
		result["namespaces"] = map[string]any{"names": namespaces}
	}
	return result
}

func kubernetesRelabelConfigs(job ScrapeJob, role string) []any {
	items := make([]any, 0, 16)
	if job.AppPattern != "" {
		metaLabel := "__meta_kubernetes_pod_label_" + sanitizeMetaLabel(job.AppLabel)
		if role == "endpoints" {
			metaLabel = "__meta_kubernetes_service_label_" + sanitizeMetaLabel(job.AppLabel)
		}
		items = append(items, map[string]any{
			"source_labels": []string{metaLabel}, "action": "keep", "regex": job.AppPattern,
		})
	}
	for _, key := range sortedMapKeys(job.SelectorLabels) {
		metaLabel := "__meta_kubernetes_pod_label_" + sanitizeMetaLabel(key)
		if role == "endpoints" {
			metaLabel = "__meta_kubernetes_service_label_" + sanitizeMetaLabel(key)
		}
		items = append(items, map[string]any{
			"source_labels": []string{metaLabel}, "action": "keep", "regex": job.SelectorLabels[key],
		})
	}
	if job.PortName != "" {
		portLabel := "__meta_kubernetes_pod_container_port_name"
		if role == "endpoints" {
			portLabel = "__meta_kubernetes_endpoint_port_name"
		}
		items = append(items, map[string]any{
			"source_labels": []string{portLabel}, "action": "keep", "regex": job.PortName,
		})
	}
	if job.PortNumber > 0 {
		if role == "pod" {
			items = append(items, map[string]any{
				"source_labels": []string{"__meta_kubernetes_pod_container_port_number"},
				"action":        "keep",
				"regex":         strconv.Itoa(job.PortNumber),
			})
		} else {
			items = append(items, map[string]any{
				"source_labels": []string{"__address__"},
				"action":        "keep",
				"regex":         fmt.Sprintf(`.+:%d`, job.PortNumber),
			})
		}
	}
	if role == "endpoints" && job.PortNameLabel != "" {
		metaLabel := "__meta_kubernetes_service_label_" + sanitizeMetaLabel(job.PortNameLabel)
		items = append(items, map[string]any{
			"source_labels": []string{"__meta_kubernetes_endpoint_port_name"},
			"target_label":  metaLabel,
			"action":        "keepequal",
		})
	}
	items = append(items, map[string]any{
		"source_labels": []string{"__meta_kubernetes_namespace"}, "target_label": "namespace",
	})
	if role == "endpoints" && job.MetricsPathAnnotation != "" {
		metaLabel := "__meta_kubernetes_service_annotation_" + sanitizeMetaLabel(job.MetricsPathAnnotation)
		items = append(items, map[string]any{
			"source_labels": []string{metaLabel},
			"regex":         "(.+)",
			"target_label":  "__metrics_path__",
			"replacement":   "$1",
		})
	}
	if role == "pod" {
		items = append(items,
			map[string]any{"source_labels": []string{"__meta_kubernetes_pod_name"}, "target_label": "pod"},
			map[string]any{"source_labels": []string{"__meta_kubernetes_pod_label_" + sanitizeMetaLabel(job.AppLabel)}, "target_label": "app"},
		)
	} else {
		items = append(items,
			map[string]any{"source_labels": []string{"__meta_kubernetes_service_name"}, "target_label": "service"},
			map[string]any{"source_labels": []string{"__meta_kubernetes_service_label_" + sanitizeMetaLabel(job.AppLabel)}, "target_label": "app"},
		)
	}
	for _, targetLabel := range sortedMapKeys(job.LabelMappings) {
		sourceLabel := job.LabelMappings[targetLabel]
		metaLabel := "__meta_kubernetes_pod_label_" + sanitizeMetaLabel(sourceLabel)
		if role == "endpoints" {
			metaLabel = "__meta_kubernetes_service_label_" + sanitizeMetaLabel(sourceLabel)
		}
		items = append(items, map[string]any{
			"source_labels": []string{metaLabel}, "target_label": targetLabel,
		})
	}
	for _, key := range sortedMapKeys(job.ExtraLabels) {
		items = append(items, map[string]any{"target_label": key, "replacement": job.ExtraLabels[key]})
	}
	return items
}

func renderAlertmanager(config Config) (string, error) {
	if config.Alertmanager.Mode == ModeYAML {
		return normalizeYAML(config.Alertmanager.RawYAML), nil
	}

	spec := config.Alertmanager
	routes := append([]AMRoute(nil), spec.Routes...)
	sort.SliceStable(routes, func(i, j int) bool {
		if routes[i].Priority == routes[j].Priority {
			return routes[i].Name < routes[j].Name
		}
		return routes[i].Priority < routes[j].Priority
	})
	root := amRouteYAML{
		Receiver: spec.DefaultReceiver, GroupBy: spec.GroupBy, GroupWait: spec.GroupWait,
		GroupInterval: spec.GroupInterval, RepeatInterval: spec.RepeatInterval,
	}
	for _, route := range routes {
		if !route.Enabled {
			continue
		}
		root.Routes = append(root.Routes, amRouteYAML{
			Receiver: route.Receiver, GroupBy: route.GroupBy, GroupWait: route.GroupWait,
			GroupInterval: route.GroupInterval, RepeatInterval: route.RepeatInterval,
			Matchers: renderMatchers(route.Matchers), Continue: route.Continue,
		})
	}

	receivers := make([]amReceiverYAML, 0, len(spec.Receivers))
	for _, receiver := range spec.Receivers {
		receivers = append(receivers, amReceiverYAML{
			Name:           receiver.Name,
			WebhookConfigs: []amWebhookYAML{{URL: receiver.WebhookURL, SendResolved: receiver.SendResolved}},
		})
	}
	inhibitRules := make([]amInhibitRuleYAML, 0, len(spec.InhibitRules))
	for _, rule := range spec.InhibitRules {
		if !rule.Enabled {
			continue
		}
		inhibitRules = append(inhibitRules, amInhibitRuleYAML{
			SourceMatchers: renderMatchers(rule.SourceMatchers), TargetMatchers: renderMatchers(rule.TargetMatchers), Equal: rule.Equal,
		})
	}

	raw, err := yaml.Marshal(alertmanagerConfigYAML{
		Global: map[string]any{"resolve_timeout": spec.ResolveTimeout},
		Route:  root, Receivers: receivers, InhibitRules: inhibitRules,
	})
	if err != nil {
		return "", fmt.Errorf("生成 Alertmanager 配置失败: %w", err)
	}
	return string(raw), nil
}

func renderMatchers(matchers []Matcher) []string {
	items := make([]string, 0, len(matchers))
	for _, matcher := range matchers {
		items = append(items, strings.TrimSpace(matcher.Label)+strings.TrimSpace(matcher.Operator)+strconv.Quote(matcher.Value))
	}
	return items
}

func normalizeYAML(value string) string {
	return strings.TrimSpace(value) + "\n"
}

func cloneStringMap(values map[string]string) map[string]string {
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		key = strings.TrimSpace(key)
		if key != "" {
			cloned[key] = strings.TrimSpace(value)
		}
	}
	return cloned
}

func sortedMapKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sanitizeMetaLabel(value string) string {
	value = strings.TrimSpace(value)
	value = strings.NewReplacer("/", "_", ".", "_", "-", "_").Replace(value)
	if value == "" {
		return "app"
	}
	return value
}
