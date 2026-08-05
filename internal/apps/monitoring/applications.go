package monitoring

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var applicationParameterPattern = regexp.MustCompile(`\{\{APP_PARAM:([A-Za-z0-9_.-]+)\}\}`)

// applicationManifestDocuments resolves application parameters and adds the
// configured target namespace to namespaced resources that omitted it.
func applicationManifestDocuments(config Config, app ApplicationSpec) (string, []resourceDocument, error) {
	app = applySharedApplicationValues(config, app)
	app = enrichComputedApplicationValues(config, app)
	manifest, err := resolveApplicationParameters(app)
	if err != nil {
		return "", nil, err
	}
	normalized, err := normalizeApplicationYAML(manifest, applicationTargetNamespace(config, app))
	if err != nil {
		return "", nil, err
	}
	documents, err := parseResourceDocuments(normalized)
	if err != nil {
		return "", nil, err
	}
	return joinResourceDocuments(documents), documents, nil
}

func monitoringComponentManifestDocuments(config Config, key, manifest string) (string, []resourceDocument, error) {
	component, ok := monitoringComponentSpec(config, key)
	if !ok {
		return "", nil, fmt.Errorf("不支持的监控组件 %q", key)
	}
	component.Manifest = strings.TrimSpace(manifest)
	if component.Manifest == "" {
		return "", nil, fmt.Errorf("监控组件 %s 的安装清单不能为空", component.Name)
	}
	component = applySharedApplicationValues(config, component)
	component = applyApplicationValueDefaults(component)
	resolved, err := resolveApplicationParameters(component)
	if err != nil {
		return "", nil, err
	}
	normalized, err := normalizeManagedApplicationManifestYAML(resolved, config.Stack.Namespace, key)
	if err != nil {
		return "", nil, err
	}
	documents, err := parseResourceDocuments(normalized)
	if err != nil {
		return "", nil, err
	}
	return joinResourceDocuments(documents), documents, nil
}

func parameterizeMonitoringComponentManifest(config Config, key, manifest string) (string, error) {
	component, ok := monitoringComponentSpec(config, key)
	if !ok {
		return "", fmt.Errorf("不支持的监控组件 %q", key)
	}
	component = applySharedApplicationValues(config, component)
	component = applyApplicationValueDefaults(component)
	parameterValues := monitoringComponentParameterValues(config, component)
	if len(parameterValues) == 0 {
		return normalizeYAML(manifest), nil
	}

	decoder := yaml.NewDecoder(strings.NewReader(manifest))
	outputDocs := make([]string, 0)
	for index := 0; ; index++ {
		var node yaml.Node
		err := decoder.Decode(&node)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return "", fmt.Errorf("解析第 %d 个监控组件 YAML 文档失败: %w", index+1, err)
		}
		if len(node.Content) == 0 {
			continue
		}
		parameterizeMonitoringComponentNode(node.Content[0], nil, "", parameterValues)
		encoded, err := yaml.Marshal(node.Content[0])
		if err != nil {
			return "", fmt.Errorf("格式化第 %d 个监控组件 YAML 文档失败: %w", index+1, err)
		}
		outputDocs = append(outputDocs, string(encoded))
	}
	if len(outputDocs) == 0 {
		return "", fmt.Errorf("监控组件 YAML 中没有可识别文档")
	}
	return strings.Join(outputDocs, "---\n"), nil
}

