package renderer_test

import (
	"strings"
	"testing"
	"time"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/apps/forwarding/impl/renderer"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/runtimecfg"
)

func TestRenderFeishuCardContainsSharedNotificationStructure(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"default":  "grey",
				"critical": "red",
			},
		},
	}

	n := sampleNotification("firing", "red")

	payload, err := renderer.RenderFeishuCard(runtimecfg.DefaultRuntimeSettings(cfg), n)
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}

	if payload["msg_type"] != "interactive" {
		t.Fatalf("expected interactive msg_type, got %#v", payload["msg_type"])
	}

	card := payload["card"].(map[string]any)
	header := card["header"].(map[string]any)
	if header["template"] != "red" {
		t.Fatalf("expected red template, got %#v", header["template"])
	}
	title := header["title"].(map[string]any)
	if !strings.Contains(title["content"].(string), "【严重告警】 NodeDown") {
		t.Fatalf("expected header title to contain notification title, got %#v", title["content"])
	}

	elements := card["elements"].([]map[string]any)
	joined := collectFeishuText(elements)
	for _, fragment := range []string{
		"**告警范围**",
		"- **命名空间：** prod",
		"- **应用：** checkout",
		"- **告警对象：** 2 个",
		"**1. 告警中 · checkout-0**",
		"- **采集目标：** node-a",
		"- **Pod：** checkout-0",
		"- **摘要：** node-a is down",
		"- **详情：** node-a stopped responding",
		"**2. 告警中 · checkout-1**",
		"- **采集目标：** node-b",
		"- **Pod：** checkout-1",
		"- **摘要：** node-b is down",
		"- **详情：** node-b stopped responding",
	} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("expected feishu card content to contain %q, got %q", fragment, joined)
		}
	}
}

func TestRenderFeishuCardUsesBusinessObjectBeforeCollectorTarget(t *testing.T) {
	cfg := &config.Config{Render: config.RenderConfig{Colors: map[string]string{"critical": "red", "resolved": "green", "default": "grey"}}}
	n := sampleNotification("resolved", "green")
	n.AlertCount = 1
	n.RawWebhook.CommonLabels["app"] = "xxljob"
	n.RawWebhook.CommonLabels["namespace"] = "project-jitu"
	n.RawWebhook.Alerts = n.RawWebhook.Alerts[:1]
	n.RawWebhook.Alerts[0].Status = "resolved"
	n.RawWebhook.Alerts[0].Labels = map[string]string{
		"alertname":       "MiddlewareInstanceDown",
		"app":             "xxljob",
		"application":     "xxljob",
		"instance":        "172.29.189.119:8080",
		"middleware_type": "xxljob",
		"namespace":       "project-jitu",
		"service":         "xxljob",
		"severity":        "critical",
	}
	n.RawWebhook.Alerts[0].Annotations = map[string]string{
		"summary":     "中间件 xxljob 实例 172.29.189.119:8080 严重不可用",
		"description": "中间件 xxljob 已连续 5 分钟不可达，请立即检查服务、网络、探针和采集链路。",
	}

	payload, err := renderer.RenderFeishuCard(runtimecfg.DefaultRuntimeSettings(cfg), n)
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}
	elements := payload["card"].(map[string]any)["elements"].([]map[string]any)
	joined := collectFeishuText(elements)
	for _, fragment := range []string{
		"- **应用：** xxljob",
		"- **命名空间：** project-jitu",
		"- **告警对象：** 1 个",
		"**1. 已恢复 · xxljob**",
		"- **采集目标：** 172.29.189.119:8080",
	} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("expected middleware card to contain %q, got %q", fragment, joined)
		}
	}
}

func TestRenderFeishuCardUsesNormalizedColorForResolvedNotifications(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Colors: map[string]string{
				"critical": "red",
				"default":  "grey",
			},
		},
	}

	n := sampleNotification("resolved", "green")

	payload, err := renderer.RenderFeishuCard(runtimecfg.DefaultRuntimeSettings(cfg), n)
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}

	card := payload["card"].(map[string]any)
	header := card["header"].(map[string]any)
	if header["template"] != "green" {
		t.Fatalf("expected resolved template green, got %#v", header["template"])
	}
}

