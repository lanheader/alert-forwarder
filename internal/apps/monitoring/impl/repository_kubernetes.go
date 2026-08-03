package impl

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"alert-forwarder/internal/kubeaccess"
)

type KubernetesClient struct {
	baseURL string
	token   string
	client  *http.Client
}

func NewKubernetesClient(access KubernetesAccess) (*KubernetesClient, error) {
	resolved, err := kubeaccess.Resolve(kubeaccess.Settings{
		ConnectionMode:     access.ConnectionMode,
		URL:                access.URL,
		Timeout:            access.Timeout,
		BearerToken:        access.BearerToken,
		InsecureSkipVerify: access.InsecureSkipVerify,
		CAFile:             access.CAFile,
	})
	if err != nil {
		return nil, err
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: resolved.InsecureSkipVerify} //nolint:gosec
	if !resolved.InsecureSkipVerify && strings.TrimSpace(resolved.CAFile) != "" {
		caFile := resolved.CAFile
		if raw, err := os.ReadFile(caFile); err == nil {
			pool, err := x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(raw) {
				return nil, fmt.Errorf("Kubernetes CA 文件不包含有效证书: %s", caFile)
			}
			tlsConfig.RootCAs = pool
		} else {
			return nil, fmt.Errorf("读取 Kubernetes CA 文件失败: %w", err)
		}
	}

	timeout := 15 * time.Second
	if strings.TrimSpace(resolved.Timeout) != "" {
		if parsed, err := time.ParseDuration(resolved.Timeout); err == nil && parsed > 0 {
			timeout = parsed
		}
	}
	return &KubernetesClient{
		baseURL: resolved.URL,
		token:   resolved.BearerToken,
		client:  &http.Client{Timeout: timeout, Transport: &http.Transport{TLSClientConfig: tlsConfig}},
	}, nil
}

