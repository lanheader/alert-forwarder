package api

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"alert-forwarder/internal/apps/inspection"
	"alert-forwarder/internal/config"
)

func buildReportPageViewModel(
	cfg *config.Config,
	username string,
	csrfToken string,
	filters reportFilterInput,
	namespaceOptions []string,
	queryValues map[string][]string,
	data inspection.InspectionReport,
) reportPageViewModel {
	scopeRows := make([]reportScopeRowViewModel, 0, len(data.Scope))
	for _, item := range data.Scope {
		scopeRows = append(scopeRows, reportScopeRowViewModel{
			Module:  item.Module,
			Target:  item.Target,
			Status:  item.Status,
			Summary: item.Summary,
		})
	}

	clusterChecks := make([]reportCheckRowViewModel, 0, len(data.ClusterChecks))
	for _, item := range data.ClusterChecks {
		clusterChecks = append(clusterChecks, reportCheckRowViewModel{
			Item:    item.Item,
			Status:  item.Status,
			Summary: item.Summary,
			Source:  displayReportSource(item.Source),
		})
	}

	resourceMetrics := make([]reportMetricRowViewModel, 0, len(data.ResourceMetrics))
	for _, item := range data.ResourceMetrics {
		resourceMetrics = append(resourceMetrics, reportMetricRowViewModel{
			Item:      item.Item,
			Current:   item.Current,
			Threshold: item.Threshold,
			Status:    item.Status,
			Source:    displayReportSource(item.Source),
			Note:      item.Note,
		})
	}

	monitoring := make([]reportComponentRowViewModel, 0, len(data.MonitoringComponents))
	for _, item := range data.MonitoringComponents {
		monitoring = append(monitoring, reportComponentRowViewModel{
			Category: item.Category,
			Name:     item.Name,
			Status:   item.Status,
			Summary:  item.Summary,
			Source:   displayReportSource(item.Source),
		})
	}

	nodes := make([]reportNodeRowViewModel, 0, len(data.Nodes))
	for _, item := range data.Nodes {
		nodes = append(nodes, reportNodeRowViewModel{
			Name:           item.Name,
			Status:         item.Status,
			KubeletVersion: firstNonEmpty(item.KubeletVersion, "-"),
			PodCount:       item.PodCount,
			Uptime:         firstNonEmpty(item.Uptime, "-"),
			CPU:            fmt.Sprintf("使用 %.1f%%\n容量 %s", item.CPUUsagePercent, formatCPUCores(item.CPUCapacityCores)),
			Memory:         formatCapacityUsage(item.MemoryUsageBytes, item.MemoryCapacityBytes, item.MemoryUsagePercent),
			Disk:           formatCapacityUsage(item.DiskUsageBytes, item.DiskCapacityBytes, item.DiskUsagePercent),
			Source:         displayReportSource(item.Source),
		})
	}

	clusterComponents := buildReportWorkloadRows(data.ClusterComponents)
	microservices := buildReportWorkloadRows(data.Microservices)
	middleware := buildReportWorkloadRows(data.Middleware)

	topRules := make([]reportRuleRowViewModel, 0, len(data.AlertSummary.TopRules))
	for _, item := range data.AlertSummary.TopRules {
		topRules = append(topRules, reportRuleRowViewModel{
			RuleName: item.RuleName,
			Count:    item.Count,
		})
	}

	highlightedAlerts := make([]reportAlertRowViewModel, 0, len(data.AlertSummary.HighlightedRows))
	for _, item := range data.AlertSummary.HighlightedRows {
		highlightedAlerts = append(highlightedAlerts, reportAlertRowViewModel{
			AlertName: item.AlertName,
			Level:     displayLevelText(item.Level),
			Status:    displayStatusText(item.Status),
			StartedAt: formatDisplayTime(item.StartedAt),
			UpdatedAt: formatDisplayTime(item.UpdatedAt),
			Scope:     strings.TrimSpace(firstNonEmpty(item.Namespace+" / "+item.App, item.Namespace, item.App, "-")),
			Summary:   item.Summary,
			Advice:    item.Advice,
		})
	}

	issues := make([]reportIssueRowViewModel, 0, len(data.Issues))
	for _, item := range data.Issues {
		issues = append(issues, reportIssueRowViewModel{
			Title:       item.Title,
			ImpactScope: item.ImpactScope,
			Status:      item.Status,
			Advice:      item.Advice,
			Source:      displayReportSource(item.Source),
		})
	}

	recentLogs := make([]reportLogRowViewModel, 0, len(data.RecentLogs))
	for _, item := range data.RecentLogs {
		recentLogs = append(recentLogs, reportLogRowViewModel{
			Time:    formatDisplayTime(item.Time),
			Labels:  flattenLabels(item.Labels),
			Message: item.Message,
			Source:  displayReportSource(item.Source),
		})
	}

	values := cloneURLValues(queryValues)
	return reportPageViewModel{
		pageShellViewModel: pageShellViewModel{
			Title:       "巡检报告 - Alert Forwarder",
			Heading:     "巡检报告",
			Description: "基于本地历史数据生成巡检报告，并在必要时回退到 VictoriaMetrics、Loki 和组件健康探针补充数据。",
			Username:    username,
			CSRFToken:   csrfToken,
			Navigation:  buildNavigation("/ui/report"),
		},
		Filters:            buildReportFilterViewModel(filters, namespaceOptions),
		HasReport:          true,
		ReportID:           data.ReportID,
		ClusterName:        data.ClusterName,
		Namespace:          data.Namespace,
		GeneratedAt:        formatDisplayTime(data.GeneratedAt),
		PeriodStart:        formatReportDate(data.PeriodStart),
		PeriodEnd:          formatReportDate(data.PeriodEnd),
		OverallStatus:      data.OverallStatus,
		SummaryCards:       buildReportSummaryCards(data),
		Summary:            data.Summary,
		FallbackNotes:      data.FallbackNotes,
		Scope:              scopeRows,
		ClusterChecks:      clusterChecks,
		ResourceMetrics:    resourceMetrics,
		Monitoring:         monitoring,
		Nodes:              nodes,
		ClusterComponents:  clusterComponents,
		Microservices:      microservices,
		Middleware:         middleware,
		TopRules:           topRules,
		HighlightedAlerts:  highlightedAlerts,
		Issues:             issues,
		RecentLogs:         recentLogs,
		MarkdownPreview:    inspection.RenderMarkdown(data),
		ExportMarkdownHref: buildReportExportHref(values, "markdown"),
		ExportJSONHref:     buildReportExportHref(values, "json"),
	}
}