func TestRenderContentUsesRuntimeSettingsOverrides(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"critical": "red",
				"warning":  "orange",
				"info":     "blue",
				"resolved": "green",
				"default":  "grey",
			},
		},
	}

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.TemplateTitlePrefix = "值班告警"
	settings.FieldLabels["status"] = "告警状态"
	settings.FieldLabels["cluster"] = "集群名称"
	settings.MessageBodyTemplate = "状态：{{ webhook.status }}\n范围：{{ webhook.commonLabels.cluster }}"
	settings.ColorOverrides["critical"] = "purple"

	n := sampleNotification("firing", "red")

	payload, err := renderer.RenderFeishuCard(settings, n)
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}

	card := payload["card"].(map[string]any)
	header := card["header"].(map[string]any)
	if header["template"] != "purple" {
		t.Fatalf("expected runtime settings color override purple, got %#v", header["template"])
	}
	title := header["title"].(map[string]any)
	if !strings.Contains(title["content"].(string), "值班告警") || !strings.Contains(title["content"].(string), "NodeDown") {
		t.Fatalf("expected title to prepend runtime settings prefix, got %#v", title["content"])
	}

	elements := card["elements"].([]map[string]any)
	joined := collectFeishuText(elements)
	for _, fragment := range []string{
		"状态：firing",
		"范围：prod-cluster",
	} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("expected runtime settings override fragment %q, got %q", fragment, joined)
		}
	}
}

func TestRenderFeishuCardSupportsCustomVariableTemplate(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"default":  "grey",
				"critical": "red",
			},
		},
	}

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.MessageTitleTemplate = "【{{ webhook.status }}】{{ webhook.commonLabels.app }} 告警"
	settings.MessageBodyTemplate = "环境：{{ webhook.commonLabels.namespace }}\n{% for alert in webhook.alerts %}实例：{{ alert.labels.instance }}\n容器：{{ alert.labels.container }}\n{% endfor %}"

	payload, err := renderer.RenderFeishuCard(settings, sampleNotification("firing", "red"))
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}

	card := payload["card"].(map[string]any)
	title := card["header"].(map[string]any)["title"].(map[string]any)["content"].(string)
	if !strings.Contains(title, "【firing】checkout 告警") {
		t.Fatalf("expected custom title template to render variables, got %q", title)
	}

	elements := card["elements"].([]map[string]any)
	if len(elements) == 0 {
		t.Fatalf("expected feishu elements")
	}
	text := elements[0]["content"].(string)
	for _, fragment := range []string{"环境：prod", "实例：node-a", "容器：checkout", "实例：node-b"} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("expected custom body to contain %q, got %q", fragment, text)
		}
	}
}

func TestRenderFeishuCardConvertsUnsupportedMarkdownHeadings(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"default":  "grey",
				"critical": "red",
			},
		},
	}

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.MessageBodyTemplate = "# 极兔项目监控告警\n## C# 服务\n### 子标题 ###\n\n**环境**：{{ webhook.commonLabels.namespace }}\n- 实例：{{ webhook.alerts.0.labels.instance }}\n- Pod：`{{ webhook.alerts.0.labels.pod }}`\n\n```text\n# 代码块内保留\n```"

	payload, err := renderer.RenderFeishuCard(settings, sampleNotification("firing", "red"))
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}

	card := payload["card"].(map[string]any)
	elements := card["elements"].([]map[string]any)
	markdown := elements[0]
	if markdown["tag"] != "markdown" {
		t.Fatalf("expected feishu custom body to use markdown component, got %#v", markdown["tag"])
	}
	content := markdown["content"].(string)
	for _, fragment := range []string{"**极兔项目监控告警**", "**C# 服务**", "**子标题**", "**环境**：prod", "- 实例：node-a", "- Pod：`checkout-0`", "# 代码块内保留"} {
		if !strings.Contains(content, fragment) {
			t.Fatalf("expected markdown body to preserve %q, got %q", fragment, content)
		}
	}
	if strings.Contains(content, "# 极兔项目监控告警") {
		t.Fatalf("expected unsupported heading marker to be removed, got %q", content)
	}
}