func monitoringComponentParameterValues(config Config, component ApplicationSpec) map[string]string {
	component = applyApplicationValueDefaults(component)
	values := make(map[string]string, len(component.Parameters)+4)
	for _, parameter := range component.Parameters {
		key := strings.TrimSpace(parameter.Key)
		if key == "" {
			continue
		}
		value := strings.TrimSpace(component.Values[key])
		if value == "" {
			value = strings.TrimSpace(parameter.Default)
		}
		if value != "" {
			values[key] = value
		}
	}
	values["service_type"] = firstNonEmpty(strings.TrimSpace(config.Stack.ServiceType), strings.TrimSpace(component.Values["service_type"]))
	values["storage_class"] = firstNonEmpty(strings.TrimSpace(config.Stack.StorageClass), strings.TrimSpace(component.Values["storage_class"]))
	values["image_pull_secret"] = firstNonEmpty(strings.TrimSpace(config.Stack.ImagePullSecret), strings.TrimSpace(component.Values["image_pull_secret"]))
	values["namespace"] = firstNonEmpty(strings.TrimSpace(config.Stack.Namespace), strings.TrimSpace(component.Values["namespace"]))
	for key, value := range values {
		if strings.TrimSpace(value) == "" {
			delete(values, key)
		}
	}
	return values
}

func parameterizeMonitoringComponentNode(node *yaml.Node, path []string, itemName string, values map[string]string) {
	if node == nil {
		return
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			parameterizeMonitoringComponentNode(child, path, itemName, values)
		}
	case yaml.MappingNode:
		localName := itemName
		for index := 0; index+1 < len(node.Content); index += 2 {
			if strings.TrimSpace(node.Content[index].Value) == "name" {
				localName = strings.TrimSpace(node.Content[index+1].Value)
				break
			}
		}
		for index := 0; index+1 < len(node.Content); index += 2 {
			keyNode := node.Content[index]
			valueNode := node.Content[index+1]
			key := strings.TrimSpace(keyNode.Value)
			nextPath := append(path, key)
			if key == "value" && strings.TrimSpace(localName) != "" {
				nextPath = append(path, strings.TrimSpace(localName))
			}
			parameterizeMonitoringComponentNode(valueNode, nextPath, localName, values)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			parameterizeMonitoringComponentNode(child, path, itemName, values)
		}
	case yaml.ScalarNode:
		key := monitoringComponentParameterKey(path, itemName)
		if key == "" {
			return
		}
		value := strings.TrimSpace(values[key])
		if value == "" || strings.TrimSpace(node.Value) != value {
			return
		}
		node.Value = "{{APP_PARAM:" + key + "}}"
		node.Tag = "!!str"
		node.Style = 0
	}
}

func monitoringComponentParameterKey(path []string, itemName string) string {
	if len(path) == 0 {
		return ""
	}
	joined := strings.ToLower(strings.Join(path, "."))
	leaf := strings.ToLower(strings.TrimSpace(path[len(path)-1]))
	itemName = strings.ToUpper(strings.TrimSpace(itemName))

	switch {
	case leaf == "image":
		return "image"
	case leaf == "redis_addr":
		return "address"
	case leaf == "skip_latency_histogram":
		return "skip_latency_histogram"
	case strings.HasSuffix(joined, "resources.requests.cpu"):
		return "request_cpu"
	case strings.HasSuffix(joined, "resources.requests.memory"):
		return "request_memory"
	case strings.HasSuffix(joined, "resources.limits.cpu"):
		return "limit_cpu"
	case strings.HasSuffix(joined, "resources.limits.memory"):
		return "limit_memory"
	case strings.HasSuffix(joined, "resources.requests.storage"):
		return "storage_size"
	case leaf == "type" && strings.Contains(joined, "spec.type"):
		return "service_type"
	case strings.HasSuffix(joined, "storageclassname"):
		return "storage_class"
	case strings.HasSuffix(joined, "imagepullsecrets.name"):
		return "image_pull_secret"
	case strings.HasSuffix(joined, "secretkeyref.name"):
		return "password_secret_name"
	case strings.HasSuffix(joined, "secretkeyref.key"):
		return "password_secret_key"
	default:
		return ""
	}
}

