package impl

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type kubeOwnerReference struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type kubeMetadata struct {
	Name              string               `json:"name"`
	Namespace         string               `json:"namespace"`
	Labels            map[string]string    `json:"labels"`
	OwnerReferences   []kubeOwnerReference `json:"ownerReferences"`
	CreationTimestamp string               `json:"creationTimestamp"`
}

type kubeContainer struct {
	Resources struct {
		Requests map[string]string `json:"requests"`
		Limits   map[string]string `json:"limits"`
	} `json:"resources"`
}

type kubeVolume struct {
	Name                  string `json:"name"`
	PersistentVolumeClaim *struct {
		ClaimName string `json:"claimName"`
	} `json:"persistentVolumeClaim"`
}

type kubeContainerStatus struct {
	RestartCount int `json:"restartCount"`
	State        struct {
		Running *struct {
			StartedAt string `json:"startedAt"`
		} `json:"running"`
		Terminated *kubeTerminatedState `json:"terminated"`
	} `json:"state"`
	LastState struct {
		Terminated *kubeTerminatedState `json:"terminated"`
	} `json:"lastState"`
}

type kubeTerminatedState struct {
	Reason     string `json:"reason"`
	Message    string `json:"message"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
}

type kubePod struct {
	Metadata kubeMetadata `json:"metadata"`
	Spec     struct {
		NodeName   string          `json:"nodeName"`
		Containers []kubeContainer `json:"containers"`
		Volumes    []kubeVolume    `json:"volumes"`
	} `json:"spec"`
	Status struct {
		Phase             string                `json:"phase"`
		StartTime         string                `json:"startTime"`
		ContainerStatuses []kubeContainerStatus `json:"containerStatuses"`
	} `json:"status"`
}

type kubeWorkloadDefinition struct {
	Namespace string
	Kind      string
	Name      string
	Labels    map[string]string
	Desired   int
	Available int
	Pods      []kubePod
}

type kubePVC struct {
	Metadata kubeMetadata `json:"metadata"`
	Spec     struct {
		VolumeName string `json:"volumeName"`
		Resources  struct {
			Requests map[string]string `json:"requests"`
		} `json:"resources"`
	} `json:"spec"`
	Status struct {
		Phase    string            `json:"phase"`
		Capacity map[string]string `json:"capacity"`
	} `json:"status"`
}

type kubePodMetrics struct {
	Metadata   kubeMetadata `json:"metadata"`
	Containers []struct {
		Usage map[string]string `json:"usage"`
	} `json:"containers"`
}

func (c *Collector) collectKubernetes(ctx context.Context, req normalizedRequest) (kubernetesData, error) {
	if c == nil || c.cfg == nil {
		return kubernetesData{}, fmt.Errorf("config is required")
	}

	access, err := c.resolveKubernetesAccess()
	if err != nil {
		return kubernetesData{}, err
	}
	baseURL, token := access.URL, access.BearerToken
	client, err := c.newHTTPClient(
		access.Timeout,
		access.InsecureSkipVerify,
		access.CAFile,
	)
	if err != nil {
		return kubernetesData{}, err
	}

	data := kubernetesData{}
	var version struct {
		GitVersion string `json:"gitVersion"`
	}
	if err := queryKubernetesJSON(ctx, client, access.URL, access.BearerToken, "/version", &version); err != nil {
		return kubernetesData{}, fmt.Errorf("query kubernetes version: %w", err)
	}
	data.ClusterChecks = append(data.ClusterChecks, CheckItem{
		Item: "API Server 可达性", Status: statusHealthy,
		Summary: "Kubernetes API 可访问，版本 " + firstNonEmpty(version.GitVersion, "未知"), Source: "kubernetes",
	})

	data.Nodes = collectKubernetesNodes(ctx, client, access.URL, access.BearerToken)
	readyNodes := 0
	for _, node := range data.Nodes {
		if node.Ready {
			readyNodes++
		}
	}
	data.ClusterChecks = append(data.ClusterChecks, CheckItem{
		Item: "Node Ready 状态", Status: availabilityStatus(len(data.Nodes), readyNodes),
		Summary: fmt.Sprintf("Ready 节点 %d/%d", readyNodes, len(data.Nodes)), Source: "kubernetes",
	})

	var namespace struct {
		Status struct {
			Phase string `json:"phase"`
		} `json:"status"`
	}
	if err := queryKubernetesJSON(ctx, client, access.URL, access.BearerToken, "/api/v1/namespaces/"+url.PathEscape(req.Namespace), &namespace); err == nil {
		status := statusAttention
		if strings.EqualFold(namespace.Status.Phase, "Active") {
			status = statusHealthy
		}
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item: "Namespace 状态", Status: status,
			Summary: fmt.Sprintf("命名空间 %s 当前阶段 %s", req.Namespace, firstNonEmpty(namespace.Status.Phase, "未知")), Source: "kubernetes",
		})
	}

	selected, selectedIssues := c.collectNamespaceWorkloads(ctx, client, baseURL, token, req.Namespace, req.Start, nil)
	for _, item := range selected {
		if c.isMiddlewareWorkload(item.Name, item.Labels) {
			data.Middleware = append(data.Middleware, item)
		} else {
			data.Microservices = append(data.Microservices, item)
		}
	}
	data.Issues = append(data.Issues, selectedIssues...)

	for _, namespaceName := range []string{"logging", "kube-system"} {
		if namespaceName == req.Namespace {
			continue
		}
		items, issues := c.collectNamespaceWorkloads(ctx, client, baseURL, token, namespaceName, req.Start, nil)
		data.ClusterComponents = append(data.ClusterComponents, items...)
		data.Issues = append(data.Issues, issues...)
	}

	podUsage := make(map[string]podResourceUsage)
	for _, namespaceName := range uniqueStrings(req.Namespace, "logging", "kube-system") {
		usage, err := collectKubernetesPodUsage(ctx, client, baseURL, token, namespaceName)
		if err != nil {
			continue
		}
		for key, value := range usage {
			podUsage[key] = value
		}
	}
	data.ClusterComponents = enrichWorkloadsWithPodUsage(data.ClusterComponents, podUsage, "kubernetes-metrics")
	data.Microservices = enrichWorkloadsWithPodUsage(data.Microservices, podUsage, "kubernetes-metrics")
	data.Middleware = enrichWorkloadsWithPodUsage(data.Middleware, podUsage, "kubernetes-metrics")

	totalDesired, totalAvailable := 0, 0
	for _, item := range append(append([]WorkloadStatus{}, data.Microservices...), data.Middleware...) {
		totalDesired += item.Desired
		totalAvailable += item.Available
	}
	data.ClusterChecks = append(data.ClusterChecks, CheckItem{
		Item: "目标命名空间工作负载", Status: availabilityStatus(totalDesired, totalAvailable),
		Summary: fmt.Sprintf("可用副本 %d/%d，微服务 %d 个，中间件 %d 个", totalAvailable, totalDesired, len(data.Microservices), len(data.Middleware)), Source: "kubernetes",
	})

	return data, nil
}

func collectKubernetesPodUsage(ctx context.Context, client *http.Client, baseURL, token, namespace string) (map[string]podResourceUsage, error) {
	var response struct {
		Items []kubePodMetrics `json:"items"`
	}
	path := "/apis/metrics.k8s.io/v1beta1/namespaces/" + url.PathEscape(namespace) + "/pods"
	if err := queryKubernetesJSON(ctx, client, baseURL, token, path, &response); err != nil {
		return nil, err
	}

	result := make(map[string]podResourceUsage, len(response.Items))
	for _, pod := range response.Items {
		usage := podResourceUsage{}
		for _, container := range pod.Containers {
			usage.CPUMilli += parseCPUQuantity(container.Usage["cpu"])
			usage.MemoryBytes += parseByteQuantity(container.Usage["memory"])
		}
		result[podMetricKey(pod.Metadata.Namespace, pod.Metadata.Name)] = usage
	}
	return result, nil
}

func uniqueStrings(values ...string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func collectKubernetesNodes(ctx context.Context, client *http.Client, baseURL, token string) []NodeStatus {
	var response struct {
		Items []struct {
			Metadata kubeMetadata `json:"metadata"`
			Status   struct {
				Capacity map[string]string `json:"capacity"`
				NodeInfo struct {
					KubeletVersion string `json:"kubeletVersion"`
				} `json:"nodeInfo"`
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/nodes", &response); err != nil {
		return nil
	}

	podCounts := map[string]int{}
	var pods struct {
		Items []kubePod `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/pods", &pods); err == nil {
		for _, pod := range pods.Items {
			if pod.Spec.NodeName != "" && !strings.EqualFold(pod.Status.Phase, "Succeeded") && !strings.EqualFold(pod.Status.Phase, "Failed") {
				podCounts[pod.Spec.NodeName]++
			}
		}
	}

	nodes := make([]NodeStatus, 0, len(response.Items))
	for _, item := range response.Items {
		ready := false
		for _, condition := range item.Status.Conditions {
			if condition.Type == "Ready" && strings.EqualFold(condition.Status, "True") {
				ready = true
				break
			}
		}
		status := statusUnhealthy
		if ready {
			status = statusHealthy
		}
		nodes = append(nodes, NodeStatus{
			Name: item.Metadata.Name, Ready: ready, Status: status,
			KubeletVersion: item.Status.NodeInfo.KubeletVersion, PodCount: podCounts[item.Metadata.Name],
			CPUCapacityCores:    parseCPUQuantity(item.Status.Capacity["cpu"]) / 1000,
			MemoryCapacityBytes: parseByteQuantity(item.Status.Capacity["memory"]),
			DiskCapacityBytes:   parseByteQuantity(item.Status.Capacity["ephemeral-storage"]),
			Source:              "kubernetes",
		})
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })
	return nodes
}

