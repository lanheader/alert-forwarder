package renderer_test

import (
	"os"
	"strings"
	"testing"

	"alert-forwarder/internal/apps/forwarding/impl/renderer"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/runtimecfg"
)

func TestRenderEmailSubjectIncludesLevelStatusAndCount(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
		},
	}
	n := sampleNotification("firing", "red")

	subject, err := renderer.RenderEmailSubject(runtimecfg.DefaultRuntimeSettings(cfg), n)
	if err != nil {
		t.Fatalf("RenderEmailSubject returned error: %v", err)
	}

	const want = "【严重告警】 NodeDown"
	if subject != want {
		t.Fatalf("expected subject %q, got %q", want, subject)
	}
}

func TestRenderEmailHTMLContainsSharedNotificationStructure(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
		},
	}
	n := sampleNotification("resolved", "green")

	body, err := renderer.RenderEmailHTML(runtimecfg.DefaultRuntimeSettings(cfg), n)
	if err != nil {
		t.Fatalf("RenderEmailHTML returned error: %v", err)
	}

	for _, fragment := range []string{
		"<html",
		"border-top:6px solid green",
		"【已恢复】 NodeDown",
		"**告警范围**",
		"- **命名空间：** prod",
		"- **应用：** checkout",
		"- **告警对象：** 2 个",
		"**1. 告警中 · checkout-0**",
		"- **采集目标：** node-a",
		"- **Pod：** checkout-0",
		"- **摘要：** node-a is down",
		"- **详情：** node-a stopped responding",
		"https://prometheus.example/graph?g0.expr=up",
		"**2. 告警中 · checkout-1**",
		"- **采集目标：** node-b",
		"- **Pod：** checkout-1",
	} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("expected email html to contain %q, got %q", fragment, body)
		}
	}
}

func TestRenderEmailHTMLWorksFromEmbeddedTemplate(t *testing.T) {
	originalWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd returned error: %v", err)
	}

	tempDir := t.TempDir()
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("Chdir returned error: %v", err)
	}
	defer func() {
		if err := os.Chdir(originalWD); err != nil {
			t.Fatalf("restore working directory: %v", err)
		}
	}()

	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
		},
	}

	body, err := renderer.RenderEmailHTML(runtimecfg.DefaultRuntimeSettings(cfg), sampleNotification("firing", "red"))
	if err != nil {
		t.Fatalf("RenderEmailHTML returned error: %v", err)
	}
	if !strings.Contains(body, "NodeDown") {
		t.Fatalf("expected embedded template rendering to succeed, got %q", body)
	}
}

func TestRenderEmailUsesTitlePrefixAndGeneratorURLLabelOverrides(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"default": "grey",
			},
		},
	}

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.TemplateTitlePrefix = "客户测试环境"
	settings.FieldLabels["generator_url"] = "跳转地址"

	n := sampleNotification("firing", "red")

	subject, err := renderer.RenderEmailSubject(settings, n)
	if err != nil {
		t.Fatalf("RenderEmailSubject returned error: %v", err)
	}
	if !strings.Contains(subject, "客户测试环境") || !strings.Contains(subject, "NodeDown") {
		t.Fatalf("expected email subject to prepend runtime title prefix, got %q", subject)
	}

	body, err := renderer.RenderEmailHTML(settings, n)
	if err != nil {
		t.Fatalf("RenderEmailHTML returned error: %v", err)
	}
	if !strings.Contains(body, "https://prometheus.example/graph?g0.expr=up") {
		t.Fatalf("expected email html to include generator url, got %q", body)
	}
}

func TestRenderEmailSupportsCustomVariableTemplate(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
			Colors: map[string]string{
				"default": "grey",
			},
		},
	}

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.MessageTitleTemplate = "【{{ webhook.status }}】{{ webhook.commonLabels.app }} 通知"
	settings.MessageBodyTemplate = "命名空间：{{ webhook.commonLabels.namespace }}\n{% for alert in webhook.alerts %}实例：{{ alert.labels.instance }}\nPod：{{ alert.labels.pod }}\n标签：{{ alert.labels.container }}\n{% endfor %}"

	subject, err := renderer.RenderEmailSubject(settings, sampleNotification("firing", "red"))
	if err != nil {
		t.Fatalf("RenderEmailSubject returned error: %v", err)
	}
	if !strings.Contains(subject, "【firing】checkout 通知") {
		t.Fatalf("expected custom title template in subject, got %q", subject)
	}

	body, err := renderer.RenderEmailHTML(settings, sampleNotification("firing", "red"))
	if err != nil {
		t.Fatalf("RenderEmailHTML returned error: %v", err)
	}
	for _, fragment := range []string{"命名空间：prod", "实例：node-a", "Pod：checkout-0", "实例：node-b", "Pod：checkout-1", "标签：checkout"} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("expected custom variable body to contain %q, got %q", fragment, body)
		}
	}
}

func TestRenderEmailSubjectRejectsLegacyTemplateSyntax(t *testing.T) {
	cfg := &config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
		},
	}

	settings := runtimecfg.DefaultRuntimeSettings(cfg)
	settings.MessageTitleTemplate = "【${webhook.status}】${webhook.commonLabels.app}"

	_, err := renderer.RenderEmailSubject(settings, sampleNotification("firing", "red"))
	if err == nil {
		t.Fatal("expected legacy template syntax to be rejected")
	}
	if !strings.Contains(err.Error(), "legacy ${...} template syntax is no longer supported") {
		t.Fatalf("expected legacy syntax rejection error, got %v", err)
	}
}
