package impl

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"
)

var immutableWorkloadFields = map[string][]string{
	"Deployment":            {"selector"},
	"DaemonSet":             {"selector"},
	"StatefulSet":           {"selector", "serviceName", "podManagementPolicy", "volumeClaimTemplates"},
	"PersistentVolumeClaim": nil,
}

// prepareWorkloadDocument keeps immutable fields from existing resources so
// older project manifests can be updated without requiring manual deletion.
func (c *KubernetesClient) prepareWorkloadDocument(ctx context.Context, path string, document resourceDocument) (resourceDocument, error) {
	fields, supported := immutableWorkloadFields[document.Kind]
	if !supported {
		return document, nil
	}

	request, err := c.newRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return document, err
	}
	var existing map[string]any
	if err := c.do(request, &existing); errors.Is(err, errKubernetesNotFound) {
		return document, nil
	} else if err != nil {
		return document, fmt.Errorf("读取已有 %s %s/%s 失败: %w", document.Kind, document.Namespace, document.Name, err)
	}

	var desired map[string]any
	if err := yaml.Unmarshal(document.Body, &desired); err != nil {
		return document, fmt.Errorf("解析待更新的 %s %s/%s 失败: %w", document.Kind, document.Namespace, document.Name, err)
	}
	existingSpec, ok := nestedObject(existing, "spec")
	if !ok {
		return document, nil
	}
	desiredSpec, ok := nestedObject(desired, "spec")
	if !ok {
		return document, nil
	}

	if document.Kind == "PersistentVolumeClaim" {
		// Component updates must not implicitly resize or rebind existing data.
		// Explicit storage expansion remains an operator-controlled operation.
		desired["spec"] = existingSpec
	} else {
		for _, field := range fields {
			if value, exists := existingSpec[field]; exists {
				desiredSpec[field] = value
			}
		}
		preserveSelectorLabels(desiredSpec, existingSpec)
	}

	body, err := yaml.Marshal(desired)
	if err != nil {
		return document, fmt.Errorf("生成兼容已有资源的 %s %s/%s 失败: %w", document.Kind, document.Namespace, document.Name, err)
	}
	document.Body = body
	return document, nil
}

func preserveSelectorLabels(desiredSpec, existingSpec map[string]any) {
	selector, ok := nestedObject(existingSpec, "selector")
	if !ok {
		return
	}
	template, ok := nestedObject(desiredSpec, "template")
	if !ok {
		return
	}
	metadata := ensureObject(template, "metadata")
	labels := ensureObject(metadata, "labels")

	existingLabels := map[string]any{}
	if existingTemplate, ok := nestedObject(existingSpec, "template"); ok {
		if existingMetadata, ok := nestedObject(existingTemplate, "metadata"); ok {
			if values, ok := nestedObject(existingMetadata, "labels"); ok {
				existingLabels = values
			}
		}
	}
	if matchLabels, ok := nestedObject(selector, "matchLabels"); ok {
		for key, value := range matchLabels {
			labels[key] = value
		}
	}
	for _, expression := range objectSlice(selector["matchExpressions"]) {
		key, _ := expression["key"].(string)
		operator, _ := expression["operator"].(string)
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if operator == "DoesNotExist" {
			delete(labels, key)
			continue
		}
		if value, exists := existingLabels[key]; exists {
			labels[key] = value
			continue
		}
		if operator == "Exists" {
			labels[key] = ""
		}
	}
}

func nestedObject(value map[string]any, key string) (map[string]any, bool) {
	nested, ok := value[key].(map[string]any)
	return nested, ok
}

func ensureObject(value map[string]any, key string) map[string]any {
	if nested, ok := nestedObject(value, key); ok {
		return nested
	}
	nested := map[string]any{}
	value[key] = nested
	return nested
}

func objectSlice(value any) []map[string]any {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if object, ok := item.(map[string]any); ok {
			result = append(result, object)
		}
	}
	return result
}