func (c *Collector) collectNamespaceWorkloads(
	ctx context.Context,
	client *http.Client,
	baseURL string,
	token string,
	namespace string,
	periodStart time.Time,
	_ map[string]struct{},
) ([]WorkloadStatus, []IssueItem) {
	prefix := "/apis/apps/v1/namespaces/" + url.PathEscape(namespace)
	definitions := map[string]*kubeWorkloadDefinition{}

	var deployments struct {
		Items []struct {
			Metadata kubeMetadata `json:"metadata"`
			Spec     struct {
				Replicas *int `json:"replicas"`
			} `json:"spec"`
			Status struct {
				AvailableReplicas int `json:"availableReplicas"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, prefix+"/deployments", &deployments); err == nil {
		for _, item := range deployments.Items {
			desired := 1
			if item.Spec.Replicas != nil {
				desired = *item.Spec.Replicas
			}
			definition := &kubeWorkloadDefinition{Namespace: namespace, Kind: "Deployment", Name: item.Metadata.Name, Labels: item.Metadata.Labels, Desired: desired, Available: item.Status.AvailableReplicas}
			definitions[workloadKey(definition.Kind, definition.Name)] = definition
		}
	}

	var statefulSets struct {
		Items []struct {
			Metadata kubeMetadata `json:"metadata"`
			Spec     struct {
				Replicas *int `json:"replicas"`
			} `json:"spec"`
			Status struct {
				ReadyReplicas int `json:"readyReplicas"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, prefix+"/statefulsets", &statefulSets); err == nil {
		for _, item := range statefulSets.Items {
			desired := 1
			if item.Spec.Replicas != nil {
				desired = *item.Spec.Replicas
			}
			definition := &kubeWorkloadDefinition{Namespace: namespace, Kind: "StatefulSet", Name: item.Metadata.Name, Labels: item.Metadata.Labels, Desired: desired, Available: item.Status.ReadyReplicas}
			definitions[workloadKey(definition.Kind, definition.Name)] = definition
		}
	}

	var daemonSets struct {
		Items []struct {
			Metadata kubeMetadata `json:"metadata"`
			Status   struct {
				Desired int `json:"desiredNumberScheduled"`
				Ready   int `json:"numberReady"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, prefix+"/daemonsets", &daemonSets); err == nil {
		for _, item := range daemonSets.Items {
			definition := &kubeWorkloadDefinition{Namespace: namespace, Kind: "DaemonSet", Name: item.Metadata.Name, Labels: item.Metadata.Labels, Desired: item.Status.Desired, Available: item.Status.Ready}
			definitions[workloadKey(definition.Kind, definition.Name)] = definition
		}
	}

	replicaSetOwners := map[string]string{}
	var replicaSets struct {
		Items []struct {
			Metadata kubeMetadata `json:"metadata"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, prefix+"/replicasets", &replicaSets); err == nil {
		for _, item := range replicaSets.Items {
			for _, owner := range item.Metadata.OwnerReferences {
				if owner.Kind == "Deployment" {
					replicaSetOwners[item.Metadata.Name] = owner.Name
				}
			}
		}
	}

	var pods struct {
		Items []kubePod `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces/"+url.PathEscape(namespace)+"/pods", &pods); err == nil {
		for _, pod := range pods.Items {
			kind, name := podWorkloadOwner(pod, replicaSetOwners)
			if definition, ok := definitions[workloadKey(kind, name)]; ok {
				definition.Pods = append(definition.Pods, pod)
			}
		}
	}

	pvcs := map[string]kubePVC{}
	var pvcResponse struct {
		Items []kubePVC `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces/"+url.PathEscape(namespace)+"/persistentvolumeclaims", &pvcResponse); err == nil {
		for _, pvc := range pvcResponse.Items {
			pvcs[pvc.Metadata.Name] = pvc
		}
	}

	items := make([]WorkloadStatus, 0, len(definitions))
	issues := make([]IssueItem, 0)
	for _, definition := range definitions {
		item := workloadFromKubernetes(*definition, pvcs, periodStart)
		items = append(items, item)
		if item.Available < item.Desired {
			issues = append(issues, IssueItem{
				Title: item.Name + " 副本状态异常", ImpactScope: namespace + " / " + item.Name, Status: "待处理",
				Advice: "检查工作负载副本、Pod 事件、镜像拉取和启动日志。", Source: "kubernetes",
			})
		}
		if !item.LastRestartAt.IsZero() && !item.LastRestartAt.Before(periodStart) {
			issues = append(issues, IssueItem{
				Title: item.Name + " 在巡检周期内发生重启", ImpactScope: namespace + " / " + item.Name, Status: "需关注",
				Advice: "结合最近重启原因、容器日志和资源使用情况确认是否仍有风险。", Source: "kubernetes",
			})
		}
	}
	sortWorkloads(items)
	return items, issues
}

func workloadFromKubernetes(definition kubeWorkloadDefinition, pvcs map[string]kubePVC, periodStart time.Time) WorkloadStatus {
	item := WorkloadStatus{
		Namespace: definition.Namespace, Kind: definition.Kind, Name: definition.Name, Labels: definition.Labels,
		Desired: definition.Desired, Available: definition.Available, PodCount: len(definition.Pods),
		Status: availabilityStatus(definition.Desired, definition.Available), Source: "kubernetes",
	}
	pvcNames := map[string]struct{}{}
	for _, pod := range definition.Pods {
		item.PodNames = append(item.PodNames, pod.Metadata.Name)
		for _, container := range pod.Spec.Containers {
			item.CPURequestMilli += parseCPUQuantity(container.Resources.Requests["cpu"])
			item.CPULimitMilli += parseCPUQuantity(container.Resources.Limits["cpu"])
			item.MemoryRequestBytes += parseByteQuantity(container.Resources.Requests["memory"])
			item.MemoryLimitBytes += parseByteQuantity(container.Resources.Limits["memory"])
		}
		for _, volume := range pod.Spec.Volumes {
			if volume.PersistentVolumeClaim != nil && volume.PersistentVolumeClaim.ClaimName != "" {
				pvcNames[volume.PersistentVolumeClaim.ClaimName] = struct{}{}
			}
		}
		for _, containerStatus := range pod.Status.ContainerStatuses {
			item.RestartCount += containerStatus.RestartCount
			terminated := containerStatus.LastState.Terminated
			if terminated == nil && containerStatus.State.Terminated != nil {
				terminated = containerStatus.State.Terminated
			}
			if terminated != nil {
				finishedAt := parseKubernetesTime(terminated.FinishedAt)
				if item.LastRestartAt.IsZero() || finishedAt.After(item.LastRestartAt) {
					item.LastRestartAt = finishedAt
					item.LastRestartReason = firstNonEmpty(terminated.Reason, terminated.Message, "未知")
				}
			}
			if containerStatus.State.Running != nil {
				startedAt := parseKubernetesTime(containerStatus.State.Running.StartedAt)
				if startedAt.After(item.StartedAt) {
					item.StartedAt = startedAt
				}
			}
		}
		if item.StartedAt.IsZero() {
			startedAt := parseKubernetesTime(firstNonEmpty(pod.Status.StartTime, pod.Metadata.CreationTimestamp))
			if startedAt.After(item.StartedAt) {
				item.StartedAt = startedAt
			}
		}
	}
	if !item.StartedAt.IsZero() {
		item.Uptime = formatDuration(time.Since(item.StartedAt))
	}
	if item.RestartCount > 0 && item.LastRestartReason == "" {
		item.LastRestartReason = "历史原因不可用"
	}
	if !item.LastRestartAt.IsZero() && !item.LastRestartAt.Before(periodStart) && item.Status == statusHealthy {
		item.Status = statusAttention
	}

	for name := range pvcNames {
		pvc, ok := pvcs[name]
		if !ok {
			item.PVCs = append(item.PVCs, PVCUsage{Name: name, Phase: "未知", Source: "kubernetes"})
			continue
		}
		item.PVCs = append(item.PVCs, PVCUsage{
			Name: name, VolumeName: pvc.Spec.VolumeName, Phase: pvc.Status.Phase,
			RequestedBytes: parseByteQuantity(pvc.Spec.Resources.Requests["storage"]),
			CapacityBytes:  parseByteQuantity(pvc.Status.Capacity["storage"]), Source: "kubernetes",
		})
	}
	sort.Slice(item.PVCs, func(i, j int) bool { return item.PVCs[i].Name < item.PVCs[j].Name })
	item.Summary = fmt.Sprintf("%s 可用副本 %d/%d，Pod %d 个，累计重启 %d 次", item.Kind, item.Available, item.Desired, item.PodCount, item.RestartCount)
	return item
}

func podWorkloadOwner(pod kubePod, replicaSetOwners map[string]string) (string, string) {
	for _, owner := range pod.Metadata.OwnerReferences {
		switch owner.Kind {
		case "ReplicaSet":
			if deployment := replicaSetOwners[owner.Name]; deployment != "" {
				return "Deployment", deployment
			}
		case "StatefulSet", "DaemonSet":
			return owner.Kind, owner.Name
		}
	}
	return "", ""
}

func workloadKey(kind, name string) string {
	return strings.ToLower(strings.TrimSpace(kind)) + "/" + strings.TrimSpace(name)
}

func parseKubernetesTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	return parsed
}

func parseCPUQuantity(value string) float64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	multipliers := []struct {
		Suffix string
		Value  float64
	}{{"n", 0.000001}, {"u", 0.001}, {"m", 1}}
	for _, item := range multipliers {
		if strings.HasSuffix(value, item.Suffix) {
			number, _ := strconv.ParseFloat(strings.TrimSuffix(value, item.Suffix), 64)
			return number * item.Value
		}
	}
	number, _ := strconv.ParseFloat(value, 64)
	return number * 1000
}

func parseByteQuantity(value string) float64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	suffixes := []struct {
		Suffix string
		Value  float64
	}{
		{"Ei", 1 << 60}, {"Pi", 1 << 50}, {"Ti", 1 << 40}, {"Gi", 1 << 30}, {"Mi", 1 << 20}, {"Ki", 1 << 10},
		{"E", 1e18}, {"P", 1e15}, {"T", 1e12}, {"G", 1e9}, {"M", 1e6}, {"K", 1e3},
	}
	for _, item := range suffixes {
		if strings.HasSuffix(value, item.Suffix) {
			number, _ := strconv.ParseFloat(strings.TrimSuffix(value, item.Suffix), 64)
			return number * item.Value
		}
	}
	number, _ := strconv.ParseFloat(value, 64)
	return number
}

func formatDuration(duration time.Duration) string {
	if duration < 0 {
		return "-"
	}
	days := int(duration.Hours()) / 24
	hours := int(duration.Hours()) % 24
	minutes := int(duration.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%d天%d小时", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小时%d分钟", hours, minutes)
	}
	return fmt.Sprintf("%d分钟", minutes)
}
