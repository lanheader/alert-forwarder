package inspection

import (
	"testing"

	"alert-forwarder/internal/config"
)

func TestIsMiddlewareWorkloadUsesLabelsAndNameBoundaries(t *testing.T) {
	collector := NewCollector(&config.Config{}, nil)
	tests := []struct {
		name   string
		labels map[string]string
		want   bool
	}{
		{name: "storm-nimbus", want: true},
		{name: "redis-exporter", want: true},
		{name: "e6-zookeeper", want: true},
		{name: "vsftpd", want: true},
		{name: "custom-worker", labels: map[string]string{"category": "middleware"}, want: true},
		{name: "billing-service", want: false},
		{name: "myredisservice", want: false},
	}
	for _, test := range tests {
		if got := collector.isMiddlewareWorkload(test.name, test.labels); got != test.want {
			t.Fatalf("isMiddlewareWorkload(%q, %#v) = %v, want %v", test.name, test.labels, got, test.want)
		}
	}
}

func TestReclassifyReportWorkloadsMovesAndMergesMiddleware(t *testing.T) {
	collector := NewCollector(&config.Config{}, nil)
	report := InspectionReport{
		Middleware: []WorkloadStatus{{Name: "apollo", Kind: "Deployment", Source: "kubernetes", Desired: 1, Available: 1}},
		Microservices: []WorkloadStatus{
			{Name: "apollo", Source: "local_history", LastAlertStatus: "resolved"},
			{Name: "redis-exporter", Kind: "Deployment", Source: "kubernetes"},
			{Name: "storm-nimbus", Kind: "StatefulSet", Source: "kubernetes"},
			{Name: "vsftpd", Kind: "Deployment", Source: "kubernetes"},
			{Name: "billing-service", Kind: "Deployment", Source: "kubernetes"},
		},
	}

	collector.reclassifyReportWorkloads(&report)

	if len(report.Microservices) != 1 || report.Microservices[0].Name != "billing-service" {
		t.Fatalf("unexpected microservices: %#v", report.Microservices)
	}
	for _, name := range []string{"apollo", "redis-exporter", "storm-nimbus", "vsftpd"} {
		if !containsWorkload(report.Middleware, name) {
			t.Fatalf("expected middleware %q in %#v", name, report.Middleware)
		}
	}
	if len(report.Middleware) != 4 {
		t.Fatalf("expected 4 unique middleware workloads, got %#v", report.Middleware)
	}
}