func (c *KubernetesClient) Preflight(ctx context.Context, namespace string) (ClusterCheck, error) {
	check := ClusterCheck{}
	namespace = firstNonEmpty(strings.TrimSpace(namespace), "monitoring")
	var version struct {
		GitVersion string `json:"gitVersion"`
	}
	if err := c.getJSON(ctx, "/version", &version); err != nil {
		return check, err
	}
	check.Connected = true
	check.Version = version.GitVersion

	var nodes struct {
		Items []struct {
			Status struct {
				NodeInfo struct {
					Architecture string `json:"architecture"`
				} `json:"nodeInfo"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := c.getJSON(ctx, "/api/v1/nodes", &nodes); err == nil {
		architectures := make([]string, 0, len(nodes.Items))
		for _, node := range nodes.Items {
			architectures = append(architectures, node.Status.NodeInfo.Architecture)
		}
		check.Architecture = cleanStrings(architectures)
	} else {
		check.Warnings = append(check.Warnings, "无法读取节点架构: "+err.Error())
	}

	var namespaces struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := c.getJSON(ctx, "/api/v1/namespaces", &namespaces); err == nil {
		for _, item := range namespaces.Items {
			check.Namespaces = append(check.Namespaces, item.Metadata.Name)
		}
		sort.Strings(check.Namespaces)
	} else {
		check.Warnings = append(check.Warnings, "无法读取命名空间: "+err.Error())
	}

	var storageClasses struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := c.getJSON(ctx, "/apis/storage.k8s.io/v1/storageclasses", &storageClasses); err == nil {
		for _, item := range storageClasses.Items {
			check.StorageClasses = append(check.StorageClasses, item.Metadata.Name)
		}
		sort.Strings(check.StorageClasses)
	} else {
		check.Warnings = append(check.Warnings, "无法读取 StorageClass: "+err.Error())
	}

	for _, permission := range []struct {
		group, resource, verb, namespace, resourceName string
	}{
		{group: "", resource: "namespaces", verb: "get", resourceName: namespace},
		{group: "", resource: "configmaps", verb: "patch", namespace: namespace},
		{group: "", resource: "persistentvolumeclaims", verb: "create", namespace: namespace},
		{group: "apps", resource: "statefulsets", verb: "patch", namespace: namespace},
		{group: "apps", resource: "daemonsets", verb: "patch", namespace: namespace},
		{group: "rbac.authorization.k8s.io", resource: "clusterroles", verb: "patch", resourceName: "alert-forwarder-vmagent-" + namespace},
		{group: "rbac.authorization.k8s.io", resource: "clusterrolebindings", verb: "patch", resourceName: "alert-forwarder-vmagent-" + namespace},
		{group: "rbac.authorization.k8s.io", resource: "clusterroles", verb: "create"},
		{group: "rbac.authorization.k8s.io", resource: "clusterrolebindings", verb: "create"},
		{group: "rbac.authorization.k8s.io", resource: "clusterroles", verb: "bind", resourceName: "system:auth-delegator"},
		{group: "rbac.authorization.k8s.io", resource: "roles", verb: "bind", namespace: "kube-system", resourceName: "extension-apiserver-authentication-reader"},
		// Kubernetes 禁止权限提升。应用商店创建集群只读 ClusterRole
		// 前，安装账号必须已经持有这些组件会授予的权限。
		{group: "", resource: "configmaps", verb: "list"},
		{group: "", resource: "secrets", verb: "list"},
		{group: "", resource: "endpoints", verb: "list"},
		{group: "", resource: "namespaces", verb: "watch"},
		{group: "", resource: "nodes", verb: "watch"},
		{group: "", resource: "persistentvolumeclaims", verb: "watch"},
		{group: "", resource: "persistentvolumes", verb: "list"},
		{group: "", resource: "pods", verb: "watch"},
		{group: "", resource: "services", verb: "watch"},
		{group: "", resource: "nodes/metrics", verb: "get"},
		{group: "", resource: "nodes/stats", verb: "get"},
		{group: "apps", resource: "deployments", verb: "watch"},
		{group: "apps", resource: "statefulsets", verb: "watch"},
		{group: "apps", resource: "daemonsets", verb: "watch"},
		{group: "apps", resource: "replicasets", verb: "watch"},
		{group: "batch", resource: "cronjobs", verb: "list"},
		{group: "batch", resource: "jobs", verb: "list"},
		{group: "autoscaling", resource: "horizontalpodautoscalers", verb: "list"},
		{group: "discovery.k8s.io", resource: "endpointslices", verb: "list"},
		{group: "networking.k8s.io", resource: "ingresses", verb: "list"},
		{group: "networking.k8s.io", resource: "networkpolicies", verb: "list"},
		{group: "policy", resource: "poddisruptionbudgets", verb: "list"},
		{group: "storage.k8s.io", resource: "storageclasses", verb: "list"},
		{group: "storage.k8s.io", resource: "volumeattachments", verb: "list"},
	} {
		allowed, err := c.canI(ctx, permission.group, permission.resource, permission.verb, permission.namespace, permission.resourceName)
		if err != nil {
			check.Warnings = append(check.Warnings, fmt.Sprintf("无法检查 %s/%s 权限: %v", permission.verb, permission.resource, err))
			continue
		}
		check.Permissions = append(check.Permissions, PermissionCheck{
			Resource: permission.resource, ResourceName: permission.resourceName,
			Namespace: permission.namespace, Verb: permission.verb, Allowed: allowed,
		})
	}
	if namespace != "monitoring" {
		for _, permission := range check.Permissions {
			if (permission.Resource == "clusterroles" || permission.Resource == "clusterrolebindings") && !permission.Allowed {
				check.Warnings = append(check.Warnings, "目标命名空间不是默认的 monitoring，且对应的引导 RBAC 权限尚未就绪")
				break
			}
		}
	}
	return check, nil
}

func (c *KubernetesClient) Apply(ctx context.Context, stackYAML string, dryRun bool) ([]ResourceResult, error) {
	documents, err := parseResourceDocuments(stackYAML)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(documents, func(i, j int) bool {
		if documents[i].Phase == documents[j].Phase {
			return documents[i].Kind+documents[i].Name < documents[j].Kind+documents[j].Name
		}
		return documents[i].Phase < documents[j].Phase
	})

	results := make([]ResourceResult, 0, len(documents))
	declaredRoles := collectDeclaredRBACRoles(documents)
	for _, document := range documents {
		result := ResourceResult{APIVersion: document.APIVersion, Kind: document.Kind, Namespace: document.Namespace, Name: document.Name, Action: "apply"}
		if dryRun {
			result.Action = "dry-run"
			skipped, message, err := c.preflightDeclaredRoleBinding(ctx, document, declaredRoles)
			if err != nil {
				result.Message = err.Error()
				results = append(results, result)
				return results, fmt.Errorf("预检 %s %s/%s 失败: %w", document.Kind, document.Namespace, document.Name, err)
			}
			if skipped {
				result.Success = true
				result.Message = message
				results = append(results, result)
				continue
			}
		}
		if err := c.applyDocument(ctx, document, dryRun); err != nil {
			result.Message = err.Error()
			results = append(results, result)
			return results, fmt.Errorf("应用 %s %s/%s 失败: %w", document.Kind, document.Namespace, document.Name, err)
		}
		result.Success = true
		results = append(results, result)
	}
	return results, nil
}

func (c *KubernetesClient) Delete(ctx context.Context, stackYAML string, purgeData bool) ([]ResourceResult, error) {
	documents, err := parseResourceDocuments(stackYAML)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(documents, func(i, j int) bool { return documents[i].Phase > documents[j].Phase })

	results := make([]ResourceResult, 0, len(documents))
	var joined error
	for _, document := range documents {
		result := ResourceResult{APIVersion: document.APIVersion, Kind: document.Kind, Namespace: document.Namespace, Name: document.Name, Action: "delete"}
		if shouldPreserveOnUninstall(document, purgeData) {
			result.Action = "preserve"
			result.Success = true
			result.Message = "保留引导资源或持久化数据"
			results = append(results, result)
			continue
		}
		err := c.deleteDocument(ctx, document)
		if err == nil || errors.Is(err, errKubernetesNotFound) {
			result.Success = true
		} else {
			result.Message = err.Error()
			joined = errors.Join(joined, err)
		}
		results = append(results, result)
	}
	return results, joined
}

func shouldPreserveOnUninstall(document resourceDocument, purgeData bool) bool {
	if document.Kind == "Namespace" || document.Kind == "ClusterRole" || document.Kind == "ClusterRoleBinding" {
		return true
	}
	if document.Kind == "RoleBinding" && document.Namespace == "kube-system" && document.Name == "alert-forwarder-metrics-server-auth-reader" {
		return true
	}
	return !purgeData && document.Kind == "PersistentVolumeClaim"
}

func (c *KubernetesClient) applyDocument(ctx context.Context, document resourceDocument, dryRun bool) error {
	mapping, _ := lookupResourceMapping(document.APIVersion, document.Kind)
	path := resourcePath(mapping, document.Namespace, document.Name)
	if document.Kind == "Namespace" {
		request, err := c.newRequest(ctx, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		if err := c.do(request, nil); err == nil {
			return nil
		} else if !errors.Is(err, errKubernetesNotFound) {
			return err
		}
	}
	prepared, err := c.prepareWorkloadDocument(ctx, path, document)
	if err != nil {
		return err
	}
	document = prepared
	query := url.Values{"fieldManager": []string{"alert-forwarder"}, "force": []string{"true"}}
	if dryRun {
		query.Set("dryRun", "All")
	}
	request, err := c.newRequest(ctx, http.MethodPatch, path+"?"+query.Encode(), bytes.NewReader(document.Body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/apply-patch+yaml")
	return c.do(request, nil)
}

func (c *KubernetesClient) deleteDocument(ctx context.Context, document resourceDocument) error {
	mapping, _ := lookupResourceMapping(document.APIVersion, document.Kind)
	request, err := c.newRequest(ctx, http.MethodDelete, resourcePath(mapping, document.Namespace, document.Name)+"?propagationPolicy=Foreground", nil)
	if err != nil {
		return err
	}
	return c.do(request, nil)
}

func resourcePath(mapping resourceMapping, namespace, name string) string {
	if mapping.Namespaced {
		return mapping.Prefix + "/namespaces/" + url.PathEscape(namespace) + "/" + mapping.Resource + "/" + url.PathEscape(name)
	}
	return mapping.Prefix + "/" + mapping.Resource + "/" + url.PathEscape(name)
}

func (c *KubernetesClient) canI(ctx context.Context, group, resource, verb, namespace, resourceName string) (bool, error) {
	attributes := map[string]any{"group": group, "resource": resource, "verb": verb}
	if namespace != "" {
		attributes["namespace"] = namespace
	}
	if resourceName != "" {
		attributes["name"] = resourceName
	}
	payload := map[string]any{
		"apiVersion": "authorization.k8s.io/v1",
		"kind":       "SelfSubjectAccessReview",
		"spec":       map[string]any{"resourceAttributes": attributes},
	}
	raw, _ := json.Marshal(payload)
	request, err := c.newRequest(ctx, http.MethodPost, "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews", bytes.NewReader(raw))
	if err != nil {
		return false, err
	}
	request.Header.Set("Content-Type", "application/json")
	var response struct {
		Status struct {
			Allowed bool `json:"allowed"`
		} `json:"status"`
	}
	if err := c.do(request, &response); err != nil {
		return false, err
	}
	return response.Status.Allowed, nil
}

func (c *KubernetesClient) getJSON(ctx context.Context, path string, out any) error {
	request, err := c.newRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return c.do(request, out)
}

func (c *KubernetesClient) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	request.Header.Set("Accept", "application/json")
	return request, nil
}

var errKubernetesNotFound = errors.New("kubernetes resource not found")

func (c *KubernetesClient) do(request *http.Request, out any) error {
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %s", errKubernetesNotFound, strings.TrimSpace(string(raw)))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := strings.TrimSpace(string(raw))
		var status struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &status) == nil && status.Message != "" {
			message = status.Message
		}
		return fmt.Errorf("Kubernetes API 返回 %d: %s", response.StatusCode, message)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *KubernetesClient) StackStatus(ctx context.Context, namespace string) (map[string]any, error) {
	path := "/api/v1/namespaces/" + url.PathEscape(namespace) + "/pods?labelSelector=" + url.QueryEscape("app.kubernetes.io/managed-by=alert-forwarder")
	var pods struct {
		Items []struct {
			Metadata struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
			Status struct {
				Phase      string `json:"phase"`
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := c.getJSON(ctx, path, &pods); err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(pods.Items))
	readyCount := 0
	for _, pod := range pods.Items {
		ready := false
		for _, condition := range pod.Status.Conditions {
			if condition.Type == "Ready" && condition.Status == "True" {
				ready = true
				readyCount++
				break
			}
		}
		items = append(items, map[string]any{
			"name": pod.Metadata.Name, "component": pod.Metadata.Labels["app.kubernetes.io/name"],
			"phase": pod.Status.Phase, "ready": ready,
		})
	}
	return map[string]any{"namespace": namespace, "pod_count": len(items), "ready_count": readyCount, "pods": items}, nil
}

func (c *KubernetesClient) ListMiddlewareProbeTargets(ctx context.Context) ([]MiddlewareProbeTarget, error) {
	path := "/api/v1/services?labelSelector=" + url.QueryEscape("app.kubernetes.io/part-of=middleware,monitoring.e6yun.com/workload-type=middleware")
	var services struct {
		Items []struct {
			Metadata struct {
				Name        string            `json:"name"`
				Namespace   string            `json:"namespace"`
				Labels      map[string]string `json:"labels"`
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
			Spec struct {
				ClusterIP string `json:"clusterIP"`
				Ports     []struct {
					Name string `json:"name"`
					Port int    `json:"port"`
				} `json:"ports"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := c.getJSON(ctx, path, &services); err != nil {
		return nil, err
	}

	targets := make([]MiddlewareProbeTarget, 0, len(services.Items))
	for _, item := range services.Items {
		target, ok := buildMiddlewareProbeTarget(item.Metadata.Name, item.Metadata.Namespace, item.Metadata.Labels, item.Metadata.Annotations, item.Spec.ClusterIP, item.Spec.Ports)
		if !ok {
			continue
		}
		targets = append(targets, target)
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Namespace != targets[j].Namespace {
			return targets[i].Namespace < targets[j].Namespace
		}
		if targets[i].Application != targets[j].Application {
			return targets[i].Application < targets[j].Application
		}
		return targets[i].Name < targets[j].Name
	})
	return targets, nil
}

func buildMiddlewareProbeTarget(name, namespace string, labels, annotations map[string]string, clusterIP string, ports []struct {
	Name string `json:"name"`
	Port int    `json:"port"`
}) (MiddlewareProbeTarget, bool) {
	if strings.EqualFold(strings.TrimSpace(clusterIP), "None") {
		return MiddlewareProbeTarget{}, false
	}

	mode := strings.TrimSpace(labels["monitoring.e6yun.com/metrics-mode"])
	if !supportsHTTPMiddlewareProbe(mode) {
		return MiddlewareProbeTarget{}, false
	}

	path := strings.TrimSpace(annotations["monitoring.e6yun.com/metrics-path"])
	if path == "" {
		path = defaultMiddlewareProbePath(mode)
	}
	if path == "" {
		return MiddlewareProbeTarget{}, false
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	portName := strings.TrimSpace(labels["monitoring.e6yun.com/metrics-port-name"])
	port := matchMiddlewareProbePort(portName, ports)
	if port == 0 {
		return MiddlewareProbeTarget{}, false
	}

	return MiddlewareProbeTarget{
		Name:           strings.TrimSpace(name),
		Namespace:      strings.TrimSpace(namespace),
		Application:    firstNonEmpty(strings.TrimSpace(labels["alert-forwarder.e6yun.com/application"]), strings.TrimSpace(labels["app.kubernetes.io/name"]), strings.TrimSpace(name)),
		Environment:    strings.TrimSpace(labels["alert-forwarder.e6yun.com/environment"]),
		RouteScope:     strings.TrimSpace(labels["alert-forwarder.e6yun.com/route-scope"]),
		WorkloadType:   firstNonEmpty(strings.TrimSpace(labels["monitoring.e6yun.com/workload-type"]), "middleware"),
		MiddlewareType: firstNonEmpty(strings.TrimSpace(labels["monitoring.e6yun.com/middleware-type"]), strings.TrimSpace(labels["app.kubernetes.io/name"]), strings.TrimSpace(name)),
		Category:       firstNonEmpty(strings.TrimSpace(labels["alert-forwarder.e6yun.com/category"]), "middleware"),
		Mode:           firstNonEmpty(mode, "http"),
		Scheme:         defaultMiddlewareProbeScheme(portName, port),
		Host:           strings.TrimSpace(name) + "." + strings.TrimSpace(namespace) + ".svc",
		Port:           port,
		Path:           path,
	}, true
}

func supportsHTTPMiddlewareProbe(mode string) bool {
	switch strings.TrimSpace(mode) {
	case "spring-boot-manual", "http-ui", "nginx-exporter":
		return true
	default:
		return false
	}
}

func defaultMiddlewareProbePath(mode string) string {
	switch strings.TrimSpace(mode) {
	case "http-ui", "nginx-exporter":
		return "/"
	default:
		return ""
	}
}

func defaultMiddlewareProbeScheme(portName string, port int) string {
	if strings.EqualFold(strings.TrimSpace(portName), "https") || port == 443 {
		return "https"
	}
	return "http"
}

func matchMiddlewareProbePort(expectedName string, ports []struct {
	Name string `json:"name"`
	Port int    `json:"port"`
}) int {
	expectedName = strings.TrimSpace(expectedName)
	if expectedName != "" {
		for _, item := range ports {
			if strings.TrimSpace(item.Name) == expectedName && item.Port > 0 {
				return item.Port
			}
		}
	}
	for _, item := range ports {
		name := strings.TrimSpace(item.Name)
		if item.Port <= 0 {
			continue
		}
		if name == "http" || name == "http-web" || name == "web" || name == "portal" {
			return item.Port
		}
	}
	if len(ports) == 0 {
		return 0
	}
	return ports[0].Port
}

func parseInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
