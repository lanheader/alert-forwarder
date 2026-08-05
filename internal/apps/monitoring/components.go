package monitoring

import "strings"

type monitoringComponentDefinition struct {
	Key          string
	Name         string
	Category     string
	Description  string
	Dependencies []string
	StorageField string
	ResourceKind string
}

var monitoringComponentDefinitions = []monitoringComponentDefinition{
	{Key: "vmagent", Name: "vmagent", Category: "指标采集", Description: "发现采集目标并将指标可靠写入 VictoriaMetrics。", Dependencies: []string{"victoria_metrics"}, StorageField: "vmagent_queue_size", ResourceKind: "vmagent"},
	{Key: "victoria_metrics", Name: "VictoriaMetrics", Category: "指标存储", Description: "存储和查询集群、节点、中间件与微服务时序指标。", StorageField: "victoria_metrics_size", ResourceKind: "victoria_metrics"},
	{Key: "vmalert", Name: "vmalert", Category: "告警计算", Description: "执行 MetricsQL 告警规则和记录规则。", Dependencies: []string{"victoria_metrics", "alertmanager"}, ResourceKind: "vmalert"},
	{Key: "alertmanager", Name: "Alertmanager", Category: "告警路由", Description: "完成告警聚合、路由、抑制和恢复通知。", StorageField: "alertmanager_size", ResourceKind: "alertmanager"},
	{Key: "kube_state_metrics", Name: "kube-state-metrics", Category: "集群采集", Description: "生成 Kubernetes 工作负载和对象状态指标。", ResourceKind: "kube_state_metrics"},
	{Key: "node_exporter", Name: "node-exporter", Category: "节点采集", Description: "采集节点 CPU、内存、磁盘和网络指标。", ResourceKind: "node_exporter"},
	{Key: "grafana", Name: "Grafana", Category: "数据展示", Description: "集中展示指标、日志和监控仪表盘。", StorageField: "grafana_size", ResourceKind: "grafana"},
	{Key: "loki", Name: "Loki", Category: "日志存储", Description: "集中存储和查询 Kubernetes 容器日志。", StorageField: "loki_size", ResourceKind: "loki"},
	{Key: "alloy", Name: "Grafana Alloy", Category: "日志采集", Description: "采集节点上的容器日志并写入 Loki。", Dependencies: []string{"loki"}, ResourceKind: "alloy"},
	{Key: "metrics_server", Name: "metrics-server", Category: "资源指标", Description: "为 kubectl top 和 HPA 提供 Kubernetes 资源指标。", ResourceKind: "metrics_server"},
	{Key: "redis_exporter", Name: "redis-exporter", Category: "中间件采集", Description: "采集 Redis 可用性、内存、连接数和 Key 淘汰等指标。", ResourceKind: "redis_exporter"},
}

func buildMonitoringComponentCatalogFromStack(stack StackSpec) map[string]ApplicationSpec {
	result := make(map[string]ApplicationSpec, len(monitoringComponentDefinitions))
	for _, definition := range monitoringComponentDefinitions {
		spec := ApplicationSpec{
			Key:          definition.Key,
			Name:         definition.Name,
			Category:     definition.Category,
			Description:  definition.Description,
			BuiltIn:      true,
			Dependencies: append([]string(nil), definition.Dependencies...),
			Enabled:      monitoringModuleEnabled(stack.Modules, definition.Key),
			Parameters:   buildMonitoringComponentParameters(definition, stack),
			Values:       map[string]string{},
		}
		spec.Values["image"] = monitoringImageValue(stack.Images, definition.Key)
		if definition.StorageField != "" {
			spec.Values["storage_size"] = monitoringStorageValue(stack.Storage, definition.StorageField)
		}
		if definition.ResourceKind != "" {
			resource := monitoringResourceValue(stack.Resources, definition.ResourceKind)
			spec.Values["request_cpu"] = resource.RequestCPU
			spec.Values["request_memory"] = resource.RequestMemory
			spec.Values["limit_cpu"] = resource.LimitCPU
			spec.Values["limit_memory"] = resource.LimitMemory
		}
		if definition.Key == "redis_exporter" {
			spec.Values["address"] = strings.TrimSpace(stack.RedisExporter.Address)
			spec.Values["password_secret_name"] = strings.TrimSpace(stack.RedisExporter.PasswordSecretName)
			spec.Values["password_secret_key"] = strings.TrimSpace(stack.RedisExporter.PasswordSecretKey)
			spec.Values["skip_latency_histogram"] = boolString(stack.RedisExporter.SkipLatencyHistogram)
		}
		if manifest := strings.TrimSpace(stack.Manifests[definition.Key]); manifest != "" {
			spec.Manifest = manifest + "\n"
		}
		result[definition.Key] = applyApplicationValueDefaults(spec)
	}
	return result
}

