package impl

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
)

const (
	statusHealthy   = "正常"
	statusAttention = "关注"
	statusUnhealthy = "异常"
	statusUnknown   = "未知"
)

type Collector struct {
	cfg        *config.Config
	logger     *logging.Logger
	httpClient *http.Client
}

func NewCollector(cfg *config.Config, logger *logging.Logger) *Collector {
	if logger == nil {
		logger = logging.Default()
	}

	return &Collector{
		cfg:        cfg,
		logger:     logger,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *Collector) ListNamespaces(ctx context.Context) ([]string, error) {
	var errs []string

	if namespaces, err := c.listNamespacesByKubectl(ctx); err == nil && len(namespaces) > 0 {
		return namespaces, nil
	} else if err != nil {
		errs = append(errs, "kubectl="+err.Error())
	}

	if namespaces, err := c.listNamespacesByKubernetesAPI(ctx); err == nil && len(namespaces) > 0 {
		return namespaces, nil
	} else if err != nil {
		errs = append(errs, "kubernetes="+err.Error())
	}

	if len(errs) == 0 {
		return nil, nil
	}
	return nil, fmt.Errorf(strings.Join(errs, "; "))
}

func (c *Collector) TestConnection(ctx context.Context, target string) (string, error) {
	if c == nil || c.cfg == nil {
		return "", fmt.Errorf("config is required")
	}

	req := normalizedRequest{
		Namespace: firstNonEmpty(strings.TrimSpace(c.cfg.Inspect.DefaultNamespace), "default"),
		Start:     time.Now().UTC().Add(-1 * time.Hour),
		End:       time.Now().UTC(),
	}

	switch strings.ToLower(strings.TrimSpace(target)) {
	case "prometheus":
		baseURL := firstNonEmpty(strings.TrimSpace(c.cfg.Inspect.Prometheus.URL), "http://victoria-metrics.logging:8428")
		client, err := c.newHTTPClient(firstNonEmpty(c.cfg.Inspect.Prometheus.Timeout, "5s"), c.cfg.Inspect.Prometheus.InsecureSkipVerify, c.cfg.Inspect.Prometheus.CAFile)
		if err != nil {
			return "", err
		}
		value, err := queryPrometheusScalar(ctx, client, baseURL, c.cfg.Inspect.Prometheus.BearerToken, "vector(1)")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("VictoriaMetrics 连接成功，探测值 %.0f", value), nil
	case "loki":
		baseURL := firstNonEmpty(strings.TrimSpace(c.cfg.Inspect.Loki.URL), "http://loki.logging:3100")
		client, err := c.newHTTPClient(firstNonEmpty(c.cfg.Inspect.Loki.Timeout, "5s"), c.cfg.Inspect.Loki.InsecureSkipVerify, c.cfg.Inspect.Loki.CAFile)
		if err != nil {
			return "", err
		}
		logs, err := queryLokiLogs(ctx, client, baseURL, c.cfg.Inspect.Loki.BearerToken, fmt.Sprintf("{namespace=%q}", req.Namespace), req.Start, req.End, 1)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Loki 连接成功，返回 %d 条日志样本。", len(logs)), nil
	case "kubernetes":
		data, err := c.collectKubernetes(ctx, req)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Kubernetes API 连接成功，检查项 %d，业务服务 %d，中间件 %d。", len(data.ClusterChecks), len(data.Microservices), len(data.Middleware)), nil
	default:
		return "", fmt.Errorf("unsupported connection target %q", target)
	}
}

func (c *Collector) Collect(ctx context.Context, req GenerateRequest) (InspectionReport, error) {
	if c == nil {
		return InspectionReport{}, fmt.Errorf("collector is required")
	}

	normalized := c.normalizeRequest(req)
	report := InspectionReport{
		ReportID:      buildReportID(normalized),
		ClusterName:   c.clusterName(),
		Namespace:     normalized.Namespace,
		GeneratedAt:   time.Now().UTC(),
		PeriodStart:   normalized.Start.UTC(),
		PeriodEnd:     normalized.End.UTC(),
		OverallStatus: statusHealthy,
		Scope:         c.defaultScope(normalized.Namespace),
	}

	localData, err := c.collectLocalHistory(ctx, normalized)
	if err != nil {
		report.FallbackNotes = append(report.FallbackNotes, "本地历史数据读取失败："+err.Error())
	} else {
		applyLocalHistory(&report, localData)
	}

	kubeData, err := c.collectKubernetes(ctx, normalized)
	if err != nil {
		report.FallbackNotes = append(report.FallbackNotes, "Kubernetes 兜底数据获取失败："+err.Error())
	} else {
		applyKubernetesData(&report, kubeData)
	}

	promData, err := c.collectPrometheus(ctx, normalized)
	if err != nil {
		report.FallbackNotes = append(report.FallbackNotes, "VictoriaMetrics 兜底数据获取失败："+err.Error())
	} else {
		applyPrometheusData(&report, promData)
	}

	probeData := c.collectEndpointProbes(ctx)
	applyEndpointProbes(&report, probeData)

	logData, err := c.collectLokiLogs(ctx, normalized)
	if err != nil {
		report.FallbackNotes = append(report.FallbackNotes, "Loki 兜底日志获取失败："+err.Error())
	} else {
		report.RecentLogs = logData
		if len(logData) > 0 {
			report.Summary = append(report.Summary, fmt.Sprintf("已补充 %d 条近期错误日志，便于巡检时快速定位异常。", len(logData)))
		}
	}

	c.reclassifyReportWorkloads(&report)
	report.Summary = appendDefaultSummary(report)
	report.Issues = deduplicateIssues(report.Issues)
	report.OverallStatus = deriveOverallStatus(report)

	return report, nil
}

type normalizedRequest struct {
	Namespace string
	Start     time.Time
	End       time.Time
}

func (c *Collector) normalizeRequest(req GenerateRequest) normalizedRequest {
	namespace := strings.TrimSpace(req.Namespace)
	if namespace == "" && c.cfg != nil {
		namespace = strings.TrimSpace(c.cfg.Inspect.DefaultNamespace)
	}
	if namespace == "" {
		namespace = "project-jitu-uat"
	}

	end := req.End
	if end.IsZero() {
		end = time.Now().UTC()
	}

	start := req.Start
	if start.IsZero() {
		hours := 168
		if c.cfg != nil && c.cfg.Inspect.DefaultWindowHours > 0 {
			hours = c.cfg.Inspect.DefaultWindowHours
		}
		start = end.Add(-time.Duration(hours) * time.Hour)
	}
	if start.After(end) {
		start, end = end.Add(-24*time.Hour), start
	}

	return normalizedRequest{
		Namespace: namespace,
		Start:     start,
		End:       end,
	}
}

func (c *Collector) clusterName() string {
	if c.cfg == nil {
		return "未命名集群"
	}
	return firstNonEmpty(c.cfg.Inspect.ClusterName, c.cfg.Render.Title, "未命名集群")
}

func (c *Collector) defaultScope(namespace string) []ScopeItem {
	return []ScopeItem{
		{Module: "Kubernetes", Target: "Node / Pod / Deployment / PVC", Status: statusUnknown, Summary: "等待资源巡检数据"},
		{Module: "监控套件", Target: "VictoriaMetrics / vmagent / vmalert / Alertmanager / Grafana / Loki / Alert Forwarder", Status: statusUnknown, Summary: "等待监控组件巡检数据"},
		{Module: "微服务", Target: namespace + " 下业务服务", Status: statusUnknown, Summary: "等待业务服务巡检数据"},
		{Module: "中间件", Target: "Nginx / Apollo / RabbitMQ / XXL-Job / Zookeeper / ZKUI / Storm", Status: statusUnknown, Summary: "等待中间件巡检数据"},
	}
}

func (c *Collector) middlewareApps() []string {
	defaults := []string{
		"nginx",
		"nacos",
		"apollo",
		"redis",
		"redis-exporter",
		"rabbitmq",
		"xxljob",
		"xxl-job",
		"xxl-job-admin",
		"zookeeper",
		"zkui",
		"storm",
		"storm-ui",
		"storm-exporter",
		"storm-nimbus",
		"storm-supervisor",
		"nimbus",
		"supervisor",
		"vsftpd",
		"eureka",
	}
	configured := []string(nil)
	if c != nil && c.cfg != nil {
		configured = c.cfg.Inspect.MiddlewareApps
	}
	return uniqueWorkloadNames(append(configured, defaults...))
}

func (c *Collector) isMiddlewareWorkload(name string, labels map[string]string) bool {
	for _, key := range []string{"category", "dimension", "workload_type"} {
		if strings.EqualFold(strings.TrimSpace(labels[key]), "middleware") {
			return true
		}
	}
	if strings.TrimSpace(labels["middleware_type"]) != "" {
		return true
	}

	normalizedName := normalizeWorkloadName(name)
	if normalizedName == "" {
		return false
	}
	for _, candidate := range c.middlewareApps() {
		if workloadNameMatches(normalizedName, normalizeWorkloadName(candidate)) {
			return true
		}
	}
	return false
}

func (c *Collector) reclassifyReportWorkloads(report *InspectionReport) {
	if report == nil {
		return
	}
	middleware := append([]WorkloadStatus(nil), report.Middleware...)
	microservices := make([]WorkloadStatus, 0, len(report.Microservices))
	for _, item := range report.Microservices {
		if c.isMiddlewareWorkload(item.Name, item.Labels) || containsWorkload(middleware, item.Name) {
			middleware = mergeWorkloads(middleware, []WorkloadStatus{item})
			continue
		}
		microservices = mergeWorkloads(microservices, []WorkloadStatus{item})
	}
	report.Middleware = middleware
	report.Microservices = microservices
}

func normalizeWorkloadName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.NewReplacer("_", "-", ".", "-").Replace(value)
}

