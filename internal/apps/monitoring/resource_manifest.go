package monitoring

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

type ResourceDocument struct {
	APIVersion string
	Kind       string
	Namespace  string
	Name       string
	Body       []byte
	Phase      int
}

type resourceDocument = ResourceDocument

func (d ResourceDocument) Identity() string {
	return strings.Join([]string{d.APIVersion, d.Kind, d.Namespace, d.Name}, "\x00")
}

func (d ResourceDocument) identity() string {
	return d.Identity()
}

type ResourceMapping struct {
	Prefix     string
	Resource   string
	Namespaced bool
	Phase      int
}

type resourceMapping = ResourceMapping

var allowedResourceMappings = map[string]ResourceMapping{
	"v1/Namespace":                                    {Prefix: "/api/v1", Resource: "namespaces", Phase: 0},
	"v1/ServiceAccount":                               {Prefix: "/api/v1", Resource: "serviceaccounts", Namespaced: true, Phase: 10},
	"v1/Secret":                                       {Prefix: "/api/v1", Resource: "secrets", Namespaced: true, Phase: 10},
	"v1/ConfigMap":                                    {Prefix: "/api/v1", Resource: "configmaps", Namespaced: true, Phase: 10},
	"v1/PersistentVolumeClaim":                        {Prefix: "/api/v1", Resource: "persistentvolumeclaims", Namespaced: true, Phase: 15},
	"v1/Service":                                      {Prefix: "/api/v1", Resource: "services", Namespaced: true, Phase: 30},
	"apps/v1/Deployment":                              {Prefix: "/apis/apps/v1", Resource: "deployments", Namespaced: true, Phase: 40},
	"apps/v1/StatefulSet":                             {Prefix: "/apis/apps/v1", Resource: "statefulsets", Namespaced: true, Phase: 40},
	"apps/v1/DaemonSet":                               {Prefix: "/apis/apps/v1", Resource: "daemonsets", Namespaced: true, Phase: 40},
	"rbac.authorization.k8s.io/v1/Role":               {Prefix: "/apis/rbac.authorization.k8s.io/v1", Resource: "roles", Namespaced: true, Phase: 20},
	"rbac.authorization.k8s.io/v1/RoleBinding":        {Prefix: "/apis/rbac.authorization.k8s.io/v1", Resource: "rolebindings", Namespaced: true, Phase: 25},
	"rbac.authorization.k8s.io/v1/ClusterRole":        {Prefix: "/apis/rbac.authorization.k8s.io/v1", Resource: "clusterroles", Phase: 20},
	"rbac.authorization.k8s.io/v1/ClusterRoleBinding": {Prefix: "/apis/rbac.authorization.k8s.io/v1", Resource: "clusterrolebindings", Phase: 25},
	"apiregistration.k8s.io/v1/APIService":            {Prefix: "/apis/apiregistration.k8s.io/v1", Resource: "apiservices", Phase: 50},
}

func LookupResourceMapping(apiVersion, kind string) (ResourceMapping, bool) {
	mapping, ok := allowedResourceMappings[strings.TrimSpace(apiVersion)+"/"+strings.TrimSpace(kind)]
	return mapping, ok
}

func ParseResourceDocuments(value string) ([]ResourceDocument, error) {
	decoder := yaml.NewDecoder(strings.NewReader(value))
	documents := make([]ResourceDocument, 0)
	for index := 0; ; index++ {
		var raw map[string]any
		if err := decoder.Decode(&raw); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("解析第 %d 个 Kubernetes YAML 文档失败: %w", index+1, err)
		}
		if len(raw) == 0 {
			continue
		}

		apiVersion, _ := raw["apiVersion"].(string)
		kind, _ := raw["kind"].(string)
		metadata, _ := raw["metadata"].(map[string]any)
		name, _ := metadata["name"].(string)
		namespace, _ := metadata["namespace"].(string)
		mapping, ok := LookupResourceMapping(apiVersion, kind)
		if !ok {
			return nil, fmt.Errorf("Kubernetes YAML 包含不允许的平台资源类型 %s/%s", apiVersion, kind)
		}
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("第 %d 个 Kubernetes YAML 文档缺少 metadata.name", index+1)
		}
		if mapping.Namespaced && strings.TrimSpace(namespace) == "" {
			return nil, fmt.Errorf("%s %q 缺少 metadata.namespace", kind, name)
		}
		body, err := yaml.Marshal(raw)
		if err != nil {
			return nil, err
		}
		documents = append(documents, ResourceDocument{
			APIVersion: apiVersion,
			Kind:       kind,
			Namespace:  namespace,
			Name:       name,
			Body:       body,
			Phase:      mapping.Phase,
		})
	}
	if len(documents) == 0 {
		return nil, fmt.Errorf("Kubernetes YAML 中没有可部署资源")
	}
	return documents, nil
}

func parseResourceDocuments(value string) ([]resourceDocument, error) {
	return ParseResourceDocuments(value)
}

func RemovedResourceYAML(previousYAML, currentYAML string) (string, int, error) {
	previous, err := ParseResourceDocuments(previousYAML)
	if err != nil {
		return "", 0, fmt.Errorf("解析上次安装清单失败: %w", err)
	}
	current, err := ParseResourceDocuments(currentYAML)
	if err != nil {
		return "", 0, fmt.Errorf("解析当前安装清单失败: %w", err)
	}
	currentIDs := make(map[string]struct{}, len(current))
	for _, document := range current {
		currentIDs[document.Identity()] = struct{}{}
	}

	var output strings.Builder
	count := 0
	for _, document := range previous {
		if _, exists := currentIDs[document.Identity()]; exists {
			continue
		}
		if count > 0 {
			output.WriteString("---\n")
		}
		output.Write(document.Body)
		count++
	}
	return output.String(), count, nil
}