func buildReportSummaryCards(data inspection.InspectionReport) []reportSummaryCardViewModel {
	return []reportSummaryCardViewModel{
		{Label: "总体状态", Value: firstNonEmpty(data.OverallStatus, "未知"), Tone: toneFromStatus(data.OverallStatus)},
		{Label: "集群节点", Value: fmt.Sprintf("%d", len(data.Nodes)), Tone: "info"},
		{Label: "集群组件", Value: fmt.Sprintf("%d", len(data.ClusterComponents)), Tone: "info"},
		{Label: "中间件", Value: fmt.Sprintf("%d", len(data.Middleware)), Tone: "info"},
		{Label: "业务微服务", Value: fmt.Sprintf("%d", len(data.Microservices)), Tone: "info"},
		{Label: "未恢复告警", Value: fmt.Sprintf("%d", data.AlertSummary.FiringAlerts), Tone: toneFromAlertCount(data.AlertSummary.FiringAlerts)},
	}
}

func buildReportWorkloadRows(items []inspection.WorkloadStatus) []reportWorkloadRowViewModel {
	rows := make([]reportWorkloadRowViewModel, 0, len(items))
	for _, item := range items {
		cpuRequestRatio := resourceUsageRatio(item.CPUUsageMilli, item.CPURequestMilli, item.ResourceUsageAvailable)
		cpuLimitRatio := resourceUsageRatio(item.CPUUsageMilli, item.CPULimitMilli, item.ResourceUsageAvailable)
		memoryRequestRatio := resourceUsageRatio(item.MemoryUsageBytes, item.MemoryRequestBytes, item.ResourceUsageAvailable)
		memoryLimitRatio := resourceUsageRatio(item.MemoryUsageBytes, item.MemoryLimitBytes, item.ResourceUsageAvailable)
		rows = append(rows, reportWorkloadRowViewModel{
			Namespace:               firstNonEmpty(item.Namespace, "-"),
			Kind:                    firstNonEmpty(item.Kind, "-"),
			Name:                    item.Name,
			Desired:                 item.Desired,
			Available:               item.Available,
			PodCount:                item.PodCount,
			RestartCount:            item.RestartCount,
			LastRestartAt:           formatDisplayTime(item.LastRestartAt),
			LastRestartReason:       displayRestartReason(item.LastRestartReason),
			Uptime:                  firstNonEmpty(item.Uptime, "-"),
			CPU:                     formatResourceUsage(item.CPUUsageMilli, item.CPURequestMilli, item.CPULimitMilli, true),
			CPUUsage:                formatObservedCPU(item.CPUUsageMilli, item.ResourceUsageAvailable),
			CPUUsageValue:           observedValue(item.CPUUsageMilli, item.ResourceUsageAvailable),
			CPURequest:              formatCPUMilli(item.CPURequestMilli),
			CPURequestValue:         configuredValue(item.CPURequestMilli),
			CPULimit:                formatCPUMilli(item.CPULimitMilli),
			CPULimitValue:           configuredValue(item.CPULimitMilli),
			CPURequestRatio:         formatPercent(cpuRequestRatio),
			CPURequestRatioValue:    cpuRequestRatio,
			CPULimitRatio:           formatPercent(cpuLimitRatio),
			CPULimitRatioValue:      cpuLimitRatio,
			Memory:                  formatResourceUsage(item.MemoryUsageBytes, item.MemoryRequestBytes, item.MemoryLimitBytes, false),
			MemoryUsage:             formatObservedBytes(item.MemoryUsageBytes, item.ResourceUsageAvailable),
			MemoryUsageValue:        observedValue(item.MemoryUsageBytes, item.ResourceUsageAvailable),
			MemoryRequest:           formatByteValue(item.MemoryRequestBytes),
			MemoryRequestValue:      configuredValue(item.MemoryRequestBytes),
			MemoryLimit:             formatByteValue(item.MemoryLimitBytes),
			MemoryLimitValue:        configuredValue(item.MemoryLimitBytes),
			MemoryRequestRatio:      formatPercent(memoryRequestRatio),
			MemoryRequestRatioValue: memoryRequestRatio,
			MemoryLimitRatio:        formatPercent(memoryLimitRatio),
			MemoryLimitRatioValue:   memoryLimitRatio,
			PVC:                     formatPVCUsage(item.PVCs),
			Status:                  item.Status,
			Summary:                 item.Summary,
			Source:                  displayReportSource(item.Source),
		})
	}
	return rows
}

