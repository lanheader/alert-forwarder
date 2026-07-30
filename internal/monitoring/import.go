package monitoring

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

func ImportRuleGroups(rawYAML string) ([]RuleGroup, error) {
	var document ruleFileYAML
	if err := yaml.Unmarshal([]byte(rawYAML), &document); err != nil {
		return nil, fmt.Errorf("解析告警规则 YAML 失败: %w", err)
	}
	if len(document.Groups) == 0 {
		return nil, fmt.Errorf("规则 YAML 中没有 groups")
	}

	groups := make([]RuleGroup, 0, len(document.Groups))
	for groupIndex, sourceGroup := range document.Groups {
		group := RuleGroup{
			ID: stableID("group", sourceGroup.Name, groupIndex), Name: sourceGroup.Name,
			Interval: firstNonEmpty(sourceGroup.Interval, "30s"), Enabled: true, Rules: []AlertRule{},
		}
		for ruleIndex, sourceRule := range sourceGroup.Rules {
			labels := cloneStringMap(sourceRule.Labels)
			annotations := cloneStringMap(sourceRule.Annotations)
			rule := AlertRule{
				ID: stableID("rule", sourceGroup.Name+"-"+sourceRule.Alert, ruleIndex), Name: sourceRule.Alert, Enabled: true,
				Expr: sourceRule.Expr, For: sourceRule.For,
				Severity:  firstNonEmpty(labels["severity"], "warning"),
				Dimension: firstNonEmpty(labels["dimension"], "service"),
				Summary:   annotations["summary"], Description: annotations["description"],
				Labels: labels, Annotations: annotations,
			}
			delete(rule.Labels, "severity")
			delete(rule.Labels, "dimension")
			delete(rule.Annotations, "summary")
			delete(rule.Annotations, "description")
			group.Rules = append(group.Rules, rule)
		}
		normalizeRuleGroup(&group, groupIndex)
		groups = append(groups, group)
	}

	if err := validateRuleGroups(groups, "PromQL/LogQL"); err != nil {
		return nil, err
	}
	return groups, nil
}

func ImportAlertmanager(rawYAML string) (AlertmanagerSpec, error) {
	var document alertmanagerConfigYAML
	if err := yaml.Unmarshal([]byte(rawYAML), &document); err != nil {
		return AlertmanagerSpec{}, fmt.Errorf("解析 Alertmanager YAML 失败: %w", err)
	}
	if strings.TrimSpace(document.Route.Receiver) == "" {
		return AlertmanagerSpec{}, fmt.Errorf("Alertmanager YAML 缺少根路由 receiver")
	}
	result := AlertmanagerSpec{
		Mode: ModeForm, DefaultReceiver: document.Route.Receiver, GroupBy: document.Route.GroupBy,
		GroupWait: document.Route.GroupWait, GroupInterval: document.Route.GroupInterval,
		RepeatInterval: document.Route.RepeatInterval,
	}
	if timeout, ok := document.Global["resolve_timeout"].(string); ok {
		result.ResolveTimeout = timeout
	}
	for _, receiver := range document.Receivers {
		for _, webhook := range receiver.WebhookConfigs {
			result.Receivers = append(result.Receivers, AMReceiver{Name: receiver.Name, WebhookURL: webhook.URL, SendResolved: webhook.SendResolved})
		}
	}
	return result, nil
}