func normalizeMonitoringComponents(values map[string]ApplicationSpec, stack StackSpec) map[string]ApplicationSpec {
	defaults := buildMonitoringComponentCatalogFromStack(stack)
	result := make(map[string]ApplicationSpec, len(defaults))
	for key, application := range defaults {
		result[key] = syncMonitoringComponentFromStack(key, cloneApplicationSpec(application), stack)
	}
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
			if rewritten, err := normalizeManagedApplicationManifestYAML(application.Manifest, stack.Namespace, key); err == nil {
				application.Manifest = rewritten
			}
		}
		if base, ok := defaults[key]; ok {
			result[key] = syncMonitoringComponentFromStack(key, mergeBuiltinApplicationSpec(key, base, application), stack)
			continue
		}
		result[key] = applyApplicationValueDefaults(application)
	}
	for key, application := range result {
		result[key] = syncMonitoringComponentFromStack(key, applyApplicationValueDefaults(application), stack)
	}
	return result
}

func monitoringComponentSpec(config Config, key string) (ApplicationSpec, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return ApplicationSpec{}, false
	}
	if component, ok := config.Stack.MonitoringComponents[key]; ok {
		component.Key = firstNonEmpty(strings.TrimSpace(component.Key), key)
		component.Name = firstNonEmpty(strings.TrimSpace(component.Name), key)
		return syncMonitoringComponentFromStack(key, applyApplicationValueDefaults(component), config.Stack), true
	}
	defaults := buildMonitoringComponentCatalogFromStack(config.Stack)
	component, ok := defaults[key]
	if !ok {
		return ApplicationSpec{}, false
	}
	component.Key = firstNonEmpty(strings.TrimSpace(component.Key), key)
	component.Name = firstNonEmpty(strings.TrimSpace(component.Name), key)
	return syncMonitoringComponentFromStack(key, applyApplicationValueDefaults(component), config.Stack), true
}