func resolveApplicationParameters(app ApplicationSpec) (string, error) {
	manifest := strings.TrimSpace(app.Manifest)
	if manifest == "" {
		return "", fmt.Errorf("应用 %s 的安装清单不能为空", app.Name)
	}
	app = applyApplicationValueDefaults(app)
	values := app.Values
	parameters := make(map[string]ApplicationParameter, len(app.Parameters))
	for _, parameter := range app.Parameters {
		parameters[parameter.Key] = parameter
	}

	// 先替换像 storage_class_block 这类辅助拼接值，再按 YAML 语义处理普通标量参数。
	manifest = applicationParameterPattern.ReplaceAllStringFunc(manifest, func(token string) string {
		matches := applicationParameterPattern.FindStringSubmatch(token)
		if len(matches) != 2 {
			return token
		}
		key := matches[1]
		if _, defined := parameters[key]; defined {
			return token
		}
		if value, ok := values[key]; ok {
			return value
		}
		return token
	})

	decoder := yaml.NewDecoder(strings.NewReader(manifest))
	documents := make([]string, 0)
	var resolveErr error
	for index := 0; ; index++ {
		var node yaml.Node
		err := decoder.Decode(&node)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return "", fmt.Errorf("解析应用 %s 的参数化 YAML 失败: %w", app.Name, err)
		}
		if len(node.Content) == 0 {
			continue
		}
		resolveApplicationParameterNode(node.Content[0], app, parameters, values, &resolveErr)
		if resolveErr != nil {
			return "", resolveErr
		}
		encoded, err := yaml.Marshal(node.Content[0])
		if err != nil {
			return "", fmt.Errorf("格式化应用 %s 的参数化 YAML 失败: %w", app.Name, err)
		}
		documents = append(documents, string(encoded))
	}
	resolved := strings.Join(documents, "---\n")
	if applicationParameterPattern.MatchString(resolved) {
		return "", fmt.Errorf("应用 %s 的安装清单仍包含未替换的参数", app.Name)
	}
	return resolved, nil
}

func applySharedApplicationValues(config Config, app ApplicationSpec) ApplicationSpec {
	app = applyApplicationValueDefaults(app)
	if app.Values == nil {
		app.Values = map[string]string{}
	}
	parameterDefaults := make(map[string]string, len(app.Parameters))
	for _, parameter := range app.Parameters {
		key := strings.TrimSpace(parameter.Key)
		if key == "" {
			continue
		}
		parameterDefaults[key] = strings.TrimSpace(parameter.Default)
	}

	environment := activeCommonEnvironment(config.Stack.Common)
	database := environment.Database
	applyIfDefault := func(key, value string) {
		if strings.TrimSpace(value) == "" {
			return
		}
		current := strings.TrimSpace(app.Values[key])
		if current != "" && current != parameterDefaults[key] {
			return
		}
		app.Values[key] = value
	}

	applyIfDefault("db_host", database.Host)
	applyIfDefault("db_port", database.Port)
	applyIfDefault("db_user", database.User)
	applyIfDefault("db_password", database.Password)
	applyIfDefault("service_type", environment.ServiceType)
	applyIfDefault("storage_class", environment.StorageClass)
	applyIfDefault("control_plane_url", environment.ControlPlaneURL)
	applyIfDefault("image_registry", environment.ImageRegistry)
	applyIfDefault("image_pull_secret", environment.ImagePullSecret)
	applyIfDefault("namespace", environment.Namespace)
	applyIfDefault("environment_key", environment.Key)
	applyIfDefault("environment_name", environment.Name)
	if strings.TrimSpace(app.Key) != "" {
		scope := strings.TrimSpace(environment.Key)
		if scope == "" {
			scope = strings.TrimSpace(environment.Name)
		}
		scope = strings.TrimSpace(scope)
		if scope != "" {
			applyIfDefault("route_scope", scope+"-"+app.Key)
		} else {
			applyIfDefault("route_scope", app.Key)
		}
	}

	for _, parameter := range app.Parameters {
		key := strings.TrimSpace(parameter.Key)
		if key == "" || (key != "image" && !strings.HasSuffix(key, "_image")) {
			continue
		}
		current := strings.TrimSpace(app.Values[key])
		if current == "" {
			current = parameterDefaults[key]
		}
		if current == "" {
			continue
		}
		app.Values[key] = resolveImage(environment.ImageRegistry, current)
	}

	switch app.Key {
	case "nacos":
		applyIfDefault("db_name", database.NacosDBName)
	case "xxljob":
		applyIfDefault("db_name", database.XXLJobDBName)
	case "apollo":
		applyIfDefault("config_db_name", database.ApolloConfigDBName)
		applyIfDefault("portal_db_name", database.ApolloPortalDBName)
	}
	return app
}