func configuredValue(value float64) *float64 {
	if value <= 0 {
		return nil
	}
	return &value
}

func resourceUsageRatio(used, configured float64, available bool) *float64 {
	if !available || configured <= 0 {
		return nil
	}
	value := 100 * used / configured
	return &value
}

func observedValue(value float64, available bool) *float64 {
	if !available {
		return nil
	}
	return &value
}

func formatObservedCPU(value float64, available bool) string {
	if !available {
		return "-"
	}
	if value <= 0 {
		return "0m"
	}
	if value < 1 {
		return fmt.Sprintf("%.2fm", value)
	}
	if value < 10 {
		return fmt.Sprintf("%.1fm", value)
	}
	return formatCPUMilli(value)
}

func formatObservedBytes(value float64, available bool) string {
	if !available {
		return "-"
	}
	if value <= 0 {
		return "0B"
	}
	return formatByteValue(value)
}

func formatPercent(value *float64) string {
	if value == nil {
		return "-"
	}
	if *value > 0 && *value < 0.1 {
		return fmt.Sprintf("%.2f%%", *value)
	}
	return fmt.Sprintf("%.1f%%", *value)
}

func formatResourceUsage(used, requested, limit float64, cpu bool) string {
	formatter := formatByteValue
	if cpu {
		formatter = formatCPUMilli
	}
	return fmt.Sprintf("使用 %s\n请求 %s / 限制 %s", formatter(used), formatter(requested), formatter(limit))
}

