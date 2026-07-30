package renderer

import (
	"strings"
	"testing"

	model "alert-forwarder/internal/apps/forwarding"
)

func TestRenderTemplateStringSupportsLoopOverWebhookAlerts(t *testing.T) {
	notification := model.Notification{
		RawWebhook: model.AlertmanagerWebhook{
			Status: "firing",
			CommonLabels: map[string]string{
				"app": "checkout",
			},
			Alerts: []model.AlertmanagerAlert{
				{
					Labels: map[string]string{
						"instance": "node-a:8080",
						"pod":      "checkout-0",
					},
					Annotations: map[string]string{
						"summary":     "node-a is down",
						"description": "node-a stopped responding",
					},
					GeneratorURL: "https://prometheus.example/a",
				},
				{
					Labels: map[string]string{
						"instance": "node-b:8080",
						"pod":      "checkout-1",
					},
					Annotations: map[string]string{
						"summary":     "node-b is down",
						"description": "node-b stopped responding",
					},
					GeneratorURL: "https://prometheus.example/b",
				},
			},
		},
	}

	template := `{% if webhook.status %}状态：{{ webhook.status }}
{% endif %}应用：{{ webhook.commonLabels.app }}
{% for alert in webhook.alerts %}实例：{{ alert.labels.instance }}
Pod：{{ alert.labels.pod }}
摘要：{{ alert.annotations.summary }}
详情：{{ alert.annotations.description }}
链接：{{ alert.generatorURL }}

{% endfor %}`

	rendered, err := renderTemplateStringWithError(template, notification, renderContent{})
	if err != nil {
		t.Fatalf("renderTemplateStringWithError returned error: %v", err)
	}
	for _, fragment := range []string{
		"状态：firing",
		"应用：checkout",
		"实例：node-a:8080",
		"Pod：checkout-0",
		"摘要：node-a is down",
		"详情：node-a stopped responding",
		"链接：https://prometheus.example/a",
		"实例：node-b:8080",
		"Pod：checkout-1",
		"摘要：node-b is down",
		"详情：node-b stopped responding",
		"链接：https://prometheus.example/b",
	} {
		if !strings.Contains(rendered, fragment) {
			t.Fatalf("expected rendered loop output to contain %q, got %q", fragment, rendered)
		}
	}
}

func TestRenderTemplateStringSupportsNestedLoopVariableScope(t *testing.T) {
	notification := model.Notification{
		RawWebhook: model.AlertmanagerWebhook{
			CommonLabels: map[string]string{
				"namespace": "project-jitu-uat",
			},
			Alerts: []model.AlertmanagerAlert{
				{
					Labels: map[string]string{
						"instance": "node-a:8080",
					},
				},
				{
					Labels: map[string]string{
						"instance": "node-b:8080",
					},
				},
			},
		},
	}

	template := `{% for alert in webhook.alerts %}[{{ webhook.commonLabels.namespace }}] {{ alert.labels.instance }};{% endfor %}`
	rendered, err := renderTemplateStringWithError(template, notification, renderContent{})
	if err != nil {
		t.Fatalf("renderTemplateStringWithError returned error: %v", err)
	}

	const want = "[project-jitu-uat] node-a:8080;[project-jitu-uat] node-b:8080;"
	if rendered != want {
		t.Fatalf("expected loop to preserve root scope, got %q want %q", rendered, want)
	}
}

func TestRenderTemplateStringSupportsIndexedLookupInJinjaTemplate(t *testing.T) {
	notification := model.Notification{
		RawWebhook: model.AlertmanagerWebhook{
			Alerts: []model.AlertmanagerAlert{
				{
					Labels: map[string]string{
						"instance": "node-a:8080",
					},
				},
				{
					Labels: map[string]string{
						"instance": "node-b:8080",
					},
				},
			},
		},
	}

	template := "首个：{{ webhook.alerts.0.labels.instance }}；第二个：{{ webhook.alerts.1.labels.instance }}"
	rendered, err := renderTemplateStringWithError(template, notification, renderContent{})
	if err != nil {
		t.Fatalf("renderTemplateStringWithError returned error: %v", err)
	}

	const want = "首个：node-a:8080；第二个：node-b:8080"
	if rendered != want {
		t.Fatalf("expected indexed lookup to work in jinja template, got %q want %q", rendered, want)
	}
}

func TestRenderTemplateStringRejectsLegacyTemplateSyntax(t *testing.T) {
	_, err := renderTemplateStringWithError("${webhook.status}", model.Notification{}, renderContent{})
	if err == nil {
		t.Fatal("expected legacy template syntax to be rejected")
	}
	if !strings.Contains(err.Error(), "legacy ${...} template syntax is no longer supported") {
		t.Fatalf("expected legacy syntax rejection error, got %v", err)
	}
}

func TestValidateTemplateStringRejectsInvalidJinjaTemplate(t *testing.T) {
	err := validateTemplateString("{% if webhook.status %}broken")
	if err == nil {
		t.Fatal("expected invalid jinja template to return error")
	}
	if !strings.Contains(err.Error(), "parse jinja template") {
		t.Fatalf("expected parse jinja template error, got %v", err)
	}
}