func activeCommonEnvironment(common CommonConfigSpec) CommonEnvironmentSpec {
	selected := strings.TrimSpace(common.SelectedEnvironment)
	for _, item := range common.Environments {
		if strings.TrimSpace(item.Key) == selected {
			return item
		}
	}
	if len(common.Environments) > 0 {
		return common.Environments[0]
	}
	return CommonEnvironmentSpec{
		Namespace: common.DefaultNamespace,
		Database:  common.Database,
	}
}

func applicationTargetNamespace(config Config, app ApplicationSpec) string {
	if app.Values != nil {
		if namespace := strings.TrimSpace(app.Values["namespace"]); namespace != "" {
			return namespace
		}
	}
	if environment := activeCommonEnvironment(config.Stack.Common); strings.TrimSpace(environment.Namespace) != "" {
		return strings.TrimSpace(environment.Namespace)
	}
	if namespace := strings.TrimSpace(config.Stack.Common.DefaultNamespace); namespace != "" {
		return namespace
	}
	if namespace := strings.TrimSpace(config.Stack.Namespace); namespace != "" {
		return namespace
	}
	return "default"
}

func enrichComputedApplicationValues(config Config, app ApplicationSpec) ApplicationSpec {
	app = applyApplicationValueDefaults(app)
	if app.Key == "nacos" {
		replicas := parseInt(strings.TrimSpace(app.Values["replicas"]), 3)
		if replicas <= 0 {
			replicas = 1
		}
		namespace := applicationTargetNamespace(config, app)
		app.Values["nacos_servers_generated"] = buildNacosServers(namespace, replicas)
	}
	if app.Key == "storm" {
		replicas := parseInt(strings.TrimSpace(app.Values["nimbus_replicas"]), 3)
		if replicas <= 0 {
			replicas = 1
		}
		app.Values["storm_nimbus_seeds_generated"] = buildStormNimbusSeeds(replicas)
		app.Values["storm_drpc_servers_generated"] = buildStormDrpcServers(replicas)
	}
	if app.Key == "zookeeper" {
		replicas := parseInt(strings.TrimSpace(app.Values["replicas"]), 3)
		if replicas <= 0 {
			replicas = 1
		}
		namespace := applicationTargetNamespace(config, app)
		app.Values["zookeeper_servers_generated"] = buildZookeeperServers(namespace, replicas)
		app.Values["heap_mb_generated"] = buildZookeeperHeapMB(app.Values["heap"])
	}
	if app.Key == "zkui" || app.Key == "storm" {
		namespace := resolveZookeeperDependencyNamespace(config)
		endpoints := buildDefaultZookeeperClientEndpoints(namespace)
		currentAddress := strings.TrimSpace(app.Values["zookeeper_address"])
		if shouldUseGeneratedZookeeperAddress(currentAddress) {
			app.Values["zookeeper_address"] = strings.Join(endpoints, ",")
			currentAddress = app.Values["zookeeper_address"]
		}
		if app.Key == "storm" {
			resolvedEndpoints := parseZookeeperClientEndpoints(currentAddress)
			if len(resolvedEndpoints) == 0 {
				resolvedEndpoints = endpoints
			}
			app.Values["storm_zookeeper_servers_generated"] = buildStormZookeeperServers(resolvedEndpoints)
		}
	}
	return app
}

