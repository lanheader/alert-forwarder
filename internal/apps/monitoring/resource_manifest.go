package monitoring

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

type resourceDocument struct {
	APIVersion string
	Kind       string
	Namespace  string
	Name       string
	Body       []byte
	Phase      int
}

func (d resourceDocument) identity() string {
	return strings.Join([]string{d.APIVersion, d.Kind, d.Namespace, d.Name}, "\x00")
}

type resourceMapping struct {
	Namespaced bool
	Phase      int
}

var allowedResourceMappings = map[string]resourceMapping{
	"v1/Namespace":                                    {Phase: 0},
	"v1/ServiceAccount":                               {Namespaced: true, Phase: 10},
	"v1/Secret":                                       {Namespaced: true, Phase: 10},
	"v1/ConfigMap":                                    {Namespaced: true, Phase: 10},
	"v1/PersistentVolumeClaim":                        {Namespaced: true, Phase: 15},
	"v1/Service":                                      {Namespaced: true, Phase: 30},
	"apps/v1/Deployment":                              {Namespaced: true, Phase: 40},
	"apps/v1/StatefulSet":                             {Namespaced: true, Phase: 40},
	"apps/v1/DaemonSet":                               {Namespaced: true, Phase: 40},
	"rbac.authorization.k8s.io/v1/Role":               {Namespaced: true, Phase: 20},
	"rbac.authorization.k8s.io/v1/RoleBinding":        {Namespaced: true, Phase: 25},
	"rbac.authorization.k8s.io/v1/ClusterRole":        {Phase: 20},
	"rbac.authorization.k8s.io/v1/ClusterRoleBinding": {Phase: 25},
	"apiregistration.k8s.io/v1/APIService":            {Phase: 50},
}

func parseResourceDocuments(value string) ([]resourceDocument, error) {
	decoder := yaml.NewDecoder(bytes.NewBufferString(value))
	documents := make([]resourceDocument, 0)
	for index := 0; ; index++ {
		var raw map[string]any
		if err := decoder.Decode(&raw); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("解析第 %d 个 Kubernetes YAML 文档失败: %w", index+1, err)
		}
		if len(raw) == 0 {
			continue
		}
		apiVersion := strings.TrimSpace(fmt.Sprint(raw["apiVersion"]))
		kind := strings.TrimSpace(fmt.Sprint(raw["kind"]))
		mapping, ok := allowedResourceMappings[apiVersion+"/"+kind]
		if !ok {
			return nil, fmt.Errorf("不支持 Kubernetes 资源类型 %s/%s", apiVersion, kind)
		}
		metadata, _ := raw["metadata"].(map[string]any)
		name := strings.TrimSpace(fmt.Sprint(metadata["name"]))
		namespace := strings.TrimSpace(fmt.Sprint(metadata["namespace"]))
		if name == "" {
			return nil, fmt.Errorf("第 %d 个 Kubernetes YAML 文档缺少 metadata.name", index+1)
		}
		body, err := yaml.Marshal(raw)
		if err != nil {
			return nil, fmt.Errorf("编码第 %d 个 Kubernetes YAML 文档失败: %w", index+1, err)
		}
		documents = append(documents, resourceDocument{
			APIVersion: apiVersion,
			Kind:       kind,
			Namespace:  namespace,
			Name:       name,
			Body:       body,
			Phase:      mapping.Phase,
		})
	}
	return documents, nil
}
