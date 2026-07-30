package runtimecfg

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"alert-forwarder/internal/config"
	"alert-forwarder/internal/kubeaccess"
	"alert-forwarder/internal/storage"
)

func TestKubernetesConnectionModeKeepsLegacyAndExplicitBehavior(t *testing.T) {
	legacy := DefaultRuntimeSettings(&config.Config{Inspect: config.InspectConfig{
		Kubernetes: config.InspectDataSourceConfig{URL: "https://legacy.example.com"},
	}})
	if legacy.Inspect.Kubernetes.ConnectionMode != kubeaccess.ModeConfigured {
		t.Fatalf("legacy URL should select configured mode, got %q", legacy.Inspect.Kubernetes.ConnectionMode)
	}

	explicit := DefaultRuntimeSettings(nil)
	explicit.Inspect.Kubernetes.ConnectionMode = kubeaccess.ModeInCluster
	explicit.Inspect.Kubernetes.URL = "https://configured-but-disabled.example.com"
	normalized := normalizeRuntimeSettings(explicit, RuntimeSettings{})
	if normalized.Inspect.Kubernetes.ConnectionMode != kubeaccess.ModeInCluster {
		t.Fatalf("explicit in-cluster mode was not preserved: %#v", normalized.Inspect.Kubernetes)
	}
}

func TestDefaultRuntimeSettingsUsesConfigDefaults(t *testing.T) {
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
		Storage: config.StorageConfig{
			RetentionDaysDefault: 15,
		},
	}

	settings := DefaultRuntimeSettings(cfg)

	if settings.TemplateTitlePrefix != "" {
		t.Fatalf("expected template title prefix to default empty, got %q", settings.TemplateTitlePrefix)
	}
	if settings.TestMessageDefaults.Title != "监控告警通知" {
		t.Fatalf("expected test message title to inherit config render title, got %q", settings.TestMessageDefaults.Title)
	}
	if settings.RetentionDays != 15 {
		t.Fatalf("expected retention days to inherit config storage default, got %d", settings.RetentionDays)
	}
	if settings.MessageTitleTemplate != `{% if webhook.status == "resolved" %}【已恢复】{% elif webhook.commonLabels.severity == "critical" %}【严重告警】{% elif webhook.commonLabels.severity == "warning" %}【告警】{% else %}【监控通知】{% endif %} {{ webhook.commonLabels.alertname }}` {
		t.Fatalf("unexpected default message title template: %q", settings.MessageTitleTemplate)
	}
	for _, fragment := range []string{"**告警范围**", "**告警明细**", "{{ webhook.alerts|length }}", "{% for alert in webhook.alerts %}", "{{ forloop.Counter }}", "alert.labels.middleware_type", "**采集目标：**", "暂无告警明细"} {
		if !strings.Contains(settings.MessageBodyTemplate, fragment) {
			t.Fatalf("expected default message body template to contain %q", fragment)
		}
	}

	for key, want := range map[string]string{
		"status":         "状态",
		"level":          "级别",
		"alert_count":    "告警数量",
		"cluster":        "集群",
		"namespace":      "命名空间",
		"app":            "应用",
		"instance":       "实例",
		"pod":            "Pod",
		"container":      "容器",
		"job":            "采集任务",
		"alertname":      "告警规则",
		"severity":       "严重级别",
		"dimension":      "维度",
		"team":           "责任团队",
		"summary":        "摘要",
		"description":    "补充说明",
		"starts_at":      "开始时间",
		"ends_at":        "恢复时间",
		"common_labels":  "补充标签",
		"alert_details":  "实例明细",
		"generator_url":  "定位链接",
		"context_fields": "影响范围",
	} {
		if got := settings.FieldLabels[key]; got != want {
			t.Fatalf("expected default field label %s=%q, got %q", key, want, got)
		}
	}

	for key, want := range map[string]bool{
		"context_fields": true,
		"description":    true,
		"timing":         true,
		"common_labels":  true,
		"alert_details":  true,
		"generator_url":  true,
	} {
		if got := settings.SectionVisibility[key]; got != want {
			t.Fatalf("expected default section visibility %s=%t, got %t", key, want, got)
		}
	}
}