func buildNacosServers(namespace string, replicas int) string {
	if replicas <= 0 {
		replicas = 1
	}
	items := make([]string, 0, replicas)
	for index := 0; index < replicas; index++ {
		items = append(items, fmt.Sprintf("nacos-%d.nacos-headless.%s.svc.cluster.local:8848", index, namespace))
	}
	return strings.Join(items, " ")
}

func buildStormNimbusSeeds(replicas int) string {
	if replicas <= 0 {
		replicas = 1
	}
	items := make([]string, 0, replicas)
	for index := 0; index < replicas; index++ {
		items = append(items, fmt.Sprintf(`      - "storm-nimbus-%d.storm-nimbus-headless"`, index))
	}
	return strings.Join(items, "\n")
}

func buildStormDrpcServers(replicas int) string {
	if replicas <= 0 {
		replicas = 1
	}
	return fmt.Sprintf(`storm-nimbus-%d.storm-nimbus-headless`, 0)
}

func buildZookeeperServers(namespace string, replicas int) string {
	if replicas <= 0 {
		replicas = 1
	}
	items := make([]string, 0, replicas)
	for index := 0; index < replicas; index++ {
		items = append(items, fmt.Sprintf("server.%d=zookeeper-%d.zookeeper-headless.%s.svc.cluster.local:2888:3888;2181", index+1, index, namespace))
	}
	return strings.Join(items, " ")
}

func buildZookeeperHeapMB(value string) string {
	trimmed := strings.TrimSpace(strings.ToUpper(value))
	if trimmed == "" {
		return "300"
	}
	if strings.HasSuffix(trimmed, "MI") {
		trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "MI"))
	}
	if strings.HasSuffix(trimmed, "M") {
		trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "M"))
	}
	if isNumericLike(trimmed) {
		return trimmed
	}
	return "300"
}

func resolveZookeeperDependencyNamespace(config Config) string {
	application, ok := config.Stack.Applications["zookeeper"]
	if !ok {
		return firstNonEmpty(strings.TrimSpace(config.Stack.Namespace), "default")
	}
	namespace := applicationTargetNamespace(config, application)
	return namespace
}

func buildDefaultZookeeperClientEndpoints(namespace string) []string {
	items := make([]string, 0, 3)
	for index := 0; index < 3; index++ {
		items = append(items, fmt.Sprintf("zookeeper-%d.zookeeper-headless.%s.svc.cluster.local:2181", index, namespace))
	}
	return items
}

func shouldUseGeneratedZookeeperAddress(value string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(value))
	switch trimmed {
	case "", "zookeeper:2181", "zookeeper-headless:2181":
		return true
	default:
		return false
	}
}

func parseZookeeperClientEndpoints(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		result = append(result, field)
	}
	return result
}

func buildStormZookeeperServers(endpoints []string) string {
	if len(endpoints) == 0 {
		return `      - "zookeeper:2181"`
	}
	items := make([]string, 0, len(endpoints))
	for _, endpoint := range endpoints {
		items = append(items, fmt.Sprintf(`      - "%s"`, stripZookeeperClientPort(strings.TrimSpace(endpoint))))
	}
	return strings.Join(items, "\n")
}

func stripZookeeperClientPort(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	lastColon := strings.LastIndex(value, ":")
	if lastColon <= 0 || lastColon == len(value)-1 {
		return value
	}
	port := value[lastColon+1:]
	for _, r := range port {
		if r < '0' || r > '9' {
			return value
		}
	}
	return strings.TrimSpace(value[:lastColon])
}

