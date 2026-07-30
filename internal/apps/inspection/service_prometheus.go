package inspection

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

type podResourceUsage struct {
	CPUMilli    float64
	MemoryBytes float64
}

type pvcResourceUsage struct {
	CapacityBytes float64
	UsedBytes     float64
	Source        string
}

func (c *Collector) appendPrometheusDetailedMetrics(ctx context.Context, client *http.Client, baseURL string, data *prometheusData) {
	if data == nil {
		return
	}
	data.PodUsage = map[string]podResourceUsage{}
	data.PVCUsage = map[string]pvcResourceUsage{}
	bearerToken := c.cfg.Inspect.Prometheus.BearerToken

	nodes := map[string]*NodeStatus{}
	ensureNode := func(row prometheusVectorRow) *NodeStatus {
		name := firstNonEmpty(row.Labels["node"], row.Labels["instance"])
		if name == "" {
			return nil
		}
		if nodes[name] == nil {
			nodes[name] = &NodeStatus{Name: name, Status: statusHealthy, Source: "prometheus"}
		}
		return nodes[name]
	}
	queryNodes := func(expr string, apply func(*NodeStatus, float64)) {
		rows, err := queryPrometheusVector(ctx, client, baseURL, bearerToken, expr)
		if err != nil {
			return
		}
		for _, row := range rows {
			if node := ensureNode(row); node != nil {
				apply(node, row.Value)
			}
		}
	}

	queryNodes(`100 * (1 - avg by (instance, node) (rate(node_cpu_seconds_total{mode="idle"}[5m])))`, func(node *NodeStatus, value float64) {
		node.CPUUsagePercent = value
		node.Status = worseStatus(node.Status, usageStatus(value))
	})
	queryNodes(`max by (instance, node) (node_memory_MemTotal_bytes)`, func(node *NodeStatus, value float64) {
		node.MemoryCapacityBytes = value
	})
	queryNodes(`max by (instance, node) (node_memory_MemTotal_bytes - node_memory_MemAvailable_bytes)`, func(node *NodeStatus, value float64) {
		node.MemoryUsageBytes = value
	})
	queryNodes(`sum by (instance, node) (node_filesystem_size_bytes{fstype!~"tmpfs|overlay|squashfs|nsfs|tracefs",mountpoint!~"/run.*|/var/lib/kubelet/pods.*"})`, func(node *NodeStatus, value float64) {
		node.DiskCapacityBytes = value
	})
	queryNodes(`sum by (instance, node) (node_filesystem_size_bytes{fstype!~"tmpfs|overlay|squashfs|nsfs|tracefs",mountpoint!~"/run.*|/var/lib/kubelet/pods.*"} - node_filesystem_avail_bytes{fstype!~"tmpfs|overlay|squashfs|nsfs|tracefs",mountpoint!~"/run.*|/var/lib/kubelet/pods.*"})`, func(node *NodeStatus, value float64) {
		node.DiskUsageBytes = value
	})
	queryNodes(`max by (instance, node) (node_boot_time_seconds)`, func(node *NodeStatus, value float64) {
		if value <= 0 {
			return
		}
		node.BootTime = time.Unix(int64(value), 0).UTC()
		node.Uptime = formatDuration(time.Since(node.BootTime))
	})
	for _, node := range nodes {
		if node.MemoryCapacityBytes > 0 {
			node.MemoryUsagePercent = 100 * node.MemoryUsageBytes / node.MemoryCapacityBytes
			node.Status = worseStatus(node.Status, usageStatus(node.MemoryUsagePercent))
		}
		if node.DiskCapacityBytes > 0 {
			node.DiskUsagePercent = 100 * node.DiskUsageBytes / node.DiskCapacityBytes
			node.Status = worseStatus(node.Status, diskUsageStatus(node.DiskUsagePercent))
		}
		data.Nodes = append(data.Nodes, *node)
	}
	sort.Slice(data.Nodes, func(i, j int) bool { return data.Nodes[i].Name < data.Nodes[j].Name })

	if rows, err := queryPrometheusVector(ctx, client, baseURL, bearerToken,
		`sum by (namespace, pod) (rate(container_cpu_usage_seconds_total{container!="",container!="POD"}[5m]))`); err == nil {
		for _, row := range rows {
			key := podMetricKey(row.Labels["namespace"], row.Labels["pod"])
			if key == "/" {
				continue
			}
			usage := data.PodUsage[key]
			usage.CPUMilli = row.Value * 1000
			data.PodUsage[key] = usage
		}
	}
	if rows, err := queryPrometheusVector(ctx, client, baseURL, bearerToken,
		`sum by (namespace, pod) (container_memory_working_set_bytes{container!="",container!="POD"})`); err == nil {
		for _, row := range rows {
			key := podMetricKey(row.Labels["namespace"], row.Labels["pod"])
			if key == "/" {
				continue
			}
			usage := data.PodUsage[key]
			usage.MemoryBytes = row.Value
			data.PodUsage[key] = usage
		}
	}

	c.appendStandardPVCMetrics(ctx, client, baseURL, bearerToken, data)
	c.appendCustomPVCMetrics(ctx, client, baseURL, bearerToken, data)
}