func TestRuntimeSettingsStoreRoundTrip(t *testing.T) {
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
		Storage: config.StorageConfig{
			RetentionDaysDefault: 15,
		},
	}

	dbPath := filepath.Join(t.TempDir(), "runtime-settings.db")
	db, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	store := NewStore(db, DefaultRuntimeSettings(cfg))
	settings := DefaultRuntimeSettings(cfg)
	settings.TemplateTitlePrefix = "值班告警"
	settings.MessageTitleTemplate = "【{{ webhook.status }}】{{ webhook.groupLabels.alertname }}"
	settings.MessageBodyTemplate = "命名空间：{{ webhook.commonLabels.namespace }}\n首个实例：{{ webhook.alerts.0.labels.instance }}"
	settings.FieldLabels["status"] = "告警状态"
	settings.FieldLabels["cluster"] = "集群名称"
	settings.SectionVisibility["description"] = false
	settings.ColorOverrides["critical"] = "purple"
	settings.TestMessageDefaults.Title = "链路巡检测试"
	settings.TestMessageDefaults.Content = "这是一条来自控制台的测试消息"
	settings.TestMessageDefaults.Level = "warning"
	settings.TestMessageDefaults.Status = "firing"
	settings.Inspect.ClusterName = "极兔 UAT 集群"
	settings.Inspect.DefaultNamespace = "project-jitu-uat"
	settings.Inspect.DefaultWindowHours = 72
	settings.Inspect.MicroserviceJob = "spring-boot-microservices"
	settings.Inspect.MiddlewareApps = []string{"nginx", "rabbitmq"}
	settings.Inspect.Prometheus.URL = "http://prometheus-0.logging:9090"
	settings.Inspect.Prometheus.Timeout = "8s"
	settings.Inspect.Kubernetes.URL = "https://10.0.0.1:6443"
	settings.Inspect.Kubernetes.BearerToken = "token-1"
	settings.AlertFilters.Enabled = true
	settings.AlertFilters.ExcludedNamespaces = []string{"kube-system", "monitoring"}
	settings.RuntimeProfiles = []RuntimeProfile{
		{
			ID:                   "cfg-uat",
			Name:                 "UAT 规则",
			Enabled:              true,
			Namespaces:           []string{"project-jitu-uat"},
			TemplateTitlePrefix:  "UAT",
			MessageTitleTemplate: "【UAT】{{ webhook.commonLabels.alertname }}",
			MessageBodyTemplate:  "命名空间：{{ webhook.commonLabels.namespace }}",
			ShowAlertButton:      true,
			FeishuWebhook:        "https://open.feishu.cn/open-apis/bot/v2/hook/runtime-uat",
		},
	}
	settings.RetentionDays = 30

	if err := store.Save(context.Background(), settings); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	got, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if !reflect.DeepEqual(got, settings) {
		t.Fatalf("expected loaded settings to match saved settings, got %#v want %#v", got, settings)
	}
}

func TestRuntimeSettingsManagerReload(t *testing.T) {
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
		Storage: config.StorageConfig{
			RetentionDaysDefault: 15,
		},
	}

	dbPath := filepath.Join(t.TempDir(), "runtime-settings-manager.db")
	db, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	defaults := DefaultRuntimeSettings(cfg)
	store := NewStore(db, defaults)
	manager := NewManager(dbPath, defaults)

	initial := manager.Current()
	if initial.TemplateTitlePrefix != "" {
		t.Fatalf("expected initial manager snapshot to use default empty prefix, got %q", initial.TemplateTitlePrefix)
	}

	settings := defaults
	settings.TemplateTitlePrefix = "客户测试环境"
	settings.MessageBodyTemplate = "命名空间：{{ webhook.commonLabels.namespace }}"
	settings.FieldLabels["status"] = "告警状态"
	if err := store.Save(context.Background(), settings); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	if err := manager.Reload(context.Background()); err != nil {
		t.Fatalf("Reload returned error: %v", err)
	}

	reloaded := manager.Current()
	if reloaded.TemplateTitlePrefix != "客户测试环境" {
		t.Fatalf("expected reloaded prefix, got %q", reloaded.TemplateTitlePrefix)
	}
	if reloaded.FieldLabels["status"] != "告警状态" {
		t.Fatalf("expected reloaded field label override, got %q", reloaded.FieldLabels["status"])
	}

	settings.TemplateTitlePrefix = "生产环境"
	if err := store.Save(context.Background(), settings); err != nil {
		t.Fatalf("second Save returned error: %v", err)
	}

	if err := manager.Reload(context.Background()); err != nil {
		t.Fatalf("second Reload returned error: %v", err)
	}

	updated := manager.Current()
	if updated.TemplateTitlePrefix != "生产环境" {
		t.Fatalf("expected updated prefix after reload, got %q", updated.TemplateTitlePrefix)
	}
}

