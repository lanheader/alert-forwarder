package monitoring

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var parameterizeValuePattern = regexp.MustCompile(`^[A-Za-z0-9._:/@%+\-=]+$`)

type ParameterizeYAMLResult struct {
	Manifest   string                 `json:"manifest"`
	Parameters []ApplicationParameter `json:"parameters"`
	Values     map[string]string      `json:"values"`
}

func ParameterizeApplicationYAML(raw string) (ParameterizeYAMLResult, error) {
	manifest := normalizeYAML(raw)
	if strings.TrimSpace(manifest) == "" {
		return ParameterizeYAMLResult{}, fmt.Errorf("应用 YAML 不能为空")
	}

	keys := map[string]ApplicationParameter{}
	values := map[string]string{}
	outputDocs := make([]string, 0)
	decoder := yaml.NewDecoder(strings.NewReader(manifest))
	for index := 0; ; index++ {
		var node yaml.Node
		err := decoder.Decode(&node)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return ParameterizeYAMLResult{}, fmt.Errorf("解析第 %d 个 YAML 文档失败: %w", index+1, err)
		}
		if len(node.Content) == 0 {
			continue
		}
		parameterizeYAMLNode(node.Content[0], nil, keys, values)
		encoded, err := yaml.Marshal(node.Content[0])
		if err != nil {
			return ParameterizeYAMLResult{}, fmt.Errorf("格式化第 %d 个 YAML 文档失败: %w", index+1, err)
		}
		outputDocs = append(outputDocs, string(encoded))
	}
	if len(outputDocs) == 0 {
		return ParameterizeYAMLResult{}, fmt.Errorf("应用 YAML 中没有可识别文档")
	}

	parameters := make([]ApplicationParameter, 0, len(keys))
	for _, key := range sortedApplicationParameterKeys(keys) {
		parameters = append(parameters, keys[key])
	}
	return ParameterizeYAMLResult{
		Manifest:   strings.Join(outputDocs, "---\n"),
		Parameters: parameters,
		Values:     values,
	}, nil
}

func parameterizeYAMLNode(node *yaml.Node, path []string, keys map[string]ApplicationParameter, values map[string]string) {
	if node == nil {
		return
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			parameterizeYAMLNode(child, path, keys, values)
		}
	case yaml.MappingNode:
		itemName := ""
		for index := 0; index+1 < len(node.Content); index += 2 {
			if strings.TrimSpace(node.Content[index].Value) == "name" {
				itemName = strings.TrimSpace(node.Content[index+1].Value)
				break
			}
		}
		for index := 0; index+1 < len(node.Content); index += 2 {
			keyNode := node.Content[index]
			valueNode := node.Content[index+1]
			key := strings.TrimSpace(keyNode.Value)
			nextPath := append(path, key)
			if key == "value" && itemName != "" {
				nextPath = append(path, itemName)
			}
			parameterizeYAMLNode(valueNode, nextPath, keys, values)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			parameterizeYAMLNode(child, path, keys, values)
		}
	case yaml.ScalarNode:
		parameterizeScalarNode(node, path, keys, values)
	}
}

func parameterizeScalarNode(node *yaml.Node, path []string, keys map[string]ApplicationParameter, values map[string]string) {
	if node == nil || len(path) == 0 {
		return
	}
	value := strings.TrimSpace(node.Value)
	if value == "" || strings.Contains(value, "{{APP_PARAM:") {
		return
	}
	key, parameter, ok := suggestApplicationParameter(path, value)
	if !ok || key == "" {
		return
	}
	if _, exists := keys[key]; !exists {
		keys[key] = parameter
	}
	if _, exists := values[key]; !exists {
		values[key] = value
	}
	node.Value = "{{APP_PARAM:" + key + "}}"
	node.Tag = "!!str"
	node.Style = 0
}

