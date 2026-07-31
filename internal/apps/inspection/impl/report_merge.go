package impl

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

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
	if right.ResourceUsageAvailable {
		merged.CPUUsageMilli = right.CPUUsageMilli
		merged.MemoryUsageBytes = right.MemoryUsageBytes
		merged.ResourceUsageAvailable = true
	}
	if right.MemoryRequestBytes > 0 {
		merged.MemoryRequestBytes = right.MemoryRequestBytes
	}
	if right.MemoryLimitBytes > 0 {
		merged.MemoryLimitBytes = right.MemoryLimitBytes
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
