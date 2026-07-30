package renderer

import (
	"fmt"
	"strings"

	model "alert-forwarder/internal/apps/forwarding"
	pongo2 "github.com/flosch/pongo2/v6"
)

const (
	jinjaAutoescapeOffStart = "{% autoescape off %}"
	jinjaAutoescapeOffEnd   = "{% endautoescape %}"
)

func renderTemplateString(raw string, n model.Notification, content renderContent) string {
	rendered, _ := renderTemplateStringWithError(raw, n, content)
	return rendered
}

func renderTemplateStringWithError(raw string, n model.Notification, content renderContent) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}

	vars := buildTemplateVariables(n, content)
	return renderTemplateStringWithVars(raw, vars)
}

func validateTemplateString(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	_, err := renderTemplateStringWithVars(raw, buildTemplateVariables(model.Notification{}, renderContent{}))
	return err
}

func renderTemplateStringWithVars(raw string, vars map[string]any) (string, error) {
	if usesLegacyTemplateSyntax(raw) {
		return "", fmt.Errorf("legacy ${...} template syntax is no longer supported; use Jinja2-style {{ ... }} and {%% ... %%}")
	}

	tpl, err := pongo2.FromString(jinjaAutoescapeOffStart + raw + jinjaAutoescapeOffEnd)
	if err != nil {
		return "", fmt.Errorf("parse jinja template: %w", err)
	}

	ctx := make(pongo2.Context, len(vars))
	for key, value := range vars {
		ctx[key] = value
	}

	rendered, err := tpl.Execute(ctx)
	if err != nil {
		return "", fmt.Errorf("execute jinja template: %w", err)
	}

	return rendered, nil
}

func usesLegacyTemplateSyntax(raw string) bool {
	return strings.Contains(raw, "${")
}

func buildTemplateVariables(n model.Notification, content renderContent) map[string]any {
	return map[string]any{
		"webhook": buildWebhookTemplateVariables(n.RawWebhook),
	}
}

func stringMapToAnyMap(values map[string]string) map[string]any {
	if len(values) == 0 {
		return map[string]any{}
	}

	out := make(map[string]any, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func buildWebhookTemplateVariables(webhook model.AlertmanagerWebhook) map[string]any {
	alerts := make([]any, 0, len(webhook.Alerts))
	for _, alert := range webhook.Alerts {
		alerts = append(alerts, map[string]any{
			"status":       alert.Status,
			"labels":       stringMapToAnyMap(alert.Labels),
			"annotations":  stringMapToAnyMap(alert.Annotations),
			"startsAt":     alert.StartsAt,
			"endsAt":       alert.EndsAt,
			"generatorURL": alert.GeneratorURL,
			"fingerprint":  alert.Fingerprint,
		})
	}

	return map[string]any{
		"receiver":          webhook.Receiver,
		"status":            webhook.Status,
		"groupLabels":       stringMapToAnyMap(webhook.GroupLabels),
		"commonLabels":      stringMapToAnyMap(webhook.CommonLabels),
		"commonAnnotations": stringMapToAnyMap(webhook.CommonAnnotations),
		"externalURL":       webhook.ExternalURL,
		"alerts":            alerts,
	}
}