func suggestApplicationParameter(path []string, value string) (string, ApplicationParameter, bool) {
	joined := strings.ToLower(strings.Join(path, "."))
	leaf := strings.ToLower(path[len(path)-1])
	if shouldSkipParameterPath(joined, leaf) {
		return "", ApplicationParameter{}, false
	}

	type spec struct {
		key         string
		label       string
		kind        string
		description string
		required    bool
	}

	var match *spec
	switch {
	case leaf == "image":
		match = &spec{"image", "镜像", "text", "容器镜像地址。", true}
	case strings.Contains(joined, "imagepullpolicy"):
		match = &spec{"image_pull_policy", "拉取策略", "text", "镜像拉取策略。", false}
	case strings.Contains(joined, "storageclassname"):
		match = &spec{"storage_class", "StorageClass", "text", "存储类名称。", false}
	case leaf == "storage":
		match = &spec{"storage_size", "数据卷容量", "text", "持久化卷容量。", true}
	case strings.Contains(joined, "nodeport"):
		match = &spec{normalizeImportedKey(path, "node_port"), buildImportedLabel(path, "NodePort"), "text", "NodePort 端口。", false}
	case strings.Contains(joined, "port") && isNumericLike(value):
		match = &spec{normalizeImportedKey(path, "port"), buildImportedLabel(path, "端口"), "text", "服务或容器端口。", false}
	case strings.Contains(joined, "replicas") && isNumericLike(value):
		match = &spec{"replicas", "副本数", "number", "副本数。", true}
	case looksLikePasswordKey(joined):
		match = &spec{semanticParameterKey(path, "password"), buildImportedLabel(path, "密码"), "password", "敏感信息，建议按项目环境单独维护。", true}
	case looksLikeUserKey(joined):
		match = &spec{semanticParameterKey(path, "user"), buildImportedLabel(path, "用户名"), "text", "账号或用户名。", true}
	case looksLikeHostKey(joined, value):
		match = &spec{semanticParameterKey(path, "host"), buildImportedLabel(path, "地址"), "text", "主机名、域名或 IP 地址。", true}
	case looksLikeURLValue(value):
		match = &spec{semanticParameterKey(path, "url"), buildImportedLabel(path, "地址"), "text", "URL 地址。", true}
	case looksLikeJDBCValue(value):
		match = &spec{semanticParameterKey(path, "jdbc_url"), buildImportedLabel(path, "JDBC 地址"), "text", "数据库 JDBC 连接串。", true}
	case looksLikeDatabaseKey(joined):
		match = &spec{semanticParameterKey(path, "db_name"), buildImportedLabel(path, "数据库名称"), "text", "数据库名称。", true}
	case looksLikeSecretKey(joined):
		match = &spec{semanticParameterKey(path, "secret_name"), buildImportedLabel(path, "Secret 名称"), "text", "Secret 或 Secret key 名称。", false}
	case parameterizeValuePattern.MatchString(value) && len(value) >= 4:
		match = &spec{normalizeImportedKey(path, leaf), buildImportedLabel(path, path[len(path)-1]), "text", "从导入 YAML 自动识别的可配置字段。", false}
	default:
		return "", ApplicationParameter{}, false
	}

	parameter := parameter(match.key, match.label, match.kind, match.description, match.required)
	parameter.Default = value
	return match.key, parameter, true
}

func shouldSkipParameterPath(joined, leaf string) bool {
	switch leaf {
	case "apiversion", "kind":
		return true
	}
	if strings.HasPrefix(joined, "metadata.") {
		return true
	}
	if strings.Contains(joined, "matchlabels") || strings.Contains(joined, "labels") {
		return true
	}
	if strings.HasSuffix(joined, ".name") || leaf == "name" {
		return true
	}
	return false
}

func normalizeImportedKey(path []string, fallback string) string {
	parts := make([]string, 0, len(path))
	for _, item := range path {
		item = strings.TrimSpace(strings.ToLower(item))
		item = identifierPattern.ReplaceAllString(item, "_")
		item = strings.Trim(item, "_")
		if item != "" {
			parts = append(parts, item)
		}
	}
	if len(parts) == 0 {
		fallback = identifierPattern.ReplaceAllString(strings.TrimSpace(strings.ToLower(fallback)), "_")
		fallback = strings.Trim(fallback, "_")
		if fallback == "" {
			fallback = "value"
		}
		return fallback
	}
	if len(parts) > 4 {
		parts = parts[len(parts)-4:]
	}
	return strings.Join(parts, "_")
}

func semanticParameterKey(path []string, fallback string) string {
	if len(path) > 0 {
		leaf := strings.TrimSpace(strings.ToLower(path[len(path)-1]))
		leaf = identifierPattern.ReplaceAllString(leaf, "_")
		leaf = strings.Trim(leaf, "_")
		if leaf != "" && leaf != "value" && leaf != "name" {
			return leaf
		}
	}
	return normalizeImportedKey(path, fallback)
}

func buildImportedLabel(path []string, fallback string) string {
	items := make([]string, 0, len(path))
	for _, item := range path {
		item = strings.TrimSpace(item)
		if item != "" {
			items = append(items, item)
		}
	}
	if len(items) == 0 {
		return fallback
	}
	return strings.Join(items, " / ")
}

func sortedApplicationParameterKeys(values map[string]ApplicationParameter) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func isNumericLike(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func looksLikePasswordKey(joined string) bool {
	return strings.Contains(joined, "password") || strings.Contains(joined, "passwd") || strings.Contains(joined, "psw")
}

func looksLikeUserKey(joined string) bool {
	return strings.Contains(joined, "username") || strings.Contains(joined, "user") || strings.Contains(joined, "usr")
}

func looksLikeHostKey(joined, value string) bool {
	if strings.Contains(joined, "host") || strings.Contains(joined, "address") || strings.Contains(joined, "server") || strings.Contains(joined, "ip") {
		return true
	}
	return strings.Contains(value, ".") && !strings.Contains(value, "/") && !strings.Contains(value, " ")
}

func looksLikeURLValue(value string) bool {
	return strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")
}

func looksLikeJDBCValue(value string) bool {
	return strings.HasPrefix(strings.ToLower(value), "jdbc:")
}

func looksLikeDatabaseKey(joined string) bool {
	return strings.Contains(joined, "dbname") || strings.Contains(joined, "db_name") || strings.Contains(joined, "database")
}

func looksLikeSecretKey(joined string) bool {
	return strings.Contains(joined, "secret") || strings.Contains(joined, "token") || strings.Contains(joined, "keyref")
}
