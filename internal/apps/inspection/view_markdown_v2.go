package inspection

import (
	"fmt"
	"sort"
	"strings"
)

func RenderMarkdown(r InspectionReport) string {
	var b strings.Builder
	writeLine(&b, "# %s 巡检报告", firstNonEmpty(r.ClusterName, "环境"))
	writeLine(&b, "")
	writeLine(&b, "## 巡检概览")
	writeLine(&b, "- 报告编号：%s", r.ReportID)
	writeLine(&b, "- 生成时间：%s", formatTime(r.GeneratedAt))
	writeLine(&b, "- 巡检周期：%s 至 %s", formatDate(r.PeriodStart), formatDate(r.PeriodEnd))
	writeLine(&b, "- 目标命名空间：%s", firstNonEmpty(r.Namespace, "-"))
	writeLine(&b, "- 总体状态：%s", firstNonEmpty(r.OverallStatus, "未知"))
	for _, line := range r.Summary {
		writeLine(&b, "- %s", line)
	}
	if len(r.FallbackNotes) > 0 {
		writeLine(&b, "")
		writeLine(&b, "### 数据获取说明")
		for _, line := range r.FallbackNotes {
			writeLine(&b, "- %s", line)
		}
	}

	writeLine(&b, "")
	writeLine(&b, "## 一、集群组件与节点")
	writeLine(&b, "### 1.1 集群整体检查")
	writeMarkdownTable(&b, []string{"检查项", "状态", "说明", "来源"}, checkRows(r.ClusterChecks))
	writeLine(&b, "")
	writeLine(&b, "### 1.2 集群资源概览")
	writeMarkdownTable(&b, []string{"指标", "当前值", "参考阈值", "状态", "说明"}, metricRows(r.ResourceMetrics))
	writeLine(&b, "")
	writeLine(&b, "### 1.3 节点明细")
	writeMarkdownTable(&b,
		[]string{"节点", "状态", "Kubelet", "Pod 数", "运行时长", "CPU", "内存", "磁盘", "来源"},
		nodeMarkdownRows(r.Nodes),
	)
	writeLine(&b, "")
	writeLine(&b, "### 1.4 集群组件明细")
	writeWorkloadMarkdownTable(&b, r.ClusterComponents)
	if len(r.MonitoringComponents) > 0 {
		writeLine(&b, "")
		writeLine(&b, "### 1.5 组件端点探测")
		rows := make([][]string, 0, len(r.MonitoringComponents))
		for _, item := range r.MonitoringComponents {
			rows = append(rows, []string{item.Name, item.Status, item.Summary, item.Source})
		}
		writeMarkdownTable(&b, []string{"组件", "状态", "说明", "来源"}, rows)
	}

	writeLine(&b, "")
	writeLine(&b, "## 二、中间件")
	writeLine(&b, "展示中间件副本、重启、稳定运行时长、资源配置与实际使用量；存在存储卷时同时展示 PVC 使用情况。")
	writeLine(&b, "")
	writeWorkloadMarkdownTable(&b, r.Middleware)

	writeLine(&b, "")
	writeLine(&b, "## 三、微服务")
	writeLine(&b, "展示目标命名空间内微服务的副本、重启、稳定运行时长、资源配置、实际使用量和 PVC 状态。")
	writeLine(&b, "")
	writeWorkloadMarkdownTable(&b, r.Microservices)

	writeLine(&b, "")
	writeLine(&b, "## 附录：告警与问题")
	writeLine(&b, "- 巡检周期内告警总数：%d", r.AlertSummary.TotalAlerts)
	writeLine(&b, "- 未恢复告警数：%d", r.AlertSummary.FiringAlerts)
	writeLine(&b, "- 已恢复告警数：%d", r.AlertSummary.ResolvedAlerts)
	writeLine(&b, "")
	writeLine(&b, "### 重点问题")
	issueRows := make([][]string, 0, len(r.Issues))
	for _, item := range r.Issues {
		issueRows = append(issueRows, []string{item.Title, item.ImpactScope, item.Status, item.Advice, item.Source})
	}
	writeMarkdownTable(&b, []string{"问题", "影响范围", "状态", "建议", "来源"}, issueRows)

	if len(r.AlertSummary.HighlightedRows) > 0 {
		writeLine(&b, "")
		writeLine(&b, "### 重点告警")
		rows := make([][]string, 0, len(r.AlertSummary.HighlightedRows))
		for _, item := range r.AlertSummary.HighlightedRows {
			rows = append(rows, []string{item.AlertName, item.Level, item.Status, formatTime(item.StartedAt), firstNonEmpty(item.Namespace+" / "+item.App, item.Namespace, item.App, "-"), item.Summary})
		}
		writeMarkdownTable(&b, []string{"告警", "级别", "状态", "开始时间", "影响范围", "摘要"}, rows)
	}

	if len(r.RecentLogs) > 0 {
		writeLine(&b, "")
		writeLine(&b, "### 近期错误日志")
		for idx, item := range r.RecentLogs {
			writeLine(&b, "%d. %s [%s] %s", idx+1, formatTime(item.Time), firstNonEmpty(item.Source, "-"), item.Message)
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func checkRows(items []CheckItem) [][]string {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{item.Item, item.Status, item.Summary, item.Source})
	}
	return rows
}

func metricRows(items []MetricItem) [][]string {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{item.Item, item.Current, item.Threshold, item.Status, item.Note})
	}
	return rows
}