func (c *Collector) appendStandardPVCMetrics(ctx context.Context, client *http.Client, baseURL, bearerToken string, data *prometheusData) {
	capacityRows, capacityErr := queryPrometheusVector(ctx, client, baseURL, bearerToken,
		`max by (namespace, persistentvolumeclaim) (kubelet_volume_stats_capacity_bytes)`)
	usedRows, usedErr := queryPrometheusVector(ctx, client, baseURL, bearerToken,
		`max by (namespace, persistentvolumeclaim) (kubelet_volume_stats_used_bytes)`)
	if capacityErr != nil || usedErr != nil {
		return
	}
	for _, row := range capacityRows {
		key := pvcClaimMetricKey(row.Labels["namespace"], row.Labels["persistentvolumeclaim"])
		metric := data.PVCUsage[key]
		metric.CapacityBytes = row.Value
		metric.Source = "prometheus"
		data.PVCUsage[key] = metric
	}
	for _, row := range usedRows {
		key := pvcClaimMetricKey(row.Labels["namespace"], row.Labels["persistentvolumeclaim"])
		metric := data.PVCUsage[key]
		metric.UsedBytes = row.Value
		metric.Source = "prometheus"
		data.PVCUsage[key] = metric
	}
}

func (c *Collector) appendCustomPVCMetrics(ctx context.Context, client *http.Client, baseURL, bearerToken string, data *prometheusData) {
	capacityRows, capacityErr := queryPrometheusVector(ctx, client, baseURL, bearerToken, `max by (pvc) (pvc_capacity_bytes)`)
	usedRows, usedErr := queryPrometheusVector(ctx, client, baseURL, bearerToken, `max by (pvc) (pvc_usage_bytes)`)
	if capacityErr != nil || usedErr != nil {
		return
	}
	for _, row := range capacityRows {
		name := strings.TrimSpace(row.Labels["pvc"])
		if name == "" {
			continue
		}
		key := "volume/" + name
		metric := data.PVCUsage[key]
		metric.CapacityBytes = row.Value
		metric.Source = "prometheus-pvc-monitor"
		data.PVCUsage[key] = metric
	}
	for _, row := range usedRows {
		name := strings.TrimSpace(row.Labels["pvc"])
		if name == "" {
			continue
		}
		key := "volume/" + name
		metric := data.PVCUsage[key]
		metric.UsedBytes = row.Value
		metric.Source = "prometheus-pvc-monitor"
		data.PVCUsage[key] = metric
	}
}

func enrichWorkloadsWithPrometheus(items []WorkloadStatus, pods map[string]podResourceUsage, pvcs map[string]pvcResourceUsage) []WorkloadStatus {
	result := append([]WorkloadStatus(nil), items...)
	for idx := range result {
		item := &result[idx]
		item.CPUUsageMilli = 0
		item.MemoryUsageBytes = 0
		for _, podName := range item.PodNames {
			usage := pods[podMetricKey(item.Namespace, podName)]
			item.CPUUsageMilli += usage.CPUMilli
			item.MemoryUsageBytes += usage.MemoryBytes
		}
		if item.CPULimitMilli > 0 {
			item.Status = worseStatus(item.Status, resourceRatioStatus(item.CPUUsageMilli, item.CPULimitMilli))
		}
		if item.MemoryLimitBytes > 0 {
			item.Status = worseStatus(item.Status, resourceRatioStatus(item.MemoryUsageBytes, item.MemoryLimitBytes))
		}
		for pvcIdx := range item.PVCs {
			pvc := &item.PVCs[pvcIdx]
			metric, ok := pvcs[pvcClaimMetricKey(item.Namespace, pvc.Name)]
			if !ok && pvc.VolumeName != "" {
				metric, ok = pvcs["volume/"+pvc.VolumeName]
			}
			if ok {
				if metric.CapacityBytes > 0 {
					pvc.CapacityBytes = metric.CapacityBytes
				}
				pvc.UsedBytes = metric.UsedBytes
				if pvc.CapacityBytes > 0 {
					pvc.UsagePercent = 100 * pvc.UsedBytes / pvc.CapacityBytes
					item.Status = worseStatus(item.Status, diskUsageStatus(pvc.UsagePercent))
				}
				pvc.Source = mergeSources(pvc.Source, metric.Source)
			}
			if pvc.Phase != "" && !strings.EqualFold(pvc.Phase, "Bound") {
				item.Status = worseStatus(item.Status, statusAttention)
			}
		}
		item.Source = mergeSources(item.Source, "prometheus")
		item.Summary = mergeSummary(item.Summary, fmt.Sprintf("CPU %.0fm，内存 %s", item.CPUUsageMilli, formatBytes(item.MemoryUsageBytes)))
	}
	return result
}

func podMetricKey(namespace, pod string) string {
	return strings.TrimSpace(namespace) + "/" + strings.TrimSpace(pod)
}

func pvcClaimMetricKey(namespace, claim string) string {
	return "claim/" + strings.TrimSpace(namespace) + "/" + strings.TrimSpace(claim)
}

func resourceRatioStatus(used, limit float64) string {
	if limit <= 0 {
		return statusHealthy
	}
	return usageStatus(100 * used / limit)
}

func diskUsageStatus(value float64) string {
	if value >= 95 {
		return statusUnhealthy
	}
	if value >= 85 {
		return statusAttention
	}
	return statusHealthy
}

func formatBytes(value float64) string {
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