func TestRenderFeishuCardConvertsMarkdownRulesToCardSeparators(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Colors: map[string]string{"default": "grey"},
		},
	}
	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.MessageBodyTemplate = "**告警范围**\n\n---\n\n**实例明细**"

	payload, err := renderer.RenderFeishuCard(settings, sampleNotification("firing", "red"))
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}

	elements := payload["card"].(map[string]any)["elements"].([]map[string]any)
	if len(elements) < 3 {
		t.Fatalf("expected markdown, separator, markdown elements, got %#v", elements)
	}
	if elements[0]["tag"] != "markdown" || elements[1]["tag"] != "hr" || elements[2]["tag"] != "markdown" {
		t.Fatalf("expected markdown/hr/markdown elements, got %#v", elements[:3])
	}
}

func TestRenderFeishuCardSupportsDesignedAlertTemplate(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Colors: map[string]string{"critical": "red", "default": "grey"},
		},
	}
	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.MessageTitleTemplate = `{% if webhook.status == "resolved" %}【已恢复】{% elif webhook.commonLabels.severity == "critical" %}【严重告警】{% elif webhook.commonLabels.severity == "warning" %}【告警】{% else %}【监控通知】{% endif %} {{ webhook.commonLabels.alertname }}`
	settings.MessageBodyTemplate = `**告警范围**
{% if webhook.commonLabels.app %}- **应用：** {{ webhook.commonLabels.app }}{% endif %}
{% if webhook.commonLabels.namespace %}- **命名空间：** {{ webhook.commonLabels.namespace }}{% endif %}
- **告警对象：** {{ webhook.alerts|length }} 个

---

**告警明细**
{% for alert in webhook.alerts %}
**{{ forloop.Counter }}. {% if alert.status == "resolved" %}已恢复{% elif alert.status == "firing" %}告警中{% else %}{{ alert.status }}{% endif %}{% if alert.labels.middleware_type %} · {{ alert.labels.middleware_type }}{% elif alert.labels.service %} · {{ alert.labels.service }}{% elif alert.labels.application %} · {{ alert.labels.application }}{% elif alert.labels.app %} · {{ alert.labels.app }}{% elif alert.labels.pod %} · {{ alert.labels.pod }}{% elif alert.labels.node %} · {{ alert.labels.node }}{% elif alert.labels.nodename %} · {{ alert.labels.nodename }}{% elif alert.labels.container %} · {{ alert.labels.container }}{% else %} · {{ alert.labels.alertname }}{% endif %}**
{% if alert.labels.instance %}- **采集目标：** {{ alert.labels.instance }}{% endif %}
{% if alert.labels.container %}- **容器：** {{ alert.labels.container }}{% endif %}
{% if alert.labels.pod %}- **Pod：** {{ alert.labels.pod }}{% endif %}
{% if alert.annotations.summary %}- **摘要：** {{ alert.annotations.summary }}{% endif %}
{% if alert.annotations.description and alert.annotations.description != alert.annotations.summary %}- **详情：** {{ alert.annotations.description }}{% endif %}
{% if not forloop.Last %}
---
{% endif %}
{% empty %}
暂无告警明细
{% endfor %}`

	payload, err := renderer.RenderFeishuCard(settings, sampleNotification("firing", "red"))
	if err != nil {
		t.Fatalf("RenderFeishuCard returned error: %v", err)
	}

	card := payload["card"].(map[string]any)
	title := card["header"].(map[string]any)["title"].(map[string]any)["content"].(string)
	if title != "【严重告警】 NodeDown" {
		t.Fatalf("expected localized title, got %q", title)
	}

	elements := card["elements"].([]map[string]any)
	if len(elements) < 5 || elements[1]["tag"] != "hr" || elements[3]["tag"] != "hr" {
		t.Fatalf("expected native separators between sections, got %#v", elements)
	}
	joined := collectFeishuText(elements)
	for _, fragment := range []string{
		"**告警范围**",
		"- **应用：** checkout",
		"- **告警对象：** 2 个",
		"**1. 告警中 · checkout-0**",
		"- **采集目标：** node-a",
		"**2. 告警中 · checkout-1**",
		"- **摘要：** node-a is down",
		"- **详情：** node-a stopped responding",
	} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("expected designed card to contain %q, got %q", fragment, joined)
		}
	}
}

