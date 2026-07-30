package monitoring

import (
	"bytes"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates/stack.yaml.tmpl
var stackTemplate string

func renderStack(config Config) (string, error) {
	tmpl, err := template.New("monitoring-stack").Funcs(template.FuncMap{
		"q":     strconv.Quote,
		"image": resolveImage,
	}).Parse(stackTemplate)
	if err != nil {
		return "", fmt.Errorf("解析监控系统 YAML 模板失败: %w", err)
	}

	var rendered bytes.Buffer
	if err := tmpl.Execute(&rendered, config); err != nil {
		return "", fmt.Errorf("生成监控系统 YAML 失败: %w", err)
	}
	return strings.TrimSpace(rendered.String()) + "\n", nil
}

func resolveImage(registry, image string) string {
	registry = strings.TrimSuffix(strings.TrimSpace(registry), "/")
	image = strings.TrimPrefix(strings.TrimSpace(image), "/")
	if image == "" {
		return ""
	}
	firstPart := strings.SplitN(image, "/", 2)[0]
	if strings.Contains(image, "/") && (strings.Contains(firstPart, ".") || strings.Contains(firstPart, ":") || firstPart == "localhost") {
		return image
	}
	if registry == "" {
		return image
	}
	return registry + "/" + image
}