func workloadNameMatches(name, candidate string) bool {
	if name == "" || candidate == "" {
		return false
	}
	return name == candidate || strings.HasPrefix(name, candidate+"-") || strings.HasSuffix(name, "-"+candidate) || strings.Contains(name, "-"+candidate+"-")
}

func uniqueWorkloadNames(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = normalizeWorkloadName(value)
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

func (c *Collector) componentEndpoints() []config.InspectEndpointConfig {
	if c != nil && len(c.cfg.Inspect.ComponentEndpoints) > 0 {
		return c.cfg.Inspect.ComponentEndpoints
	}

	return []config.InspectEndpointConfig{
		{
			Category:     "monitoring",
			Name:         "Alert Forwarder",
			URL:          "http://127.0.0.1:8080/healthz",
			Timeout:      "3s",
			ExpectStatus: 200,
		},
		{
			Category:     "monitoring",
			Name:         "VictoriaMetrics",
			URL:          "http://victoria-metrics.logging:8428/health",
			Timeout:      "3s",
			ExpectStatus: 200,
		},
		{
			Category:     "monitoring",
			Name:         "Alertmanager",
			URL:          "http://alertmanager.logging:9093/-/healthy",
			Timeout:      "3s",
			ExpectStatus: 200,
		},
		{
			Category:     "monitoring",
			Name:         "Grafana",
			URL:          "http://grafana.logging:3000/api/health",
			Timeout:      "3s",
			ExpectStatus: 200,
		},
		{
			Category:     "monitoring",
			Name:         "Loki",
			URL:          "http://loki.logging:3100/ready",
			Timeout:      "3s",
			ExpectStatus: 200,
		},
	}
}
