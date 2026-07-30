package impl

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type prometheusData struct {
	ClusterChecks   []CheckItem
	ResourceMetrics []MetricItem
	Nodes           []NodeStatus
	PodUsage        map[string]podResourceUsage
	PVCUsage        map[string]pvcResourceUsage
	Microservices   []WorkloadStatus
	Middleware      []WorkloadStatus
}

type kubernetesData struct {
	ClusterChecks     []CheckItem
	Nodes             []NodeStatus
	ClusterComponents []WorkloadStatus
	Microservices     []WorkloadStatus
	Middleware        []WorkloadStatus
	Issues            []IssueItem
}

func (c *Collector) collectKubernetesLegacy(ctx context.Context, req normalizedRequest) (kubernetesData, error) {
	if c == nil || c.cfg == nil {
		return kubernetesData{}, fmt.Errorf("config is required")
	}

	baseURL := firstNonEmpty(strings.TrimSpace(c.cfg.Inspect.Kubernetes.URL), inClusterKubernetesURL())
	if baseURL == "" {
		return kubernetesData{}, fmt.Errorf("kubernetes apiserver url is empty")
	}

	token, err := c.kubernetesBearerToken()
	if err != nil {
		return kubernetesData{}, err
	}

	client, err := c.newHTTPClient(
		firstNonEmpty(c.cfg.Inspect.Kubernetes.Timeout, "5s"),
		c.cfg.Inspect.Kubernetes.InsecureSkipVerify,
		firstNonEmpty(c.cfg.Inspect.Kubernetes.CAFile, defaultServiceAccountCAFile()),
	)
	if err != nil {
		return kubernetesData{}, err
	}

	data := kubernetesData{}

	var versionResp struct {
		GitVersion string `json:"gitVersion"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/version", &versionResp); err == nil {
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "API Server 可达性",
			Status:  statusHealthy,
			Summary: firstNonEmpty("Kubernetes API 可访问，版本 "+strings.TrimSpace(versionResp.GitVersion), "Kubernetes API 可访问"),
			Source:  "kubernetes",
		})
	} else {
		return kubernetesData{}, fmt.Errorf("query kubernetes version: %w", err)
	}

	var nodesResp struct {
		Items []struct {
			Status struct {
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/nodes", &nodesResp); err == nil {
		totalNodes := len(nodesResp.Items)
		readyNodes := 0
		for _, node := range nodesResp.Items {
			for _, condition := range node.Status.Conditions {
				if condition.Type == "Ready" && strings.EqualFold(condition.Status, "True") {
					readyNodes++
					break
				}
			}
		}
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "Node Ready 状态",
			Status:  availabilityStatus(totalNodes, readyNodes),
			Summary: fmt.Sprintf("Ready 节点 %d/%d", readyNodes, totalNodes),
			Source:  "kubernetes",
		})
	}

	var namespaceResp struct {
		Status struct {
			Phase string `json:"phase"`
		} `json:"status"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces/"+url.PathEscape(req.Namespace), &namespaceResp); err == nil {
		nsStatus := statusAttention
		if strings.EqualFold(namespaceResp.Status.Phase, "Active") {
			nsStatus = statusHealthy
		}
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "Namespace 状态",
			Status:  nsStatus,
			Summary: fmt.Sprintf("命名空间 %s 当前阶段 %s", req.Namespace, firstNonEmpty(namespaceResp.Status.Phase, "未知")),
			Source:  "kubernetes",
		})
	}

	var servicesResp struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces/"+url.PathEscape(req.Namespace)+"/services", &servicesResp); err == nil {
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "Service 数量",
			Status:  statusHealthy,
			Summary: fmt.Sprintf("命名空间内共识别到 %d 个 Service", len(servicesResp.Items)),
			Source:  "kubernetes",
		})
	}

	var pvcResp struct {
		Items []struct {
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces/"+url.PathEscape(req.Namespace)+"/persistentvolumeclaims", &pvcResp); err == nil {
		boundPVC := 0
		for _, pvc := range pvcResp.Items {
			if strings.EqualFold(pvc.Status.Phase, "Bound") {
				boundPVC++
			}
		}
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "PVC 状态",
			Status:  availabilityStatus(len(pvcResp.Items), boundPVC),
			Summary: fmt.Sprintf("已绑定 PVC %d/%d", boundPVC, len(pvcResp.Items)),
			Source:  "kubernetes",
		})
	}

	var deploymentsResp struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Replicas *int `json:"replicas"`
			} `json:"spec"`
			Status struct {
				AvailableReplicas int `json:"availableReplicas"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/apis/apps/v1/namespaces/"+url.PathEscape(req.Namespace)+"/deployments", &deploymentsResp); err == nil {
		totalDesired := 0
		totalAvailable := 0
		for _, deployment := range deploymentsResp.Items {
			desired := 1
			if deployment.Spec.Replicas != nil {
				desired = *deployment.Spec.Replicas
			}
			available := deployment.Status.AvailableReplicas
			totalDesired += desired
			totalAvailable += available

			item := WorkloadStatus{
				Name:      deployment.Metadata.Name,
				Desired:   desired,
				Available: available,
				Status:    availabilityStatus(desired, available),
				Summary:   fmt.Sprintf("Deployment 可用副本 %d/%d", available, desired),
				Source:    "kubernetes",
			}
			if c.isMiddlewareWorkload(item.Name, item.Labels) {
				data.Middleware = append(data.Middleware, item)
			} else {
				data.Microservices = append(data.Microservices, item)
			}

			if item.Status != statusHealthy {
				data.Issues = append(data.Issues, IssueItem{
					Title:       item.Name + " 副本状态异常",
					ImpactScope: req.Namespace + " / " + item.Name,
					Status:      "待处理",
					Advice:      "建议检查 Deployment 副本、Pod 事件和最近变更。",
					Source:      "kubernetes",
				})
			}
		}

		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "核心工作负载副本数",
			Status:  availabilityStatus(totalDesired, totalAvailable),
			Summary: fmt.Sprintf("Deployment 可用副本 %d/%d", totalAvailable, totalDesired),
			Source:  "kubernetes",
		})
	}

	var podsResp struct {
		Items []struct {
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces/"+url.PathEscape(req.Namespace)+"/pods", &podsResp); err == nil {
		runningPods := 0
		for _, pod := range podsResp.Items {
			if strings.EqualFold(pod.Status.Phase, "Running") {
				runningPods++
			}
		}
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "Pod 运行状态",
			Status:  availabilityStatus(len(podsResp.Items), runningPods),
			Summary: fmt.Sprintf("Running Pod %d/%d", runningPods, len(podsResp.Items)),
			Source:  "kubernetes",
		})
	}

	return data, nil
}

func applyKubernetesData(report *InspectionReport, data kubernetesData) {
	if report == nil {
		return
	}

	report.ClusterChecks = mergeCheckItems(report.ClusterChecks, data.ClusterChecks)
	report.Nodes = mergeNodes(report.Nodes, data.Nodes)
	report.ClusterComponents = mergeWorkloads(report.ClusterComponents, data.ClusterComponents)
	report.Microservices = mergeWorkloads(report.Microservices, data.Microservices)
	report.Middleware = mergeWorkloads(report.Middleware, data.Middleware)
	report.Issues = append(report.Issues, data.Issues...)
}

func (c *Collector) collectPrometheus(ctx context.Context, req normalizedRequest) (prometheusData, error) {
	if c == nil || c.cfg == nil {
		return prometheusData{}, fmt.Errorf("config is required")
	}

	baseURL := firstNonEmpty(c.cfg.Inspect.Prometheus.URL, "http://victoria-metrics.logging:8428")
	if strings.TrimSpace(baseURL) == "" {
		return prometheusData{}, fmt.Errorf("VictoriaMetrics URL 为空")
	}

	client, err := c.newHTTPClient(
		firstNonEmpty(c.cfg.Inspect.Prometheus.Timeout, "5s"),
		c.cfg.Inspect.Prometheus.InsecureSkipVerify,
		c.cfg.Inspect.Prometheus.CAFile,
	)
	if err != nil {
		return prometheusData{}, err
	}

	data := prometheusData{}

	addScalarCheck := func(item, expr, source string, summaryBuilder func(float64) (string, string)) {
		value, err := queryPrometheusScalar(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, expr)
		if err != nil {
			reportSummary := fmt.Sprintf("%s 查询失败：%v", item, err)
			data.ClusterChecks = append(data.ClusterChecks, CheckItem{Item: item, Status: statusUnknown, Summary: reportSummary, Source: source})
			return
		}
		status, summary := summaryBuilder(value)
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{Item: item, Status: status, Summary: summary, Source: source})
	}

	addScalarCheck("API Server 可达性", "vector(1)", "prometheus", func(value float64) (string, string) {
		if value >= 1 {
			return statusHealthy, "VictoriaMetrics 查询正常，监控 API 可访问"
		}
		return statusUnknown, "VictoriaMetrics 未返回可用结果"
	})
	addScalarCheck("Node Ready 状态", "count(kube_node_status_condition{condition=\"Ready\",status=\"true\"} == 1)", "prometheus", func(value float64) (string, string) {
		if value <= 0 {
			return statusAttention, "未识别到 Ready 节点"
		}
		return statusHealthy, fmt.Sprintf("当前识别到 %.0f 个 Ready 节点", value)
	})
	addScalarCheck("Namespace 状态", fmt.Sprintf("kube_namespace_status_phase{namespace=%q,phase=\"Active\"}", req.Namespace), "prometheus", func(value float64) (string, string) {
		if value >= 1 {
			return statusHealthy, fmt.Sprintf("命名空间 %s 处于 Active 状态", req.Namespace)
		}
		return statusAttention, fmt.Sprintf("命名空间 %s 未返回 Active 指标", req.Namespace)
	})

	desiredReplicas, desiredErr := queryPrometheusScalar(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, fmt.Sprintf("sum(kube_deployment_spec_replicas{namespace=%q})", req.Namespace))
	availableReplicas, availErr := queryPrometheusScalar(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, fmt.Sprintf("sum(kube_deployment_status_replicas_available{namespace=%q})", req.Namespace))
	if desiredErr == nil && availErr == nil {
		status := statusHealthy
		if availableReplicas <= 0 {
			status = statusUnhealthy
		} else if availableReplicas < desiredReplicas {
			status = statusAttention
		}
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "核心工作负载副本数",
			Status:  status,
			Summary: fmt.Sprintf("Deployment 期望副本 %.0f，可用副本 %.0f", desiredReplicas, availableReplicas),
			Source:  "prometheus",
		})
	}

	pvcBound, pvcErr := queryPrometheusScalar(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, fmt.Sprintf("count(kube_persistentvolumeclaim_status_phase{namespace=%q,phase=\"Bound\"} == 1)", req.Namespace))
	if pvcErr == nil {
		status := statusHealthy
		if pvcBound <= 0 {
			status = statusAttention
		}
		data.ClusterChecks = append(data.ClusterChecks, CheckItem{
			Item:    "PVC 状态",
			Status:  status,
			Summary: fmt.Sprintf("已绑定 PVC 数量 %.0f", pvcBound),
			Source:  "prometheus",
		})
	}

	c.appendPrometheusResourceMetrics(ctx, client, baseURL, req.Namespace, &data)
	c.appendPrometheusServiceStatus(ctx, client, baseURL, req.Namespace, &data)
	c.appendPrometheusDetailedMetrics(ctx, client, baseURL, &data)

	return data, nil
}

func (c *Collector) appendPrometheusResourceMetrics(ctx context.Context, client *http.Client, baseURL, namespace string, data *prometheusData) {
	if data == nil {
		return
	}

	queries := []struct {
		Item      string
		Expr      string
		Threshold string
		Format    func(float64) string
		Evaluate  func(float64) string
		Note      string
	}{
		{
			Item:      "CPU 使用率",
			Expr:      "100 * (1 - avg(rate(node_cpu_seconds_total{mode=\"idle\"}[5m])))",
			Threshold: ">80% 关注",
			Format:    func(value float64) string { return fmt.Sprintf("%.2f%%", value) },
			Evaluate:  usageStatus,
			Note:      "基于 node exporter 空闲 CPU 反算得到",
		},
		{
			Item:      "内存使用率",
			Expr:      "100 * (1 - (sum(node_memory_MemAvailable_bytes) / sum(node_memory_MemTotal_bytes)))",
			Threshold: ">80% 关注",
			Format:    func(value float64) string { return fmt.Sprintf("%.2f%%", value) },
			Evaluate:  usageStatus,
			Note:      "基于 node exporter 可用内存与总内存计算",
		},
		{
			Item:      "磁盘使用率",
			Expr:      "100 * (1 - (sum(node_filesystem_avail_bytes{fstype!~\"tmpfs|overlay\"}) / sum(node_filesystem_size_bytes{fstype!~\"tmpfs|overlay\"})))",
			Threshold: ">85% 关注",
			Format:    func(value float64) string { return fmt.Sprintf("%.2f%%", value) },
			Evaluate: func(value float64) string {
				if value >= 95 {
					return statusUnhealthy
				}
				if value >= 85 {
					return statusAttention
				}
				return statusHealthy
			},
			Note: "基于 node exporter 文件系统剩余空间计算",
		},
		{
			Item:      "Pod 重启次数（24h）",
			Expr:      fmt.Sprintf("sum(increase(kube_pod_container_status_restarts_total{namespace=%q}[24h]))", namespace),
			Threshold: "持续增长需排查",
			Format:    func(value float64) string { return fmt.Sprintf("%.0f 次", value) },
			Evaluate: func(value float64) string {
				if value > 20 {
					return statusUnhealthy
				}
				if value > 0 {
					return statusAttention
				}
				return statusHealthy
			},
			Note: "用于识别近 24 小时内的重启波动",
		},
	}

	for _, query := range queries {
		value, err := queryPrometheusScalar(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, query.Expr)
		if err != nil {
			data.ResourceMetrics = append(data.ResourceMetrics, MetricItem{
				Item:      query.Item,
				Current:   "-",
				Threshold: query.Threshold,
				Status:    statusUnknown,
				Source:    "prometheus",
				Note:      "VictoriaMetrics 查询失败：" + err.Error(),
			})
			continue
		}

		data.ResourceMetrics = append(data.ResourceMetrics, MetricItem{
			Item:      query.Item,
			Current:   query.Format(value),
			Threshold: query.Threshold,
			Status:    query.Evaluate(value),
			Source:    "prometheus",
			Note:      query.Note,
		})
	}
}

func (c *Collector) appendPrometheusServiceStatus(ctx context.Context, client *http.Client, baseURL, namespace string, data *prometheusData) {
	if data == nil {
		return
	}

	job := firstNonEmpty(c.cfg.Inspect.MicroserviceJob, "spring-boot-microservices")
	totalRows, totalErr := queryPrometheusVector(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, fmt.Sprintf("count by (app) (up{job=%q, namespace=%q})", job, namespace))
	availableRows, availErr := queryPrometheusVector(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, fmt.Sprintf("sum by (app) (up{job=%q, namespace=%q})", job, namespace))
	if totalErr == nil && availErr == nil {
		availableByApp := make(map[string]int, len(availableRows))
		for _, row := range availableRows {
			availableByApp[row.Labels["app"]] = int(row.Value)
		}

		for _, row := range totalRows {
			appName := strings.TrimSpace(row.Labels["app"])
			if appName == "" {
				continue
			}

			desired := int(row.Value)
			available := availableByApp[appName]
			item := WorkloadStatus{
				Name:      appName,
				Desired:   desired,
				Available: available,
				Status:    availabilityStatus(desired, available),
				Summary:   fmt.Sprintf("up 指标识别到 %d/%d 个可用实例", available, desired),
				Source:    "prometheus",
			}

			if c.isMiddlewareWorkload(appName, row.Labels) {
				data.Middleware = append(data.Middleware, item)
				continue
			}
			data.Microservices = append(data.Microservices, item)
		}
	}

	middlewareApps := c.middlewareApps()
	if len(middlewareApps) > 0 {
		names := make([]string, 0, len(c.cfg.Inspect.MiddlewareApps))
		for _, name := range middlewareApps {
			name = strings.TrimSpace(name)
			if name != "" {
				names = append(names, regexpQuote(name))
			}
		}
		if len(names) > 0 {
			pattern := strings.Join(names, "|")
			desiredRows, desiredErr := queryPrometheusVector(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, fmt.Sprintf("sum by (deployment) (kube_deployment_spec_replicas{namespace=%q, deployment=~%q})", namespace, pattern))
			availableRows, availErr := queryPrometheusVector(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, fmt.Sprintf("sum by (deployment) (kube_deployment_status_replicas_available{namespace=%q, deployment=~%q})", namespace, pattern))
			if desiredErr == nil && availErr == nil {
				availableByDeployment := make(map[string]int, len(availableRows))
				for _, row := range availableRows {
					availableByDeployment[row.Labels["deployment"]] = int(row.Value)
				}
				for _, row := range desiredRows {
					name := strings.TrimSpace(row.Labels["deployment"])
					if name == "" {
						continue
					}
					if containsWorkload(data.Middleware, name) {
						continue
					}
					desired := int(row.Value)
					available := availableByDeployment[name]
					data.Middleware = append(data.Middleware, WorkloadStatus{
						Name:      name,
						Desired:   desired,
						Available: available,
						Status:    availabilityStatus(desired, available),
						Summary:   fmt.Sprintf("Deployment 副本 %d/%d 可用", available, desired),
						Source:    "prometheus",
					})
				}
			}
		}
	}
}

func applyPrometheusData(report *InspectionReport, data prometheusData) {
	if report == nil {
		return
	}

	report.ClusterChecks = mergeCheckItems(report.ClusterChecks, data.ClusterChecks)
	report.ResourceMetrics = mergeMetricItems(report.ResourceMetrics, data.ResourceMetrics)
	report.Nodes = mergeNodes(report.Nodes, data.Nodes)
	report.ClusterComponents = enrichWorkloadsWithPrometheus(report.ClusterComponents, data.PodUsage, data.PVCUsage)
	report.Microservices = mergeWorkloads(report.Microservices, data.Microservices)
	report.Middleware = mergeWorkloads(report.Middleware, data.Middleware)
	report.Microservices = enrichWorkloadsWithPrometheus(report.Microservices, data.PodUsage, data.PVCUsage)
	report.Middleware = enrichWorkloadsWithPrometheus(report.Middleware, data.PodUsage, data.PVCUsage)
}

func (c *Collector) collectEndpointProbes(ctx context.Context) []ComponentStatus {
	if c == nil || c.cfg == nil {
		return nil
	}

	endpoints := c.componentEndpoints()
	statuses := make([]ComponentStatus, 0, len(endpoints))
	for _, endpoint := range endpoints {
		item := ComponentStatus{
			Category: firstNonEmpty(endpoint.Category, "monitoring"),
			Name:     endpoint.Name,
			Status:   statusUnknown,
			Source:   "http_probe",
			Summary:  "未执行探测",
		}

		client, err := c.newHTTPClient(firstNonEmpty(endpoint.Timeout, "3s"), endpoint.SkipTLSVerify, endpoint.CAFile)
		if err != nil {
			item.Summary = "探针客户端初始化失败：" + err.Error()
			statuses = append(statuses, item)
			continue
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.URL, nil)
		if err != nil {
			item.Summary = "创建探针请求失败：" + err.Error()
			statuses = append(statuses, item)
			continue
		}

		resp, err := client.Do(req)
		if err != nil {
			item.Summary = "HTTP 探测失败：" + err.Error()
			statuses = append(statuses, item)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		_ = resp.Body.Close()

		expectStatus := endpoint.ExpectStatus
		if expectStatus == 0 {
			expectStatus = http.StatusOK
		}

		if resp.StatusCode != expectStatus {
			item.Status = statusUnhealthy
			item.Summary = fmt.Sprintf("HTTP 状态码 %d，不符合预期 %d", resp.StatusCode, expectStatus)
			statuses = append(statuses, item)
			continue
		}

		if strings.TrimSpace(endpoint.ContainsText) != "" && !strings.Contains(string(body), endpoint.ContainsText) {
			item.Status = statusAttention
			item.Summary = "HTTP 返回正常，但响应体未包含期望关键字"
			statuses = append(statuses, item)
			continue
		}

		item.Status = statusHealthy
		item.Summary = fmt.Sprintf("HTTP 探测正常，状态码 %d", resp.StatusCode)
		statuses = append(statuses, item)
	}

	return statuses
}

func applyEndpointProbes(report *InspectionReport, statuses []ComponentStatus) {
	if report == nil || len(statuses) == 0 {
		return
	}

	report.MonitoringComponents = mergeComponents(report.MonitoringComponents, statuses)
}

func (c *Collector) collectLokiLogs(ctx context.Context, req normalizedRequest) ([]LogEntry, error) {
	if c == nil || c.cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	baseURL := firstNonEmpty(c.cfg.Inspect.Loki.URL, "http://loki.logging:3100")
	if strings.TrimSpace(baseURL) == "" {
		return nil, fmt.Errorf("loki url is empty")
	}

	client, err := c.newHTTPClient(firstNonEmpty(c.cfg.Inspect.Loki.Timeout, "5s"), c.cfg.Inspect.Loki.InsecureSkipVerify, c.cfg.Inspect.Loki.CAFile)
	if err != nil {
		return nil, err
	}

	query := fmt.Sprintf("{namespace=%q} |~ \"(?i)(error|exception|failed|timeout)\"", req.Namespace)
	return queryLokiLogs(ctx, client, baseURL, c.cfg.Inspect.Loki.BearerToken, query, req.Start.UTC(), req.End.UTC(), 10)
}