func resolveApplicationParameterNode(node *yaml.Node, app ApplicationSpec, parameters map[string]ApplicationParameter, values map[string]string, resolveErr *error) {
	if node == nil || resolveErr == nil || *resolveErr != nil {
		return
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			resolveApplicationParameterNode(child, app, parameters, values, resolveErr)
		}
	case yaml.MappingNode, yaml.SequenceNode:
		for _, child := range node.Content {
			resolveApplicationParameterNode(child, app, parameters, values, resolveErr)
		}
	case yaml.ScalarNode:
		originalValue := strings.TrimSpace(node.Value)
		hadPlaceholder := applicationParameterPattern.MatchString(originalValue)
		node.Value = applicationParameterPattern.ReplaceAllStringFunc(node.Value, func(token string) string {
			matches := applicationParameterPattern.FindStringSubmatch(token)
			if len(matches) != 2 {
				return token
			}
			key := matches[1]
			parameter, defined := parameters[key]
			if !defined {
				*resolveErr = fmt.Errorf("应用 %s 使用了未定义的参数 %q", app.Name, key)
				return token
			}
			value := strings.TrimSpace(values[key])
			if value == "" {
				value = strings.TrimSpace(parameter.Default)
			}
			if parameter.Required && value == "" {
				*resolveErr = fmt.Errorf("应用 %s 的参数 %q 不能为空", app.Name, parameter.Label)
				return token
			}
			return value
		})
		if *resolveErr != nil {
			return
		}
		if parameterKey, exact := exactApplicationParameterKey(originalValue); exact {
			if parameter, ok := parameters[parameterKey]; ok {
				resolved := strings.TrimSpace(node.Value)
				switch strings.ToLower(strings.TrimSpace(parameter.Type)) {
				case "number":
					resolved = trimWrappingQuotes(resolved)
					if !isNumericLike(resolved) {
						*resolveErr = fmt.Errorf("应用 %s 的参数 %q 需要数字值", app.Name, parameter.Label)
						return
					}
					node.Value = resolved
					node.Tag = "!!int"
					node.Style = 0
				case "bool", "boolean":
					resolved = trimWrappingQuotes(resolved)
					if resolved != "true" && resolved != "false" {
						*resolveErr = fmt.Errorf("应用 %s 的参数 %q 需要 true 或 false", app.Name, parameter.Label)
						return
					}
					node.Value = resolved
					node.Tag = "!!bool"
					node.Style = 0
				case "bool-string", "boolean-string":
					resolved = trimWrappingQuotes(resolved)
					if resolved != "true" && resolved != "false" {
						*resolveErr = fmt.Errorf("应用 %s 的参数 %q 需要 true 或 false", app.Name, parameter.Label)
						return
					}
					node.Value = resolved
					node.Tag = "!!str"
					node.Style = yaml.DoubleQuotedStyle
				default:
					node.Tag = "!!str"
				}
			}
		} else if strings.Contains(node.Value, "{{APP_PARAM:") {
			*resolveErr = fmt.Errorf("应用 %s 的安装清单仍包含未替换的参数", app.Name)
		} else if hadPlaceholder {
			node.Tag = "!!str"
		}
	}
}

func exactApplicationParameterKey(value string) (string, bool) {
	matches := applicationParameterPattern.FindStringSubmatch(strings.TrimSpace(value))
	if len(matches) != 2 || matches[0] != strings.TrimSpace(value) {
		return "", false
	}
	return matches[1], true
}

func trimWrappingQuotes(value string) string {
	if len(value) >= 2 {
		if (strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"")) ||
			(strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'")) {
			return strings.TrimSpace(value[1 : len(value)-1])
		}
	}
	return value
}

