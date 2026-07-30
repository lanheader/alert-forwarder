package inspection

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"alert-forwarder/internal/config"
	"alert-forwarder/internal/logging"
	"alert-forwarder/internal/storage"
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

type localHistoryData struct {
	AlertSummary AlertSummary
	Apps         map[string]WorkloadStatus
	Issues       []IssueItem
}

func (c *Collector) collectLocalHistory(ctx context.Context, req normalizedRequest) (localHistoryData, error) {
	if c == nil || c.cfg == nil {
		return localHistoryData{}, fmt.Errorf("config is required")
	}

	sqlitePath := strings.TrimSpace(c.cfg.Storage.SQLitePath)
	if sqlitePath == "" {
		return localHistoryData{}, fmt.Errorf("storage.sqlite_path is required")
	}

	db, err := storage.OpenSQLite(sqlitePath)
	if err != nil {
		return localHistoryData{}, fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	if err := storage.Migrate(db); err != nil {
		return localHistoryData{}, fmt.Errorf("migrate sqlite: %w", err)
	}

	data := localHistoryData{
		Apps: make(map[string]WorkloadStatus),
	}

	if err := c.queryLocalAlertCounts(ctx, db, req, &data.AlertSummary); err != nil {
		return localHistoryData{}, err
	}
	if err := c.queryLocalTopRules(ctx, db, req, &data.AlertSummary); err != nil {
		return localHistoryData{}, err
	}
	if err := c.queryLocalHighlightedAlerts(ctx, db, req, &data.AlertSummary, data.Apps, &data.Issues); err != nil {
		return localHistoryData{}, err
	}

	return data, nil
}

func (c *Collector) queryLocalAlertCounts(ctx context.Context, db *sql.DB, req normalizedRequest, summary *AlertSummary) error {
	if summary == nil {
		return nil
	}

	row := db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			SUM(CASE WHEN status = 'firing' THEN 1 ELSE 0 END),
			SUM(CASE WHEN status = 'resolved' THEN 1 ELSE 0 END)
		FROM alert_events
		WHERE created_at >= ? AND created_at < ? AND (? = '' OR namespace = ?)
	`, req.Start.UTC(), req.End.UTC(), req.Namespace, req.Namespace)

	var firing sql.NullInt64
	var resolved sql.NullInt64
	if err := row.Scan(&summary.TotalAlerts, &firing, &resolved); err != nil {
		return fmt.Errorf("query local alert counts: %w", err)
	}
	if firing.Valid {
		summary.FiringAlerts = int(firing.Int64)
	}
	if resolved.Valid {
		summary.ResolvedAlerts = int(resolved.Int64)
	}
	return nil
}

func (c *Collector) queryLocalTopRules(ctx context.Context, db *sql.DB, req normalizedRequest, summary *AlertSummary) error {
	rows, err := db.QueryContext(ctx, `
		SELECT COALESCE(alertname, ''), COUNT(*)
		FROM alert_events
		WHERE created_at >= ? AND created_at < ? AND (? = '' OR namespace = ?)
		GROUP BY COALESCE(alertname, '')
		ORDER BY COUNT(*) DESC, COALESCE(alertname, '') ASC
		LIMIT 5
	`, req.Start.UTC(), req.End.UTC(), req.Namespace, req.Namespace)
	if err != nil {
		return fmt.Errorf("query local top rules: %w", err)
	}
	defer rows.Close()

	summary.TopRules = make([]AlertRuleCount, 0, 5)
	for rows.Next() {
		var item AlertRuleCount
		if err := rows.Scan(&item.RuleName, &item.Count); err != nil {
			return fmt.Errorf("scan local top rule: %w", err)
		}
		if strings.TrimSpace(item.RuleName) == "" {
			item.RuleName = "未命名规则"
		}
		summary.TopRules = append(summary.TopRules, item)
	}
	return rows.Err()
}

func (c *Collector) queryLocalHighlightedAlerts(
	ctx context.Context,
	db *sql.DB,
	req normalizedRequest,
	summary *AlertSummary,
	apps map[string]WorkloadStatus,
	issues *[]IssueItem,
) error {
	rows, err := db.QueryContext(ctx, `
		SELECT
			COALESCE(alertname, ''),
			COALESCE(level, ''),
			COALESCE(status, ''),
			COALESCE(namespace, ''),
			COALESCE(app, ''),
			COALESCE(summary, ''),
			MAX(created_at) AS updated_at,
			MIN(COALESCE(starts_at, created_at)) AS started_at
		FROM alert_events
		WHERE created_at >= ? AND created_at < ? AND (? = '' OR namespace = ?)
		GROUP BY COALESCE(alertname, ''), COALESCE(level, ''), COALESCE(status, ''), COALESCE(namespace, ''), COALESCE(app, ''), COALESCE(summary, '')
		ORDER BY CASE WHEN status = 'firing' THEN 0 ELSE 1 END, updated_at DESC
		LIMIT 10
	`, req.Start.UTC(), req.End.UTC(), req.Namespace, req.Namespace)
	if err != nil {
		return fmt.Errorf("query local highlighted alerts: %w", err)
	}
	defer rows.Close()

	summary.HighlightedRows = make([]AlertHighlight, 0, 10)
	for rows.Next() {
		var item AlertHighlight
		var updatedAtRaw sql.NullString
		var startedAtRaw sql.NullString
		if err := rows.Scan(
			&item.AlertName,
			&item.Level,
			&item.Status,
			&item.Namespace,
			&item.App,
			&item.Summary,
			&updatedAtRaw,
			&startedAtRaw,
		); err != nil {
			return fmt.Errorf("scan local highlighted alert: %w", err)
		}
		item.UpdatedAt = parseSQLiteTimeString(updatedAtRaw.String)
		item.StartedAt = parseSQLiteTimeString(startedAtRaw.String)
		item.AlertName = firstNonEmpty(item.AlertName, "未命名告警")
		item.Advice = defaultAdvice(item.AlertName, item.Status)
		summary.HighlightedRows = append(summary.HighlightedRows, item)

		if strings.TrimSpace(item.App) != "" {
			status := statusHealthy
			if strings.EqualFold(item.Status, "firing") {
				status = statusUnhealthy
			} else if strings.EqualFold(item.Level, "warning") {
				status = statusAttention
			}

			current := apps[item.App]
			current.Name = item.App
			current.Status = worseStatus(current.Status, status)
			current.Summary = mergeSummary(current.Summary, item.Summary)
			current.LastAlertStatus = item.Status
			current.Source = firstNonEmpty(current.Source, "local_history")
			apps[item.App] = current
		}

		if strings.EqualFold(item.Status, "firing") {
			*issues = append(*issues, IssueItem{
				Title:       item.AlertName,
				ImpactScope: strings.TrimSpace(firstNonEmpty(item.Namespace+" / "+item.App, item.Namespace, item.App, "告警链路")),
				Status:      "待处理",
				Advice:      item.Advice,
				Source:      "local_history",
			})
		}
	}

	return rows.Err()
}

func applyLocalHistory(report *InspectionReport, data localHistoryData) {
	if report == nil {
		return
	}

	report.AlertSummary = data.AlertSummary
	localApps := make([]WorkloadStatus, 0, len(data.Apps))
	for _, item := range data.Apps {
		localApps = append(localApps, item)
	}
	report.Microservices = mergeWorkloads(report.Microservices, localApps)
	report.Issues = append(report.Issues, data.Issues...)

	if len(data.Apps) == 0 {
		report.FallbackNotes = append(report.FallbackNotes, "本地历史未识别到业务应用名称，后续将优先依赖 VictoriaMetrics 采集数据。")
	}
}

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

func appendDefaultSummary(report InspectionReport) []string {
	summary := make([]string, 0, 6)
	if report.AlertSummary.TotalAlerts > 0 {
		summary = append(summary, fmt.Sprintf("巡检周期内共识别到 %d 条告警，其中未恢复 %d 条、已恢复 %d 条。", report.AlertSummary.TotalAlerts, report.AlertSummary.FiringAlerts, report.AlertSummary.ResolvedAlerts))
	}
	if countByStatus(report.MonitoringComponents, statusUnhealthy) > 0 {
		summary = append(summary, fmt.Sprintf("监控组件中有 %d 项探测结果异常。", countByStatus(report.MonitoringComponents, statusUnhealthy)))
	}
	if len(report.Microservices) > 0 {
		summary = append(summary, fmt.Sprintf("已识别 %d 个业务微服务巡检对象。", len(report.Microservices)))
	}
	if len(report.Nodes) > 0 || len(report.ClusterComponents) > 0 {
		summary = append(summary, fmt.Sprintf("已检查 %d 个集群节点和 %d 个集群组件。", len(report.Nodes), len(report.ClusterComponents)))
	}
	if len(report.Middleware) > 0 {
		summary = append(summary, fmt.Sprintf("已识别 %d 个中间件巡检对象。", len(report.Middleware)))
	}
	if len(report.RecentLogs) == 0 {
		summary = append(summary, "本次巡检未拉取到近期错误日志，建议确认 Loki 数据源配置或命名空间标签。")
	}
	if len(summary) == 0 {
		summary = append(summary, "当前可采集数据较少，报告以基础巡检结构和已知历史数据为主。")
	}
	return summary
}

func deriveOverallStatus(report InspectionReport) string {
	status := statusHealthy

	for _, item := range report.ClusterChecks {
		status = worseStatus(status, item.Status)
	}
	for _, item := range report.ResourceMetrics {
		status = worseStatus(status, item.Status)
	}
	for _, item := range report.MonitoringComponents {
		status = worseStatus(status, item.Status)
	}
	for _, item := range report.Nodes {
		status = worseStatus(status, item.Status)
	}
	for _, item := range report.ClusterComponents {
		status = worseStatus(status, item.Status)
	}
	for _, item := range report.Microservices {
		status = worseStatus(status, item.Status)
	}
	for _, item := range report.Middleware {
		status = worseStatus(status, item.Status)
	}
	if len(report.Issues) > 0 && status == statusHealthy {
		status = statusAttention
	}
	if status == "" {
		return statusUnknown
	}
	return status
}

func worseStatus(current, next string) string {
	score := map[string]int{
		statusHealthy:   0,
		statusUnknown:   1,
		statusAttention: 2,
		statusUnhealthy: 3,
	}
	if score[next] > score[current] {
		return next
	}
	if current == "" {
		return next
	}
	return current
}

func availabilityStatus(desired, available int) string {
	switch {
	case desired <= 0 && available <= 0:
		return statusUnknown
	case available <= 0:
		return statusUnhealthy
	case available < desired:
		return statusAttention
	default:
		return statusHealthy
	}
}

func usageStatus(value float64) string {
	switch {
	case value >= 95:
		return statusUnhealthy
	case value >= 80:
		return statusAttention
	default:
		return statusHealthy
	}
}

func defaultAdvice(alertName, status string) string {
	name := strings.ToLower(strings.TrimSpace(alertName))
	switch {
	case strings.Contains(name, "instancedown"):
		return "检查实例探针、容器日志和网络连通性。"
	case strings.Contains(name, "noreadyreplicas"):
		return "检查 Deployment 副本状态、调度事件与镜像启动情况。"
	case strings.Contains(name, "restart"):
		return "检查容器重启原因、最近变更和资源限制。"
	default:
		if strings.EqualFold(status, "firing") {
			return "建议结合监控指标、事件和日志进一步定位根因。"
		}
		return "建议继续观察并确认告警已稳定恢复。"
	}
}

func buildReportID(req normalizedRequest) string {
	return fmt.Sprintf("INSPECT-%s-%s", req.Namespace, time.Now().UTC().Format("20060102150405"))
}

func mergeSummary(current, next string) string {
	current = strings.TrimSpace(current)
	next = strings.TrimSpace(next)
	switch {
	case current == "":
		return next
	case next == "":
		return current
	case strings.Contains(current, next):
		return current
	default:
		return current + "；" + next
	}
}

func countByStatus(items []ComponentStatus, target string) int {
	count := 0
	for _, item := range items {
		if item.Status == target {
			count++
		}
	}
	return count
}

func mergeCheckItems(base, extra []CheckItem) []CheckItem {
	if len(base) == 0 {
		return append([]CheckItem(nil), extra...)
	}
	if len(extra) == 0 {
		return base
	}
	merged := append([]CheckItem(nil), base...)
	byItem := make(map[string]int, len(merged))
	for idx, item := range merged {
		byItem[item.Item] = idx
	}
	for _, item := range extra {
		if idx, ok := byItem[item.Item]; ok {
			merged[idx] = item
			continue
		}
		merged = append(merged, item)
	}
	return merged
}

func mergeMetricItems(base, extra []MetricItem) []MetricItem {
	if len(base) == 0 {
		return append([]MetricItem(nil), extra...)
	}
	merged := append([]MetricItem(nil), base...)
	byItem := make(map[string]int, len(merged))
	for idx, item := range merged {
		byItem[item.Item] = idx
	}
	for _, item := range extra {
		if idx, ok := byItem[item.Item]; ok {
			merged[idx] = item
			continue
		}
		merged = append(merged, item)
	}
	return merged
}

func mergeComponents(base, extra []ComponentStatus) []ComponentStatus {
	if len(base) == 0 {
		return append([]ComponentStatus(nil), extra...)
	}
	merged := append([]ComponentStatus(nil), base...)
	byName := make(map[string]int, len(merged))
	for idx, item := range merged {
		byName[item.Name] = idx
	}
	for _, item := range extra {
		if idx, ok := byName[item.Name]; ok {
			merged[idx] = item
			continue
		}
		merged = append(merged, item)
	}
	return merged
}

func mergeNodes(base, extra []NodeStatus) []NodeStatus {
	merged := append([]NodeStatus(nil), base...)
	byName := make(map[string]int, len(merged))
	for idx, item := range merged {
		byName[item.Name] = idx
	}
	for _, item := range extra {
		if idx, ok := byName[item.Name]; ok {
			current := merged[idx]
			if item.KubeletVersion != "" {
				current.KubeletVersion = item.KubeletVersion
			}
			if item.PodCount > 0 {
				current.PodCount = item.PodCount
			}
			if item.CPUCapacityCores > 0 {
				current.CPUCapacityCores = item.CPUCapacityCores
			}
			if item.CPUUsagePercent > 0 {
				current.CPUUsagePercent = item.CPUUsagePercent
			}
			if item.MemoryCapacityBytes > 0 {
				current.MemoryCapacityBytes = item.MemoryCapacityBytes
			}
			if item.MemoryUsageBytes > 0 {
				current.MemoryUsageBytes = item.MemoryUsageBytes
			}
			if item.MemoryUsagePercent > 0 {
				current.MemoryUsagePercent = item.MemoryUsagePercent
			}
			if item.DiskCapacityBytes > 0 {
				current.DiskCapacityBytes = item.DiskCapacityBytes
			}
			if item.DiskUsageBytes > 0 {
				current.DiskUsageBytes = item.DiskUsageBytes
			}
			if item.DiskUsagePercent > 0 {
				current.DiskUsagePercent = item.DiskUsagePercent
			}
			if !item.BootTime.IsZero() {
				current.BootTime = item.BootTime
				current.Uptime = item.Uptime
			}
			current.Status = worseStatus(current.Status, item.Status)
			current.Source = mergeSources(current.Source, item.Source)
			merged[idx] = current
			continue
		}
		byName[item.Name] = len(merged)
		merged = append(merged, item)
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].Name < merged[j].Name })
	return merged
}

func mergeWorkloads(base []WorkloadStatus, extra []WorkloadStatus) []WorkloadStatus {
	if len(base) == 0 {
		sortWorkloads(extra)
		return append([]WorkloadStatus(nil), extra...)
	}
	merged := append([]WorkloadStatus(nil), base...)
	byName := make(map[string]int, len(merged))
	for idx, item := range merged {
		byName[item.Name] = idx
	}
	for _, item := range extra {
		if idx, ok := byName[item.Name]; ok {
			merged[idx] = mergeWorkload(merged[idx], item)
			continue
		}
		merged = append(merged, item)
	}
	sortWorkloads(merged)
	return merged
}

func mergeWorkload(left, right WorkloadStatus) WorkloadStatus {
	merged := left
	if strings.TrimSpace(merged.Name) == "" {
		merged.Name = right.Name
	}
	merged.Namespace = firstNonEmpty(right.Namespace, merged.Namespace)
	merged.Kind = firstNonEmpty(right.Kind, merged.Kind)
	if len(right.Labels) > 0 {
		if merged.Labels == nil {
			merged.Labels = make(map[string]string, len(right.Labels))
		}
		for key, value := range right.Labels {
			merged.Labels[key] = value
		}
	}
	metricsObservation := merged.Kind != "" && right.Kind == "" && strings.EqualFold(strings.TrimSpace(right.Source), "prometheus")
	if right.Desired > 0 && !metricsObservation {
		merged.Desired = right.Desired
	}
	if !metricsObservation && (right.Available > 0 || (right.Desired > 0 && right.Available == 0)) {
		merged.Available = right.Available
	}
	rightStatus := right.Status
	if metricsObservation && right.Available < right.Desired {
		rightStatus = statusAttention
	}
	merged.Status = worseStatus(merged.Status, rightStatus)
	merged.Summary = mergeSummary(merged.Summary, right.Summary)
	merged.Source = mergeSources(merged.Source, right.Source)
	merged.LastAlertStatus = firstNonEmpty(right.LastAlertStatus, merged.LastAlertStatus)
	if right.PodCount > 0 {
		merged.PodCount = right.PodCount
	}
	if len(right.PodNames) > 0 {
		merged.PodNames = append([]string(nil), right.PodNames...)
	}
	if right.RestartCount > 0 {
		merged.RestartCount = right.RestartCount
	}
	if right.LastRestartAt.After(merged.LastRestartAt) {
		merged.LastRestartAt = right.LastRestartAt
		merged.LastRestartReason = right.LastRestartReason
	}
	if right.StartedAt.After(merged.StartedAt) {
		merged.StartedAt = right.StartedAt
		merged.Uptime = right.Uptime
	}
	if right.CPURequestMilli > 0 {
		merged.CPURequestMilli = right.CPURequestMilli
	}
	if right.CPULimitMilli > 0 {
		merged.CPULimitMilli = right.CPULimitMilli
	}
	if right.CPUUsageMilli > 0 {
		merged.CPUUsageMilli = right.CPUUsageMilli
	}
	if right.MemoryRequestBytes > 0 {
		merged.MemoryRequestBytes = right.MemoryRequestBytes
	}
	if right.MemoryLimitBytes > 0 {
		merged.MemoryLimitBytes = right.MemoryLimitBytes
	}
	if right.MemoryUsageBytes > 0 {
		merged.MemoryUsageBytes = right.MemoryUsageBytes
	}
	if len(right.PVCs) > 0 {
		merged.PVCs = append([]PVCUsage(nil), right.PVCs...)
	}
	return merged
}

func mergeSources(left, right string) string {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" {
		return right
	}
	if right == "" || strings.Contains(left, right) {
		return left
	}
	return left + "+" + right
}

func sortWorkloads(items []WorkloadStatus) {
	sort.Slice(items, func(i, j int) bool {
		return items[i].Name < items[j].Name
	})
}

func containsWorkload(items []WorkloadStatus, name string) bool {
	for _, item := range items {
		if item.Name == name {
			return true
		}
	}
	return false
}

func deduplicateIssues(items []IssueItem) []IssueItem {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	result := make([]IssueItem, 0, len(items))
	for _, item := range items {
		key := strings.Join([]string{item.Title, item.ImpactScope, item.Status, item.Advice, item.Source}, "|")
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

func newSet(values ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		set[value] = struct{}{}
	}
	return set
}

func regexpQuote(value string) string {
	replacer := strings.NewReplacer(
		`\\`, `\\\\`,
		`.`, `\.`,
		`+`, `\+`,
		`*`, `\*`,
		`?`, `\?`,
		`^`, `\^`,
		`$`, `\$`,
		`(`, `\(`,
		`)`, `\)`,
		`[`, `\[`,
		`]`, `\]`,
		`{`, `\{`,
		`}`, `\}`,
		`|`, `\|`,
		`-`, `\-`,
	)
	return replacer.Replace(value)
}

type prometheusVectorRow struct {
	Labels map[string]string
	Value  float64
}

func queryPrometheusScalar(ctx context.Context, client *http.Client, baseURL, bearerToken, expr string) (float64, error) {
	rows, resultType, err := queryPrometheus(ctx, client, baseURL, bearerToken, expr)
	if err != nil {
		return 0, err
	}
	switch resultType {
	case "scalar":
		if len(rows) == 0 {
			return 0, nil
		}
		return rows[0].Value, nil
	case "vector":
		if len(rows) == 0 {
			return 0, nil
		}
		return rows[0].Value, nil
	default:
		return 0, fmt.Errorf("unsupported prometheus result type %q", resultType)
	}
}

func queryPrometheusVector(ctx context.Context, client *http.Client, baseURL, bearerToken, expr string) ([]prometheusVectorRow, error) {
	rows, _, err := queryPrometheus(ctx, client, baseURL, bearerToken, expr)
	return rows, err
}

func queryPrometheus(ctx context.Context, client *http.Client, baseURL, bearerToken, expr string) ([]prometheusVectorRow, string, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/") + "/api/v1/query")
	if err != nil {
		return nil, "", fmt.Errorf("parse prometheus url: %w", err)
	}
	query := u.Query()
	query.Set("query", expr)
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", fmt.Errorf("create prometheus request: %w", err)
	}
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("prometheus request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read prometheus response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("prometheus returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var envelope struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			ResultType string          `json:"resultType"`
			Result     json.RawMessage `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, "", fmt.Errorf("decode prometheus response: %w", err)
	}
	if envelope.Status != "success" {
		return nil, "", fmt.Errorf("prometheus query error: %s", firstNonEmpty(envelope.Error, "unknown error"))
	}

	switch envelope.Data.ResultType {
	case "scalar":
		var scalar []any
		if err := json.Unmarshal(envelope.Data.Result, &scalar); err != nil {
			return nil, "", fmt.Errorf("decode prometheus scalar: %w", err)
		}
		if len(scalar) != 2 {
			return nil, "", fmt.Errorf("unexpected prometheus scalar result")
		}
		value, err := parsePrometheusValue(scalar[1])
		if err != nil {
			return nil, "", err
		}
		return []prometheusVectorRow{{Value: value, Labels: map[string]string{}}}, "scalar", nil
	case "vector":
		var result []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
		}
		if err := json.Unmarshal(envelope.Data.Result, &result); err != nil {
			return nil, "", fmt.Errorf("decode prometheus vector: %w", err)
		}
		rows := make([]prometheusVectorRow, 0, len(result))
		for _, item := range result {
			if len(item.Value) != 2 {
				continue
			}
			value, err := parsePrometheusValue(item.Value[1])
			if err != nil {
				return nil, "", err
			}
			rows = append(rows, prometheusVectorRow{Labels: item.Metric, Value: value})
		}
		return rows, "vector", nil
	default:
		return nil, "", fmt.Errorf("unsupported prometheus result type %q", envelope.Data.ResultType)
	}
}

