package impl

import (
	"errors"
	"io"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

var nodeSubresourcesRequiringGetOnly = []string{"nodes/metrics", "nodes/stats"}

func migrateManagedStackRBACConfig(config Config) (Config, bool, error) {
	changed := false
	for _, key := range []string{"vmagent", "metrics_server"} {
		if component, ok := config.Stack.MonitoringComponents[key]; ok && strings.TrimSpace(component.Manifest) != "" {
			manifest, migrated, err := migrateLegacyNodeSubresourceRBACRules(component.Manifest)
			if err != nil {
				return Config{}, false, err
			}
			if migrated {
				component.Manifest = manifest
				config.Stack.MonitoringComponents[key] = component
				changed = true
			}
		}

		if manifest := strings.TrimSpace(config.Stack.Manifests[key]); manifest != "" {
			migratedManifest, migrated, err := migrateLegacyNodeSubresourceRBACRules(manifest)
			if err != nil {
				return Config{}, false, err
			}
			if migrated {
				config.Stack.Manifests[key] = migratedManifest
				changed = true
			}
		}
	}
	return config, changed, nil
}

func stackYAMLHasLegacyNodeSubresourceRBAC(value string) bool {
	_, changed, err := migrateLegacyNodeSubresourceRBACRules(value)
	return err == nil && changed
}

func migrateLegacyNodeSubresourceRBACRules(value string) (string, bool, error) {
	decoder := yaml.NewDecoder(strings.NewReader(value))
	documents := make([]map[string]any, 0)
	changed := false
	for {
		var document map[string]any
		if err := decoder.Decode(&document); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return "", false, err
		}
		if len(document) == 0 {
			continue
		}
		if kind, _ := document["kind"].(string); kind == "ClusterRole" {
			if migrateClusterRoleNodeSubresourceRules(document) {
				changed = true
			}
		}
		documents = append(documents, document)
	}
	if !changed {
		return value, false, nil
	}

	var output strings.Builder
	for index, document := range documents {
		encoded, err := yaml.Marshal(document)
		if err != nil {
			return "", false, err
		}
		if index > 0 {
			output.WriteString("---\n")
		}
		output.Write(encoded)
	}
	return output.String(), true, nil
}

func migrateClusterRoleNodeSubresourceRules(document map[string]any) bool {
	rawRules, ok := document["rules"].([]any)
	if !ok {
		return false
	}

	updated := make([]any, 0, len(rawRules)+2)
	changed := false
	for _, rawRule := range rawRules {
		rule, ok := rawRule.(map[string]any)
		if !ok {
			updated = append(updated, rawRule)
			continue
		}
		resources := yamlStringSlice(rule["resources"])
		verbs := yamlStringSlice(rule["verbs"])
		if !slices.Contains(verbs, "list") && !slices.Contains(verbs, "watch") {
			updated = append(updated, rawRule)
			continue
		}

		getOnlyResources := make([]string, 0, len(nodeSubresourcesRequiringGetOnly))
		remainingResources := make([]string, 0, len(resources))
		for _, resource := range resources {
			if slices.Contains(nodeSubresourcesRequiringGetOnly, resource) {
				getOnlyResources = append(getOnlyResources, resource)
				continue
			}
			remainingResources = append(remainingResources, resource)
		}
		if len(getOnlyResources) == 0 {
			updated = append(updated, rawRule)
			continue
		}

		changed = true
		if len(remainingResources) > 0 {
			rule["resources"] = remainingResources
			updated = append(updated, rule)
		}
		getOnlyRule := map[string]any{
			"resources": getOnlyResources,
			"verbs":     []string{"get"},
		}
		if apiGroups, exists := rule["apiGroups"]; exists {
			getOnlyRule["apiGroups"] = apiGroups
		}
		updated = append(updated, getOnlyRule)
	}
	if changed {
		document["rules"] = updated
	}
	return changed
}

func yamlStringSlice(value any) []string {
	switch values := value.(type) {
	case []string:
		return append([]string(nil), values...)
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if text, ok := value.(string); ok {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}