func normalizeApplicationYAML(value, namespace string) (string, error) {
	decoder := yaml.NewDecoder(strings.NewReader(value))
	var documents []string
	for index := 0; ; index++ {
		var node yaml.Node
		err := decoder.Decode(&node)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return "", fmt.Errorf("解析第 %d 个应用 YAML 文档失败: %w", index+1, err)
		}
		if len(node.Content) == 0 || node.Content[0] == nil {
			continue
		}
		document := node.Content[0]
		apiVersion := yamlMappingValue(document, "apiVersion")
		kind := yamlMappingValue(document, "kind")
		mapping, ok := allowedResourceMappings[apiVersion+"/"+kind]
		if !ok {
			return "", fmt.Errorf("应用 YAML 包含不允许的平台资源类型 %s/%s", apiVersion, kind)
		}
		metadata := yamlMappingNode(document, "metadata")
		if metadata == nil {
			return "", fmt.Errorf("第 %d 个应用 YAML 文档缺少 metadata", index+1)
		}
		if mapping.Namespaced {
			if strings.TrimSpace(yamlMappingValue(metadata, "namespace")) == "" {
				yamlSetMappingValue(metadata, "namespace", namespace)
			}
		} else if kind == "Namespace" {
			return "", fmt.Errorf("应用清单不能管理 Namespace，请在应用商店的部署范围中选择命名空间")
		}
		encoded, err := yaml.Marshal(document)
		if err != nil {
			return "", fmt.Errorf("格式化第 %d 个应用 YAML 文档失败: %w", index+1, err)
		}
		documents = append(documents, string(encoded))
	}
	if len(documents) == 0 {
		return "", fmt.Errorf("应用 YAML 中没有可部署资源")
	}
	return strings.Join(documents, "---\n"), nil
}

func normalizeManagedApplicationManifestYAML(value, namespace, application string) (string, error) {
	decoder := yaml.NewDecoder(strings.NewReader(value))
	var documents []string
	for index := 0; ; index++ {
		var node yaml.Node
		err := decoder.Decode(&node)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return "", fmt.Errorf("解析第 %d 个应用 YAML 文档失败: %w", index+1, err)
		}
		if len(node.Content) == 0 || node.Content[0] == nil {
			continue
		}
		document := node.Content[0]
		apiVersion := yamlMappingValue(document, "apiVersion")
		kind := yamlMappingValue(document, "kind")
		mapping, ok := allowedResourceMappings[apiVersion+"/"+kind]
		if !ok {
			return "", fmt.Errorf("应用 YAML 包含不允许的平台资源类型 %s/%s", apiVersion, kind)
		}
		metadata := yamlMappingNode(document, "metadata")
		if metadata == nil {
			return "", fmt.Errorf("第 %d 个应用 YAML 文档缺少 metadata", index+1)
		}
		name := strings.TrimSpace(yamlMappingValue(metadata, "name"))
		currentNamespace := strings.TrimSpace(yamlMappingValue(metadata, "namespace"))
		if mapping.Namespaced {
			resource := resourceDocument{APIVersion: apiVersion, Kind: kind, Namespace: currentNamespace, Name: name}
			if !isMetricsServerSystemBinding(application, resource) {
				yamlSetMappingValue(metadata, "namespace", namespace)
			}
		} else if kind == "Namespace" {
			return "", fmt.Errorf("应用清单不能管理 Namespace，请在应用商店的部署范围中选择命名空间")
		}
		encoded, err := yaml.Marshal(document)
		if err != nil {
			return "", fmt.Errorf("格式化第 %d 个应用 YAML 文档失败: %w", index+1, err)
		}
		documents = append(documents, string(encoded))
	}
	if len(documents) == 0 {
		return "", fmt.Errorf("应用 YAML 中没有可部署资源")
	}
	return strings.Join(documents, "---\n"), nil
}

func yamlMappingNode(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index < len(node.Content)-1; index += 2 {
		if strings.TrimSpace(node.Content[index].Value) == key {
			return node.Content[index+1]
		}
	}
	return nil
}

func yamlMappingValue(node *yaml.Node, key string) string {
	if valueNode := yamlMappingNode(node, key); valueNode != nil {
		return strings.TrimSpace(valueNode.Value)
	}
	return ""
}

func yamlSetMappingValue(node *yaml.Node, key, value string) {
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}
	for index := 0; index < len(node.Content)-1; index += 2 {
		if strings.TrimSpace(node.Content[index].Value) == key {
			node.Content[index+1].Kind = yaml.ScalarNode
			node.Content[index+1].Tag = "!!str"
			node.Content[index+1].Value = value
			return
		}
	}
	node.Content = append(node.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
}