func syncMonitoringComponentFromStack(key string, component ApplicationSpec, stack StackSpec) ApplicationSpec {
	component = cloneApplicationSpec(component)
	if component.Values == nil {
		component.Values = map[string]string{}
	}

	if image := monitoringImageValue(stack.Images, key); image != "" {
		component.Values["image"] = image
		component = setMonitoringComponentParameterDefault(component, "image", image)
	}
	if definition, ok := monitoringComponentDefinitionByKey(key); ok {
		if definition.StorageField != "" {
			if storage := monitoringStorageValue(stack.Storage, definition.StorageField); storage != "" {
				component.Values["storage_size"] = storage
				component = setMonitoringComponentParameterDefault(component, "storage_size", storage)
			}
		}
		if definition.ResourceKind != "" {
			resource := monitoringResourceValue(stack.Resources, definition.ResourceKind)
			component.Values["request_cpu"] = resource.RequestCPU
			component.Values["request_memory"] = resource.RequestMemory
			component.Values["limit_cpu"] = resource.LimitCPU
			component.Values["limit_memory"] = resource.LimitMemory
			component = setMonitoringComponentParameterDefault(component, "request_cpu", resource.RequestCPU)
			component = setMonitoringComponentParameterDefault(component, "request_memory", resource.RequestMemory)
			component = setMonitoringComponentParameterDefault(component, "limit_cpu", resource.LimitCPU)
			component = setMonitoringComponentParameterDefault(component, "limit_memory", resource.LimitMemory)
		}
	}
	if key == "redis_exporter" {
		component.Values["address"] = strings.TrimSpace(stack.RedisExporter.Address)
		component.Values["password_secret_name"] = strings.TrimSpace(stack.RedisExporter.PasswordSecretName)
		component.Values["password_secret_key"] = strings.TrimSpace(stack.RedisExporter.PasswordSecretKey)
		component.Values["skip_latency_histogram"] = boolString(stack.RedisExporter.SkipLatencyHistogram)
		component = setMonitoringComponentParameterDefault(component, "address", strings.TrimSpace(stack.RedisExporter.Address))
		component = setMonitoringComponentParameterDefault(component, "password_secret_name", strings.TrimSpace(stack.RedisExporter.PasswordSecretName))
		component = setMonitoringComponentParameterDefault(component, "password_secret_key", strings.TrimSpace(stack.RedisExporter.PasswordSecretKey))
		component = setMonitoringComponentParameterDefault(component, "skip_latency_histogram", boolString(stack.RedisExporter.SkipLatencyHistogram))
		component = setMonitoringComponentParameterType(component, "skip_latency_histogram", "bool-string")
	}
	return applyApplicationValueDefaults(component)
}

func monitoringComponentDefinitionByKey(key string) (monitoringComponentDefinition, bool) {
	for _, definition := range monitoringComponentDefinitions {
		if definition.Key == key {
			return definition, true
		}
	}
	return monitoringComponentDefinition{}, false
}

func setMonitoringComponentParameterDefault(component ApplicationSpec, key, value string) ApplicationSpec {
	for index := range component.Parameters {
		if strings.TrimSpace(component.Parameters[index].Key) != key {
			continue
		}
		component.Parameters[index].Default = value
		break
	}
	return component
}

func setMonitoringComponentParameterType(component ApplicationSpec, key, parameterType string) ApplicationSpec {
	for index := range component.Parameters {
		if strings.TrimSpace(component.Parameters[index].Key) != key {
			continue
		}
		component.Parameters[index].Type = parameterType
		break
	}
	return component
}

func syncMonitoringComponentManifestsToLegacyStack(stack *StackSpec) {
	if stack == nil {
		return
	}
	if stack.Manifests == nil {
		stack.Manifests = map[string]string{}
	}
	for _, definition := range monitoringComponentDefinitions {
		component, ok := stack.MonitoringComponents[definition.Key]
		if !ok {
			continue
		}
		manifest := strings.TrimSpace(component.Manifest)
		if manifest == "" {
			delete(stack.Manifests, definition.Key)
			continue
		}
		stack.Manifests[definition.Key] = manifest + "\n"
	}
}

func monitoringModuleEnabled(modules ModuleSpec, key string) bool {
	switch key {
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
	case "grafana":
		return modules.Grafana
	case "loki":
		return modules.Loki
	case "alloy":
		return modules.Alloy
	case "metrics_server":
		return modules.MetricsServer
	case "redis_exporter":
		return modules.RedisExporter
	default:
		return false
	}
}

func monitoringImageValue(images ImageSpec, key string) string {
	switch key {
	case "vmagent":
		return strings.TrimSpace(images.VMAgent)
	case "victoria_metrics":
		return strings.TrimSpace(images.VictoriaMetrics)
	case "vmalert":
		return strings.TrimSpace(images.VMAlert)
	case "alertmanager":
		return strings.TrimSpace(images.Alertmanager)
	case "kube_state_metrics":
		return strings.TrimSpace(images.KubeStateMetrics)
	case "node_exporter":
		return strings.TrimSpace(images.NodeExporter)
	case "grafana":
		return strings.TrimSpace(images.Grafana)
	case "loki":
		return strings.TrimSpace(images.Loki)
	case "alloy":
		return strings.TrimSpace(images.Alloy)
	case "metrics_server":
		return strings.TrimSpace(images.MetricsServer)
	case "redis_exporter":
		return strings.TrimSpace(images.RedisExporter)
	default:
		return ""
	}
}