func TestRuntimeSettingsManagerUpdatePersistsAndRefreshes(t *testing.T) {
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
		Storage: config.StorageConfig{
			RetentionDaysDefault: 15,
		},
	}

	dbPath := filepath.Join(t.TempDir(), "runtime-settings-manager-update.db")
	db, err := storage.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := storage.Migrate(db); err != nil {
		t.Fatalf("Migrate returned error: %v", err)
	}

	defaults := DefaultRuntimeSettings(cfg)
	manager := NewManager(dbPath, defaults)
	settings := defaults
	settings.TemplateTitlePrefix = "生产环境"
	settings.MessageTitleTemplate = "【{{ webhook.status }}】{{ webhook.groupLabels.alertname }}"
	settings.FieldLabels["status"] = "告警状态"

	if err := manager.Update(context.Background(), settings); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	current := manager.Current()
	if current.TemplateTitlePrefix != "生产环境" {
		t.Fatalf("expected updated prefix in snapshot, got %q", current.TemplateTitlePrefix)
	}
	if current.FieldLabels["status"] != "告警状态" {
		t.Fatalf("expected updated field label in snapshot, got %q", current.FieldLabels["status"])
	}

	loaded, err := NewStore(db, defaults).Load(context.Background())
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if loaded.TemplateTitlePrefix != "生产环境" {
		t.Fatalf("expected persisted prefix, got %q", loaded.TemplateTitlePrefix)
	}
	if loaded.FieldLabels["status"] != "告警状态" {
		t.Fatalf("expected persisted field label, got %q", loaded.FieldLabels["status"])
	}
}

func TestMatchRuntimeProfilePrefersHigherPriorityThenKeepsOrderOnTie(t *testing.T) {
	settings := DefaultRuntimeSettings(nil)
	settings.RuntimeProfiles = []RuntimeProfile{
		{
			ID:         "cfg-a",
			Name:       "低优先级",
			Priority:   10,
			Enabled:    true,
			Namespaces: []string{"project-jitu-uat"},
		},
		{
			ID:         "cfg-b",
			Name:       "高优先级",
			Priority:   100,
			Enabled:    true,
			Namespaces: []string{"project-jitu-uat"},
		},
		{
			ID:         "cfg-c",
			Name:       "同级后置",
			Priority:   100,
			Enabled:    true,
			Namespaces: []string{"project-jitu-uat"},
		},
	}

	matched, ok := settings.MatchRuntimeProfile("project-jitu-uat")
	if !ok {
		t.Fatalf("expected profile to match")
	}
	if matched.ID != "cfg-b" {
		t.Fatalf("expected higher priority profile cfg-b, got %q", matched.ID)
	}
}

func TestApplyRuntimeProfileUsesIndependentAlertLinkSettings(t *testing.T) {
	settings := DefaultRuntimeSettings(nil)
	settings.AlertLink = AlertLinkSettings{Enabled: true, Label: "默认定位链接"}

	legacy := settings.ApplyRuntimeProfile(RuntimeProfile{Name: "旧配置"})
	if !legacy.AlertLink.Enabled || legacy.AlertLink.Label != "默认定位链接" {
		t.Fatalf("expected legacy profile to inherit default alert link, got %#v", legacy.AlertLink)
	}

	overridden := settings.ApplyRuntimeProfile(RuntimeProfile{
		Name: "独立配置",
		AlertLink: AlertLinkSettings{
			Enabled: false,
			Label:   "查看监控",
		},
	})
	if overridden.AlertLink.Enabled || overridden.AlertLink.Label != "查看监控" {
		t.Fatalf("expected profile alert link override, got %#v", overridden.AlertLink)
	}
	if overridden.SectionVisibility[sectionGeneratorURL] {
		t.Fatalf("expected generator url section to follow profile alert link setting")
	}
}

func TestRuntimeSettingsResolveTitleUsesPrefixInsteadOfReplacingTitle(t *testing.T) {
	settings := DefaultRuntimeSettings(&config.Config{
		Render: config.RenderConfig{
			Title: "监控告警通知",
		},
	})

	if got := settings.ResolveTitle("监控告警通知"); got != "监控告警通知" {
		t.Fatalf("expected original title when prefix is empty, got %q", got)
	}

	settings.TemplateTitlePrefix = "客户测试环境"
	if got := settings.ResolveTitle("监控告警通知"); got != "客户测试环境 监控告警通知" {
		t.Fatalf("expected prefix to prepend original title, got %q", got)
	}
}
