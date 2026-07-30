package inspection

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func renderMarkdownLegacy(r InspectionReport) string {
	var b strings.Builder

	writeLine(&b, "# %s 巡检报告", firstNonEmpty(r.ClusterName, "环境"))
	writeLine(&b, "")
	writeLine(&b, "## 1. 基本信息")
	writeLine(&b, "- 报告编号：%s", r.ReportID)
	writeLine(&b, "- 巡检时间：%s", formatTime(r.GeneratedAt))
	writeLine(&b, "- 巡检周期：%s 至 %s", formatDate(r.PeriodStart), formatDate(r.PeriodEnd))
	writeLine(&b, "- 巡检环境：%s", firstNonEmpty(r.Namespace, "-"))
	writeLine(&b, "- 集群名称：%s", firstNonEmpty(r.ClusterName, "-"))
	writeLine(&b, "")

	writeLine(&b, "## 2. 巡检结论")
	writeLine(&b, "- 总体状态：%s", firstNonEmpty(r.OverallStatus, "未知"))
	for _, line := range r.Summary {
		writeLine(&b, "- %s", line)
	}
	if len(r.FallbackNotes) > 0 {
		writeLine(&b, "")
		writeLine(&b, "### 数据说明")
		for _, line := range r.FallbackNotes {
			writeLine(&b, "- %s", line)
		}
	}
	writeLine(&b, "")

	writeLine(&b, "## 3. 巡检范围")
	writeMarkdownTable(&b,
		[]string{"模块", "巡检对象", "巡检结果", "说明"},
		func() [][]string {
			rows := make([][]string, 0, len(r.Scope))
			for _, item := range r.Scope {
				rows = append(rows, []string{item.Module, item.Target, item.Status, item.Summary})
			}
			return rows
		}(),
	)

	writeLine(&b, "")
	writeLine(&b, "## 4. 集群资源巡检")
	writeLine(&b, "### 4.1 Kubernetes 集群状态")
	writeMarkdownTable(&b,
		[]string{"检查项", "结果", "说明", "来源"},
		func() [][]string {
			rows := make([][]string, 0, len(r.ClusterChecks))
			for _, item := range r.ClusterChecks {
				rows = append(rows, []string{item.Item, item.Status, item.Summary, item.Source})
			}
			return rows
		}(),
	)
	writeLine(&b, "")
	writeLine(&b, "### 4.2 资源使用情况")
	writeMarkdownTable(&b,
		[]string{"资源项", "当前情况", "阈值/建议", "结论", "来源", "说明"},
		func() [][]string {
			rows := make([][]string, 0, len(r.ResourceMetrics))
			for _, item := range r.ResourceMetrics {
				rows = append(rows, []string{item.Item, item.Current, item.Threshold, item.Status, item.Source, item.Note})
			}
			return rows
		}(),
	)

	writeLine(&b, "")
	writeLine(&b, "## 5. 监控套件巡检")
	writeMarkdownTable(&b,
		[]string{"组件", "状态", "说明", "来源"},
		func() [][]string {
			rows := make([][]string, 0, len(r.MonitoringComponents))
			for _, item := range r.MonitoringComponents {
				rows = append(rows, []string{item.Name, item.Status, item.Summary, item.Source})
			}
			return rows
		}(),
	)

	writeLine(&b, "")
	writeLine(&b, "## 6. 微服务与中间件巡检")
	writeLine(&b, "### 6.1 业务微服务")
	writeMarkdownTable(&b,
		[]string{"服务名", "期望实例数", "可用实例数", "巡检结果", "说明", "来源"},
		func() [][]string {
			rows := make([][]string, 0, len(r.Microservices))
			for _, item := range r.Microservices {
				rows = append(rows, []string{
					item.Name,
					fmt.Sprintf("%d", item.Desired),
					fmt.Sprintf("%d", item.Available),
					item.Status,
					item.Summary,
					item.Source,
				})
			}
			return rows
		}(),
	)

	writeLine(&b, "")
	writeLine(&b, "### 6.2 中间件")
	writeMarkdownTable(&b,
		[]string{"组件", "期望实例数", "可用实例数", "巡检结果", "说明", "来源"},
		func() [][]string {
			rows := make([][]string, 0, len(r.Middleware))
			for _, item := range r.Middleware {
				rows = append(rows, []string{
					item.Name,
					fmt.Sprintf("%d", item.Desired),
					fmt.Sprintf("%d", item.Available),
					item.Status,
					item.Summary,
					item.Source,
				})
			}
			return rows
		}(),
	)

	writeLine(&b, "")
	writeLine(&b, "## 7. 告警情况汇总")
	writeLine(&b, "- 巡检周期内告警总数：%d", r.AlertSummary.TotalAlerts)
	writeLine(&b, "- 未恢复告警数：%d", r.AlertSummary.FiringAlerts)
	writeLine(&b, "- 已恢复告警数：%d", r.AlertSummary.ResolvedAlerts)
	if len(r.AlertSummary.TopRules) > 0 {
		writeLine(&b, "- 高频告警规则 Top %d：", len(r.AlertSummary.TopRules))
		for idx, item := range r.AlertSummary.TopRules {
			writeLine(&b, "  %d. %s（%d）", idx+1, item.RuleName, item.Count)
		}
	}

	writeLine(&b, "")
	writeLine(&b, "### 7.1 重点告警明细")
	writeMarkdownTable(&b,
		[]string{"告警名称", "级别", "状态", "首次时间", "最近时间", "影响范围", "处理建议"},
		func() [][]string {
			rows := make([][]string, 0, len(r.AlertSummary.HighlightedRows))
			for _, item := range r.AlertSummary.HighlightedRows {
				rows = append(rows, []string{
					item.AlertName,
					item.Level,
					item.Status,
					formatTime(item.StartedAt),
					formatTime(item.UpdatedAt),
					strings.TrimSpace(firstNonEmpty(item.Namespace+" / "+item.App, item.Namespace, item.App, "-")),
					item.Advice,
				})
			}
			return rows
		}(),
	)

	writeLine(&b, "")
	writeLine(&b, "## 8. 问题清单")
	writeMarkdownTable(&b,
		[]string{"标题", "影响范围", "当前状态", "处理建议", "来源"},
		func() [][]string {
			rows := make([][]string, 0, len(r.Issues))
			for _, item := range r.Issues {
				rows = append(rows, []string{item.Title, item.ImpactScope, item.Status, item.Advice, item.Source})
			}
			return rows
		}(),
	)

	if len(r.RecentLogs) > 0 {
		writeLine(&b, "")
		writeLine(&b, "## 9. 近期错误日志")
		for idx, item := range r.RecentLogs {
			writeLine(&b, "### 日志 %d", idx+1)
			writeLine(&b, "- 时间：%s", formatTime(item.Time))
			writeLine(&b, "- 来源：%s", firstNonEmpty(item.Source, "-"))
			if len(item.Labels) > 0 {
				keys := make([]string, 0, len(item.Labels))
				for key := range item.Labels {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				parts := make([]string, 0, len(keys))
				for _, key := range keys {
					parts = append(parts, fmt.Sprintf("%s=%s", key, item.Labels[key]))
				}
				writeLine(&b, "- 标签：%s", strings.Join(parts, ", "))
			}
			writeLine(&b, "- 内容：%s", item.Message)
		}
	}

	return strings.TrimSpace(b.String()) + "\n"
}

func writeMarkdownTable(b *strings.Builder, headers []string, rows [][]string) {
	if len(headers) == 0 {
		return
	}

	writeLine(b, "| %s |", strings.Join(headers, " | "))
	divider := make([]string, len(headers))
	for idx := range headers {
		divider[idx] = "---"
	}
	writeLine(b, "| %s |", strings.Join(divider, " | "))

	for _, row := range rows {
		values := make([]string, len(headers))
		for idx := range headers {
			if idx < len(row) {
				values[idx] = sanitizeTableCell(row[idx])
				continue
			}
			values[idx] = "-"
		}
		writeLine(b, "| %s |", strings.Join(values, " | "))
	}

	if len(rows) == 0 {
		empty := make([]string, len(headers))
		for idx := range empty {
			empty[idx] = "-"
		}
		writeLine(b, "| %s |", strings.Join(empty, " | "))
	}
}

func sanitizeTableCell(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}

	value = strings.ReplaceAll(value, "\n", "<br>")
	value = strings.ReplaceAll(value, "|", "\\|")
	return value
}

func writeLine(b *strings.Builder, format string, args ...any) {
	if len(args) == 0 {
		b.WriteString(format)
		b.WriteByte('\n')
		return
	}
	b.WriteString(fmt.Sprintf(format, args...))
	b.WriteByte('\n')
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.In(time.FixedZone("CST", 8*60*60)).Format("2006-01-02 15:04:05")
}

func formatDate(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.In(time.FixedZone("CST", 8*60*60)).Format("2006-01-02")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
