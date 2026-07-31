package api

import (
	"testing"

	"alert-forwarder/internal/apps/inspection"
)

func TestBuildReportWorkloadRowsIncludesSortableResourceRatios(t *testing.T) {
	rows := buildReportWorkloadRows([]inspection.WorkloadStatus{{
		Name:                   "billing",
		CPUUsageMilli:          250,
		CPURequestMilli:        500,
		CPULimitMilli:          1000,
		MemoryUsageBytes:       512 * 1024 * 1024,
		MemoryRequestBytes:     1024 * 1024 * 1024,
		MemoryLimitBytes:       2 * 1024 * 1024 * 1024,
		ResourceUsageAvailable: true,
	}})

	if len(rows) != 1 {
		t.Fatalf("expected one row, got %d", len(rows))
	}
	row := rows[0]
	if row.CPUUsage != "250m" || row.MemoryUsage != "512MiB" {
		t.Fatalf("unexpected resource display: %+v", row)
	}
	if row.CPURequest != "500m" || row.CPULimit != "1.00核" || row.CPURequestValue == nil || row.CPULimitValue == nil {
		t.Fatalf("unexpected cpu configuration: %+v", row)
	}
	if row.MemoryRequest != "1.0GiB" || row.MemoryLimit != "2.0GiB" || row.MemoryRequestValue == nil || row.MemoryLimitValue == nil {
		t.Fatalf("unexpected memory configuration: %+v", row)
	}
	if row.CPURequestRatioValue == nil || *row.CPURequestRatioValue != 50 || row.CPULimitRatioValue == nil || *row.CPULimitRatioValue != 25 {
		t.Fatalf("unexpected cpu ratios: %+v", row)
	}
	if row.MemoryRequestRatioValue == nil || *row.MemoryRequestRatioValue != 50 || row.MemoryLimitRatioValue == nil || *row.MemoryLimitRatioValue != 25 {
		t.Fatalf("unexpected memory ratios: %+v", row)
	}
}

func TestBuildReportWorkloadRowsKeepsMissingMetricsDistinctFromZero(t *testing.T) {
	rows := buildReportWorkloadRows([]inspection.WorkloadStatus{
		{Name: "missing", CPURequestMilli: 500, MemoryRequestBytes: 1024},
		{Name: "idle", CPURequestMilli: 500, MemoryRequestBytes: 1024, ResourceUsageAvailable: true},
	})

	if rows[0].CPUUsageValue != nil || rows[0].CPURequestRatioValue != nil || rows[0].CPUUsage != "-" {
		t.Fatalf("missing metrics should remain unavailable: %+v", rows[0])
	}
	if rows[1].CPUUsageValue == nil || *rows[1].CPUUsageValue != 0 || rows[1].CPUUsage != "0m" || rows[1].MemoryUsage != "0B" {
		t.Fatalf("observed zero metrics should be rendered as zero: %+v", rows[1])
	}
}

func TestBuildReportWorkloadRowsPreservesSubMilliCPUPrecision(t *testing.T) {
	rows := buildReportWorkloadRows([]inspection.WorkloadStatus{{
		Name: "low-usage", CPUUsageMilli: 0.495408, CPURequestMilli: 1000, ResourceUsageAvailable: true,
	}})

	if rows[0].CPUUsage != "0.50m" || rows[0].CPURequestRatio != "0.05%" {
		t.Fatalf("low cpu usage should not be displayed as zero: %+v", rows[0])
	}
}