func formatCPUMilli(value float64) string {
	if value <= 0 {
		return "-"
	}
	if value >= 1000 {
		return fmt.Sprintf("%.2f核", value/1000)
	}
	return fmt.Sprintf("%.0fm", value)
}

func formatCPUCores(value float64) string {
	if value <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f核", value)
}

func formatByteValue(value float64) string {
	if value <= 0 {
		return "-"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if value >= 100 || unit == 0 {
		return fmt.Sprintf("%.0f%s", value, units[unit])
	}
	return fmt.Sprintf("%.1f%s", value, units[unit])
}

func formatCapacityUsage(used, capacity, percent float64) string {
	if capacity <= 0 {
		return "-"
	}
	return fmt.Sprintf("%s / %s\n使用率 %.1f%%", formatByteValue(used), formatByteValue(capacity), percent)
}

func formatPVCUsage(items []inspection.PVCUsage) string {
	if len(items) == 0 {
		return "未挂载"
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		phase := firstNonEmpty(item.Phase, "未知")
		if strings.EqualFold(phase, "Bound") {
			phase = "已绑定"
		}
		capacity := item.CapacityBytes
		if capacity <= 0 {
			capacity = item.RequestedBytes
		}
		usage := "容量 " + formatByteValue(capacity)
		if item.UsedBytes > 0 || item.UsagePercent > 0 {
			usage = fmt.Sprintf("%s / %s（%.1f%%）", formatByteValue(item.UsedBytes), formatByteValue(capacity), item.UsagePercent)
		}
		lines = append(lines, fmt.Sprintf("%s：%s，%s", item.Name, phase, usage))
	}
	return strings.Join(lines, "\n")
}

func displayRestartReason(reason string) string {
	switch strings.TrimSpace(reason) {
	case "":
		return "-"
	case "OOMKilled":
		return "内存超限（OOMKilled）"
	case "Error":
		return "进程异常退出（Error）"
	case "Completed":
		return "进程正常结束（Completed）"
	case "ContainerCannotRun":
		return "容器无法启动"
	default:
		return reason
	}
}

func toneFromStatus(status string) string {
	switch strings.TrimSpace(status) {
	case "正常":
		return "success"
	case "异常":
		return "danger"
	case "关注":
		return "warning"
	default:
		return "info"
	}
}

func toneFromAlertCount(count int) string {
	switch {
	case count > 0:
		return "danger"
	default:
		return "success"
	}
}

func displayReportSource(source string) string {
	normalized := strings.ToLower(strings.TrimSpace(source))
	if strings.Contains(normalized, "+") {
		parts := strings.Split(normalized, "+")
		values := make([]string, 0, len(parts))
		for _, part := range parts {
			values = append(values, displayReportSource(part))
		}
		return strings.Join(values, " + ")
	}
	switch normalized {
	case "prometheus":
		return "VictoriaMetrics"
	case "prometheus-pvc-monitor":
		return "VictoriaMetrics PVC 采集"
	case "kubernetes":
		return "Kubernetes API"
	case "loki":
		return "Loki"
	case "local_history":
		return "本地历史"
	case "http_probe":
		return "组件探测"
	default:
		return firstNonEmpty(source, "-")
	}
}

func flattenLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return "-"
	}

	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", key, labels[key]))
	}
	return strings.Join(parts, ", ")
}

func formatReportDate(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.In(time.FixedZone("CST", 8*60*60)).Format("2006-01-02")
}