func monitoringStorageValue(storage StorageSpec, field string) string {
	switch field {
	case "victoria_metrics_size":
		return strings.TrimSpace(storage.VictoriaMetricsSize)
	case "vmagent_queue_size":
		return strings.TrimSpace(storage.VMAgentQueueSize)
	case "alertmanager_size":
		return strings.TrimSpace(storage.AlertmanagerSize)
	case "loki_size":
		return strings.TrimSpace(storage.LokiSize)
	case "grafana_size":
		return strings.TrimSpace(storage.GrafanaSize)
	default:
		return ""
	}
}

func monitoringResourceValue(resources ComponentLimits, kind string) ResourceSpec {
	switch kind {
	case "vmagent":
		return resources.VMAgent
	case "victoria_metrics":
		return resources.VictoriaMetrics
	case "vmalert":
		return resources.VMAlert
	case "alertmanager":
		return resources.Alertmanager
	case "kube_state_metrics":
		return resources.KubeStateMetrics
	case "node_exporter":
		return resources.NodeExporter
	case "grafana":
		return resources.Grafana
	case "loki":
		return resources.Loki
	case "alloy":
		return resources.Alloy
	case "metrics_server":
		return resources.MetricsServer
	case "redis_exporter":
		return resources.RedisExporter
	default:
		return ResourceSpec{}
	}
}

func buildMonitoringComponentParameters(def monitoringComponentDefinition, stack StackSpec) []ApplicationParameter {
	image := monitoringImageValue(stack.Images, def.Key)
	parameters := []ApplicationParameter{
		parameterWithDefault("image", "镜像", "text", def.Name+" 镜像。", image, true),
	}
	if def.StorageField != "" {
		parameters = append(parameters, parameterWithDefault("storage_size", "数据卷容量", "text", "持久化卷容量。", monitoringStorageValue(stack.Storage, def.StorageField), true))
	}
	if def.ResourceKind != "" {
		resource := monitoringResourceValue(stack.Resources, def.ResourceKind)
		parameters = append(parameters,
			parameterWithDefault("request_cpu", "请求 CPU", "text", "容器 requests.cpu。", resource.RequestCPU, true),
			parameterWithDefault("request_memory", "请求内存", "text", "容器 requests.memory。", resource.RequestMemory, true),
			parameterWithDefault("limit_cpu", "限制 CPU", "text", "容器 limits.cpu。", resource.LimitCPU, true),
			parameterWithDefault("limit_memory", "限制内存", "text", "容器 limits.memory。", resource.LimitMemory, true),
		)
	}
	if def.Key == "redis_exporter" {
		parameters = append(parameters,
			parameterWithDefault("address", "Redis 地址", "text", "例如 redis://redis:6379。", strings.TrimSpace(stack.RedisExporter.Address), true),
			parameterWithDefault("password_secret_name", "密码 Secret 名称", "text", "留空表示不设置密码 Secret。", strings.TrimSpace(stack.RedisExporter.PasswordSecretName), false),
			parameterWithDefault("password_secret_key", "密码 Secret 键", "text", "Redis 密码所在的 Secret 键。", strings.TrimSpace(stack.RedisExporter.PasswordSecretKey), true),
			parameterWithDefault("skip_latency_histogram", "跳过延迟直方图", "bool-string", "是否关闭 Redis 延迟直方图采集。", boolString(stack.RedisExporter.SkipLatencyHistogram), true),
		)
	}
	return parameters
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
