package impl

import (
	"math"
	"strings"
	"testing"
	"time"

	"alert-forwarder/internal/apps/inspection"
)

func TestKubernetesQuantityParsing(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  float64
		cpu   bool
	}{
		{name: "millicpu", value: "500m", want: 500, cpu: true},
		{name: "nanocpu", value: "6459067n", want: 6.459067, cpu: true},
		{name: "cpu cores", value: "2", want: 2000, cpu: true},
		{name: "memory Mi", value: "256Mi", want: 256 * 1024 * 1024},
		{name: "memory Ki", value: "131648752Ki", want: 131648752 * 1024},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseByteQuantity(tt.value)
			if tt.cpu {
				got = parseCPUQuantity(tt.value)
			}
			if math.Abs(got-tt.want) > 0.000001 {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPrometheusWithoutPodMetricsPreservesKubernetesMetrics(t *testing.T) {
	items := []WorkloadStatus{{
		Namespace: "project-jitu-uat", Name: "billing", PodNames: []string{"billing-abc"},
		CPUUsageMilli: 42, MemoryUsageBytes: 128 * 1024 * 1024, ResourceUsageAvailable: true,
	}}

	enriched := enrichWorkloadsWithPrometheus(items, map[string]podResourceUsage{}, map[string]pvcResourceUsage{})
	if !enriched[0].ResourceUsageAvailable || enriched[0].CPUUsageMilli != 42 || enriched[0].MemoryUsageBytes != 128*1024*1024 {
		t.Fatalf("empty prometheus metrics should preserve kubernetes metrics: %+v", enriched[0])
	}
}

func TestPodUsageMarksZeroAsAvailable(t *testing.T) {
	items := []WorkloadStatus{{Namespace: "test", Name: "idle", PodNames: []string{"idle-0"}}}
	enriched := enrichWorkloadsWithPodUsage(items, map[string]podResourceUsage{"test/idle-0": {}}, "kubernetes-metrics")
	if !enriched[0].ResourceUsageAvailable {
		t.Fatalf("matched zero usage should still be available: %+v", enriched[0])
	}
}

func TestWorkloadDetailsAndPrometheusEnrichment(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	pod := kubePod{Metadata: kubeMetadata{Name: "billing-abc", Namespace: "project-jitu-uat"}}
	pod.Status.StartTime = now.Add(-6 * time.Hour).Format(time.RFC3339)
	pod.Spec.Containers = []kubeContainer{{}}
	pod.Spec.Containers[0].Resources.Requests = map[string]string{"cpu": "500m", "memory": "1Gi"}
	pod.Spec.Containers[0].Resources.Limits = map[string]string{"cpu": "2", "memory": "4Gi"}
	pod.Spec.Volumes = []kubeVolume{{Name: "data"}}
	pod.Spec.Volumes[0].PersistentVolumeClaim = &struct {
		ClaimName string `json:"claimName"`
	}{ClaimName: "billing-data"}
	pod.Status.ContainerStatuses = []kubeContainerStatus{{RestartCount: 2}}
	pod.Status.ContainerStatuses[0].LastState.Terminated = &kubeTerminatedState{
		Reason: "OOMKilled", FinishedAt: now.Add(-30 * time.Minute).Format(time.RFC3339),
	}

	pvcs := map[string]kubePVC{"billing-data": {Metadata: kubeMetadata{Name: "billing-data"}}}
	pvc := pvcs["billing-data"]
	pvc.Spec.VolumeName = "pvc-123"
	pvc.Spec.Resources.Requests = map[string]string{"storage": "100Gi"}
	pvc.Status.Phase = "Bound"
	pvc.Status.Capacity = map[string]string{"storage": "100Gi"}
	pvcs["billing-data"] = pvc

	item := workloadFromKubernetes(kubeWorkloadDefinition{
		Namespace: "project-jitu-uat", Kind: "Deployment", Name: "billing", Desired: 1, Available: 1, Pods: []kubePod{pod},
	}, pvcs, now.Add(-2*time.Hour))
	if item.RestartCount != 2 || item.LastRestartReason != "OOMKilled" {
		t.Fatalf("unexpected restart details: %+v", item)
	}
	if item.Status != statusAttention {
		t.Fatalf("recent restart should require attention, got %q", item.Status)
	}
	if item.CPURequestMilli != 500 || item.CPULimitMilli != 2000 {
		t.Fatalf("unexpected cpu config: %+v", item)
	}

	enriched := enrichWorkloadsWithPrometheus(
		[]WorkloadStatus{item},
		map[string]podResourceUsage{"project-jitu-uat/billing-abc": {CPUMilli: 125, MemoryBytes: 2 * 1024 * 1024 * 1024}},
		map[string]pvcResourceUsage{"volume/pvc-123": {CapacityBytes: 100 * 1024 * 1024 * 1024, UsedBytes: 25 * 1024 * 1024 * 1024, Source: "prometheus"}},
	)
	if enriched[0].CPUUsageMilli != 125 || enriched[0].MemoryUsageBytes == 0 {
		t.Fatalf("prometheus usage was not merged: %+v", enriched[0])
	}
	if len(enriched[0].PVCs) != 1 || enriched[0].PVCs[0].UsagePercent != 25 {
		t.Fatalf("pvc usage was not merged: %+v", enriched[0].PVCs)
	}
}

func TestRenderMarkdownUsesThreeInspectionDimensions(t *testing.T) {
	markdown := inspection.RenderMarkdown(InspectionReport{
		ClusterName:   "测试集群",
		Nodes:         []NodeStatus{{Name: "node-1", Status: statusHealthy}},
		Middleware:    []WorkloadStatus{{Namespace: "test", Kind: "StatefulSet", Name: "rabbitmq", Desired: 1, Available: 1}},
		Microservices: []WorkloadStatus{{Namespace: "test", Kind: "Deployment", Name: "billing", Desired: 1, Available: 1}},
	})
	for _, want := range []string{"## 一、集群组件与节点", "## 二、中间件", "## 三、微服务", "累计重启", "CPU（使用/请求/限制）"} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("markdown missing %q:\n%s", want, markdown)
		}
	}
}

func TestPrometheusScrapeStatusDoesNotOverrideKubernetesReplicas(t *testing.T) {
	merged := mergeWorkload(
		WorkloadStatus{Namespace: "test", Kind: "StatefulSet", Name: "rabbitmq", Desired: 1, Available: 1, Status: statusHealthy, Source: "kubernetes"},
		WorkloadStatus{Name: "rabbitmq", Desired: 1, Available: 0, Status: statusUnhealthy, Source: "prometheus", Summary: "up 指标识别到 0/1 个可用实例"},
	)
	if merged.Desired != 1 || merged.Available != 1 {
		t.Fatalf("prometheus scrape status overwrote kubernetes replicas: %+v", merged)
	}
	if merged.Status != statusAttention {
		t.Fatalf("unavailable scrape target should require attention, got %q", merged.Status)
	}
}
