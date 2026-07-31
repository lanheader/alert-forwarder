package monitoring

import (
	"strings"
	"testing"
)

func TestImportRuleGroupsPreservesCustomLabelsAndAnnotations(t *testing.T) {
	raw := `groups:
  - name: services
    interval: 1m
    rules:
      - alert: ServiceDown
        expr: up == 0
        for: 5m
        labels:
          severity: critical
          dimension: service
          team: platform
        annotations:
          summary: service is down
          runbook: https://example.test/runbook
`
	groups, err := ImportRuleGroups(raw)
	if err != nil {
		t.Fatalf("ImportRuleGroups returned error: %v", err)
	}
	if len(groups) != 1 || len(groups[0].Rules) != 1 {
		t.Fatalf("unexpected imported groups: %#v", groups)
	}
	rule := groups[0].Rules[0]
	if rule.Severity != "critical" || rule.Dimension != "service" || rule.Labels["team"] != "platform" {
		t.Fatalf("labels were not imported correctly: %#v", rule)
	}
	if rule.Annotations["runbook"] == "" {
		t.Fatalf("custom annotation was not preserved")
	}
}

func TestNormalizeConfigImportsYAMLRulesWhenSwitchingToFormMode(t *testing.T) {
	config := DefaultConfig()
	config.VictoriaMetrics.RulesMode = ModeForm
	config.VictoriaMetrics.RuleGroups = []RuleGroup{}
	if _, err := ImportRuleGroups(config.VictoriaMetrics.RawRulesYAML); err != nil {
		t.Fatalf("default YAML rules cannot be imported: %v", err)
	}

	normalized := NormalizeConfig(config)
	if len(normalized.VictoriaMetrics.RuleGroups) == 0 {
		t.Fatal("expected YAML rules to be imported when switching to form mode")
	}

	foundNodeDown := false
	for _, group := range normalized.VictoriaMetrics.RuleGroups {
		for _, rule := range group.Rules {
			if rule.Name == "NodeDown" {
				foundNodeDown = true
				break
			}
		}
	}
	if !foundNodeDown {
		t.Fatal("expected imported form rules to include NodeDown")
	}
}

func TestDefaultConfigUsesCompleteFormRuleGroups(t *testing.T) {
	config := DefaultConfig()
	if config.VictoriaMetrics.RulesMode != ModeForm {
		t.Fatalf("expected form rules mode by default, got %q", config.VictoriaMetrics.RulesMode)
	}
	if len(config.VictoriaMetrics.RuleGroups) != 6 {
		t.Fatalf("expected 6 default rule groups, got %d", len(config.VictoriaMetrics.RuleGroups))
	}

	ruleCount := 0
	nodeDownCount := 0
	foundReservedGroup := false
	for _, group := range config.VictoriaMetrics.RuleGroups {
		if group.Name == "microservice_alerts_reserved" {
			foundReservedGroup = true
			if len(group.Rules) != 1 {
				t.Fatalf("expected one standard microservice availability rule, got %d", len(group.Rules))
			}
			rule := group.Rules[0]
			if rule.Name != "MicroserviceMetricsEndpointDown" || rule.Severity != "warning" || rule.For != "5m" {
				t.Fatalf("unexpected microservice availability rule: %#v", rule)
			}
			if !strings.Contains(rule.Expr, `job="spring-boot-microservices"`) || !strings.Contains(rule.Expr, `category="microservice"`) {
				t.Fatalf("microservice availability rule is not properly scoped: %s", rule.Expr)
			}
		}
		ruleCount += len(group.Rules)
		for _, rule := range group.Rules {
			if rule.Name == "NodeDown" {
				nodeDownCount++
			}
		}
	}
	if ruleCount != 29 {
		t.Fatalf("expected 29 default form rules, got %d", ruleCount)
	}
	if nodeDownCount != 2 {
		t.Fatalf("expected warning and critical NodeDown rules, got %d", nodeDownCount)
	}
	if !foundReservedGroup {
		t.Fatal("expected reserved microservice rule group in the form configuration")
	}
}
