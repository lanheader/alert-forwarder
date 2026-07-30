package console

import (
	"testing"

	"alert-forwarder/internal/apps/monitoring"
)

func TestNormalizeMonitoringRuleSourceAcceptsVictoriaMetricsAliases(t *testing.T) {
	for _, value := range []string{"victoria_metrics", "victoria-metrics", "Victoria_Metrics"} {
		if got := normalizeMonitoringRuleSource(value); got != "victoria-metrics" {
			t.Fatalf("normalizeMonitoringRuleSource(%q) = %q", value, got)
		}
	}
}

func TestMonitoringApplicationManifestSourceUsesMonitoringComponentOverride(t *testing.T) {
	config := monitoring.DefaultConfig()
	component := config.Stack.MonitoringComponents["redis_exporter"]
	component.Manifest = `
apiVersion: v1
kind: ConfigMap
metadata:
  name: redis-exporter-custom
data:
  redis-exporter.yaml: |
    scrape: custom
`
	config.Stack.MonitoringComponents["redis_exporter"] = component
	delete(config.Stack.Manifests, "redis_exporter")

	source := monitoringApplicationManifestSource(monitoring.NormalizeConfig(config), "redis_exporter", false)
	if source != "custom" {
		t.Fatalf("expected source to be custom, got %q", source)
	}
}