func collectFeishuText(elements []map[string]any) string {
	var textContent strings.Builder
	for _, element := range elements {
		if content, ok := element["content"].(string); ok {
			textContent.WriteString(content)
			textContent.WriteString("\n")
			continue
		}
		if text, ok := element["text"].(map[string]any); ok {
			if content, ok := text["content"].(string); ok {
				textContent.WriteString(content)
				textContent.WriteString("\n")
			}
		}
	}
	return textContent.String()
}

func sampleNotification(status, color string) model.Notification {
	start := time.Date(2026, time.July, 20, 14, 30, 0, 0, time.UTC)
	end := time.Date(2026, time.July, 20, 15, 0, 0, 0, time.UTC)

	return model.Notification{
		Status:      status,
		Level:       "critical",
		Color:       color,
		Title:       "监控告警通知",
		Summary:     "node is down",
		Description: "primary node unreachable",
		AlertCount:  2,
		RawWebhook: model.AlertmanagerWebhook{
			Receiver: "default",
			Status:   status,
			GroupLabels: map[string]string{
				"alertname": "NodeDown",
				"app":       "checkout",
				"namespace": "prod",
				"severity":  "critical",
				"dimension": "service",
			},
			CommonLabels: map[string]string{
				"alertname": "NodeDown",
				"app":       "checkout",
				"cluster":   "prod-cluster",
				"container": "checkout",
				"instance":  "checkout-gateway",
				"job":       "spring-boot-microservices",
				"namespace": "prod",
				"severity":  "critical",
				"team":      "platform",
			},
			CommonAnnotations: map[string]string{
				"summary":     "node is down",
				"description": "primary node unreachable",
			},
			ExternalURL: "https://prometheus.example",
			Alerts: []model.AlertmanagerAlert{
				{
					Status: "firing",
					Labels: map[string]string{
						"alertname": "NodeDown",
						"container": "checkout",
						"instance":  "node-a",
						"job":       "spring-boot-microservices",
						"pod":       "checkout-0",
						"severity":  "critical",
					},
					Annotations: map[string]string{
						"summary":     "node-a is down",
						"description": "node-a stopped responding",
					},
					StartsAt:     start.Format(time.RFC3339),
					GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
					Fingerprint:  "fp-node-a",
				},
				{
					Status: "firing",
					Labels: map[string]string{
						"alertname": "NodeDown",
						"container": "checkout",
						"instance":  "node-b",
						"job":       "spring-boot-microservices",
						"pod":       "checkout-1",
						"severity":  "critical",
					},
					Annotations: map[string]string{
						"summary":     "node-b is down",
						"description": "node-b stopped responding",
					},
					StartsAt:     start.Add(2 * time.Minute).Format(time.RFC3339),
					GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
					Fingerprint:  "fp-node-b",
				},
			},
		},
		CommonLabels: map[string]string{
			"alertname": "NodeDown",
			"app":       "checkout",
			"cluster":   "prod-cluster",
			"container": "checkout",
			"instance":  "checkout-gateway",
			"job":       "spring-boot-microservices",
			"namespace": "prod",
			"severity":  "critical",
			"team":      "platform",
		},
		StartsAt:     start,
		EndsAt:       end,
		GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
		Alerts: []model.NormalizedAlert{
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "NodeDown",
					"container": "checkout",
					"instance":  "node-a",
					"job":       "spring-boot-microservices",
					"pod":       "checkout-0",
					"severity":  "critical",
				},
				Annotations: map[string]string{
					"summary":     "node-a is down",
					"description": "node-a stopped responding",
				},
				StartsAt:     start,
				GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
				Fingerprint:  "fp-node-a",
			},
			{
				Status: "firing",
				Labels: map[string]string{
					"alertname": "NodeDown",
					"container": "checkout",
					"instance":  "node-b",
					"job":       "spring-boot-microservices",
					"pod":       "checkout-1",
					"severity":  "critical",
				},
				Annotations: map[string]string{
					"summary":     "node-b is down",
					"description": "node-b stopped responding",
				},
				StartsAt:     start.Add(2 * time.Minute),
				GeneratorURL: "https://prometheus.example/graph?g0.expr=up",
				Fingerprint:  "fp-node-b",
			},
		},
	}
}