func nodeMarkdownRows(items []NodeStatus) [][]string {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			item.Name, item.Status, item.KubeletVersion, fmt.Sprintf("%d", item.PodCount), firstNonEmpty(item.Uptime, "-"),
			fmt.Sprintf("%.1f%% / %.0f 核", item.CPUUsagePercent, item.CPUCapacityCores),
			fmt.Sprintf("%s / %s（%.1f%%）", formatBytes(item.MemoryUsageBytes), formatBytes(item.MemoryCapacityBytes), item.MemoryUsagePercent),
			fmt.Sprintf("%s / %s（%.1f%%）", formatBytes(item.DiskUsageBytes), formatBytes(item.DiskCapacityBytes), item.DiskUsagePercent),
			item.Source,
		})
	}
	return rows
}

func writeWorkloadMarkdownTable(b *strings.Builder, items []WorkloadStatus) {
	writeMarkdownTable(b,
		[]string{"命名空间", "对象", "类型", "副本", "Pod", "累计重启", "最近重启时间", "最近原因", "运行时长", "CPU（使用/请求/限制）", "内存（使用/请求/限制）", "PVC", "状态"},
		workloadMarkdownRows(items),
	)
}

func workloadMarkdownRows(items []WorkloadStatus) [][]string {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			firstNonEmpty(item.Namespace, "-"), item.Name, firstNonEmpty(item.Kind, "-"),
			fmt.Sprintf("%d/%d", item.Available, item.Desired), fmt.Sprintf("%d", item.PodCount), fmt.Sprintf("%d", item.RestartCount),
			formatTime(item.LastRestartAt), restartReasonText(item.LastRestartReason), firstNonEmpty(item.Uptime, "-"),
			fmt.Sprintf("%.0fm / %.0fm / %.0fm", item.CPUUsageMilli, item.CPURequestMilli, item.CPULimitMilli),
			fmt.Sprintf("%s / %s / %s", formatBytes(item.MemoryUsageBytes), formatBytes(item.MemoryRequestBytes), formatBytes(item.MemoryLimitBytes)),
			pvcMarkdownText(item.PVCs), item.Status,
		})
	}
	return rows
}

func pvcMarkdownText(items []PVCUsage) string {
	if len(items) == 0 {
		return "未挂载"
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		capacity := item.CapacityBytes
		if capacity <= 0 {
			capacity = item.RequestedBytes
		}
		usage := "容量 " + formatBytes(capacity)
		if item.UsedBytes > 0 || item.UsagePercent > 0 {
			usage = fmt.Sprintf("%s/%s（%.1f%%）", formatBytes(item.UsedBytes), formatBytes(capacity), item.UsagePercent)
		}
		values = append(values, fmt.Sprintf("%s：%s，%s", item.Name, firstNonEmpty(item.Phase, "未知"), usage))
	}
	sort.Strings(values)
	return strings.Join(values, "；")
}

func restartReasonText(reason string) string {
	switch reason {
	case "":
		return "-"
	case "OOMKilled":
		return "内存超限（OOMKilled）"
	case "Error":
		return "进程异常退出（Error）"
	case "Completed":
		return "正常结束（Completed）"
	default:
		return reason
	}
}