func parsePrometheusValue(value any) (float64, error) {
	switch typed := value.(type) {
	case string:
		parsed, err := strconv.ParseFloat(typed, 64)
		if err != nil {
			return 0, fmt.Errorf("parse prometheus value %q: %w", typed, err)
		}
		return parsed, nil
	case float64:
		return typed, nil
	default:
		return 0, fmt.Errorf("unsupported prometheus value type %T", value)
	}
}

func (c *Collector) kubernetesBearerToken() (string, error) {
	if c != nil && c.cfg != nil {
		if token := strings.TrimSpace(c.cfg.Inspect.Kubernetes.BearerToken); token != "" {
			return token, nil
		}
	}

	tokenPath := "/var/run/secrets/kubernetes.io/serviceaccount/token"
	data, err := os.ReadFile(tokenPath)
	if err == nil {
		if token := strings.TrimSpace(string(data)); token != "" {
			return token, nil
		}
	}

	return "", fmt.Errorf("kubernetes bearer token is empty")
}

func (c *Collector) listNamespacesByKubectl(ctx context.Context) ([]string, error) {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return nil, fmt.Errorf("kubectl not found")
	}

	cmd := exec.CommandContext(ctx, "kubectl", "get", "namespaces", "-o", "json", "--request-timeout=10s")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("run kubectl: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	var resp struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("decode kubectl namespaces: %w", err)
	}

	names := make([]string, 0, len(resp.Items))
	for _, item := range resp.Items {
		name := strings.TrimSpace(item.Metadata.Name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (c *Collector) listNamespacesByKubernetesAPI(ctx context.Context) ([]string, error) {
	if c == nil || c.cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	baseURL := firstNonEmpty(strings.TrimSpace(c.cfg.Inspect.Kubernetes.URL), inClusterKubernetesURL())
	if baseURL == "" {
		return nil, fmt.Errorf("kubernetes apiserver url is empty")
	}

	token, err := c.kubernetesBearerToken()
	if err != nil {
		return nil, err
	}

	client, err := c.newHTTPClient(
		firstNonEmpty(c.cfg.Inspect.Kubernetes.Timeout, "5s"),
		c.cfg.Inspect.Kubernetes.InsecureSkipVerify,
		firstNonEmpty(c.cfg.Inspect.Kubernetes.CAFile, defaultServiceAccountCAFile()),
	)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces", &resp); err != nil {
		return nil, err
	}

	names := make([]string, 0, len(resp.Items))
	for _, item := range resp.Items {
		name := strings.TrimSpace(item.Metadata.Name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func inClusterKubernetesURL() string {
	host := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_HOST"))
	port := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_PORT"))
	if host == "" || port == "" {
		return ""
	}
	return "https://" + host + ":" + port
}

func defaultServiceAccountCAFile() string {
	path := "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

func queryKubernetesJSON(ctx context.Context, client *http.Client, baseURL, bearerToken, path string, out any) error {
	u := strings.TrimRight(baseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("create kubernetes request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("kubernetes request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read kubernetes response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("kubernetes returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode kubernetes response: %w", err)
	}
	return nil
}

func parseSQLiteTimeString(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}

	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05 +0000 UTC",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, raw)
		if err == nil {
			return parsed.UTC()
		}
	}

	return time.Time{}
}

func queryLokiLogs(ctx context.Context, client *http.Client, baseURL, bearerToken, query string, start, end time.Time, limit int) ([]LogEntry, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/") + "/loki/api/v1/query_range")
	if err != nil {
		return nil, fmt.Errorf("parse loki url: %w", err)
	}
	values := u.Query()
	values.Set("query", query)
	values.Set("limit", strconv.Itoa(limit))
	values.Set("direction", "BACKWARD")
	values.Set("start", strconv.FormatInt(start.UnixNano(), 10))
	values.Set("end", strconv.FormatInt(end.UnixNano(), 10))
	u.RawQuery = values.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create loki request: %w", err)
	}
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("loki request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read loki response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("loki returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var envelope struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Stream map[string]string `json:"stream"`
				Values [][]string        `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode loki response: %w", err)
	}
	if envelope.Status != "success" {
		return nil, fmt.Errorf("loki query failed")
	}

	entries := make([]LogEntry, 0, limit)
	for _, stream := range envelope.Data.Result {
		for _, value := range stream.Values {
			if len(value) < 2 {
				continue
			}
			ts, err := strconv.ParseInt(value[0], 10, 64)
			if err != nil {
				continue
			}
			entries = append(entries, LogEntry{
				Time:    time.Unix(0, ts).UTC(),
				Labels:  stream.Stream,
				Message: strings.TrimSpace(value[1]),
				Source:  "loki",
			})
			if len(entries) >= limit {
				return entries, nil
			}
		}
	}

	return entries, nil
}

func (c *Collector) newHTTPClient(timeoutRaw string, insecureSkipVerify bool, caFile string) (*http.Client, error) {
	timeout := 5 * time.Second
	if strings.TrimSpace(timeoutRaw) != "" {
		parsed, err := time.ParseDuration(timeoutRaw)
		if err != nil {
			return nil, fmt.Errorf("parse timeout %q: %w", timeoutRaw, err)
		}
		timeout = parsed
	}

	tlsConfig := &tls.Config{
		InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // 用户显式配置时允许
	}
	if strings.TrimSpace(caFile) != "" {
		pemData, err := os.ReadFile(strings.TrimSpace(caFile))
		if err != nil {
			return nil, fmt.Errorf("read ca_file %s: %w", caFile, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, fmt.Errorf("append ca_file %s failed", caFile)
		}
		tlsConfig.RootCAs = pool
	}

	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
	}, nil
}
