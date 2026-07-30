package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"alert-forwarder/internal/config"
)

func TestLoadConfigWithEnvExpansionAndValidation(t *testing.T) {
	t.Setenv("FEISHU_OPS_WEBHOOK", "https://open.feishu.cn/open-apis/bot/v2/hook/test")
	t.Setenv("SMTP_USERNAME", "alert@example.com")
	t.Setenv("SMTP_PASSWORD", "secret")

	cfg, err := loadConfigFromString(t, `
server:
  listen: ":8080"
  log_level: "info"
providers:
  feishu:
    enabled: true
    timeout: "3s"
    insecure_skip_verify: false
    ca_file: ""
  email:
    enabled: true
    timeout: "7s"
    smtp:
      host: "smtp.example.com"
      port: 465
      username: "${SMTP_USERNAME}"
      password: "${SMTP_PASSWORD}"
      from: "alert@example.com"
      use_tls: true
receivers:
  ops_feishu:
    type: "feishu"
    webhook: "${FEISHU_OPS_WEBHOOK}"
    secret: ""
  ops_mail:
    type: "email"
    to:
      - "ops@example.com"
routing:
  default_receivers:
    - "ops_feishu"
    - "ops_mail"
render:
  title: "监控告警通知"
  timezone: "Asia/Shanghai"
  level_field_candidates: ["severity", "level", "priority"]
  colors:
    critical: "red"
    warning: "orange"
    info: "blue"
    resolved: "green"
    default: "grey"
storage:
  sqlite_path: "/data/alert-forwarder.db"
  retention_days_default: 15
`)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.Providers.Email.SMTP.Username != "alert@example.com" {
		t.Fatalf("expected expanded SMTP username, got %q", cfg.Providers.Email.SMTP.Username)
	}

	if cfg.Receivers["ops_feishu"].Webhook == "" {
		t.Fatal("expected webhook to be populated from env")
	}
	if cfg.Providers.Feishu.Timeout != "3s" {
		t.Fatalf("expected feishu timeout to be preserved, got %q", cfg.Providers.Feishu.Timeout)
	}
	if cfg.Providers.Email.Timeout != "7s" {
		t.Fatalf("expected email timeout to be preserved, got %q", cfg.Providers.Email.Timeout)
	}
}

func TestConfiguredKubernetesConnectionRequiresURL(t *testing.T) {
	_, err := loadConfigFromString(t, `
server:
  listen: ":8080"
storage:
  sqlite_path: ":memory:"
  retention_days_default: 15
inspect:
  kubernetes:
    connection_mode: configured
    timeout: 5s
`)
	if err == nil || !strings.Contains(err.Error(), "inspect.kubernetes.url is required") {
		t.Fatalf("expected configured Kubernetes URL validation error, got %v", err)
	}
}

func TestLoadConfigWithWebAndStorageConfig(t *testing.T) {
	t.Setenv("WEB_SESSION_SECRET", "top-secret-session")
	const wantPasswordHash = "$2a$12$abcdefghijklmnopqrstuuJ0LYC0Ik4F1Yo0U/8SLc7cE0G2M"

	cfg, err := loadConfigFromString(t, `
server:
  listen: ":8080"
providers:
  feishu:
    enabled: true
    timeout: "3s"
  email:
    enabled: false
    timeout: "7s"
receivers:
  ops_feishu:
    type: "feishu"
    webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/test"
routing:
  default_receivers:
    - "ops_feishu"
render:
  title: "监控告警通知"
  timezone: "Asia/Shanghai"
web:
  enabled: true
  admin_username: "admin"
  admin_password_hash: "$2a$12$abcdefghijklmnopqrstuuJ0LYC0Ik4F1Yo0U/8SLc7cE0G2M"
  session_secret: "${WEB_SESSION_SECRET}"
storage:
  sqlite_path: "/data/alert-forwarder.db"
  retention_days_default: 15
`)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if !cfg.Web.Enabled {
		t.Fatal("expected web.enabled to be true")
	}
	if cfg.Web.AdminUsername != "admin" {
		t.Fatalf("expected web.admin_username to be loaded, got %q", cfg.Web.AdminUsername)
	}
	if cfg.Web.AdminPasswordHash != wantPasswordHash {
		t.Fatalf("expected literal bcrypt hash to survive unchanged, got %q", cfg.Web.AdminPasswordHash)
	}
	if cfg.Web.SessionSecret != "top-secret-session" {
		t.Fatalf("expected expanded web.session_secret, got %q", cfg.Web.SessionSecret)
	}
	if cfg.Storage.SQLitePath != "/data/alert-forwarder.db" {
		t.Fatalf("expected storage.sqlite_path to be loaded, got %q", cfg.Storage.SQLitePath)
	}
	if cfg.Storage.RetentionDaysDefault != 15 {
		t.Fatalf("expected storage.retention_days_default to be loaded, got %d", cfg.Storage.RetentionDaysDefault)
	}
}

func TestLoadRejectsUnknownYAMLField(t *testing.T) {
	_, err := loadConfigFromString(t, `
server:
  listen: ":8080"
  unexpected: true
receivers:
  ops_feishu:
    type: "feishu"
    webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/test"
routing:
  default_receivers:
    - "ops_feishu"
`)
	assertErrorContains(t, err, "field unexpected not found")
}

func TestValidateMissingServerListen(t *testing.T) {
	cfg := validConfig()
	cfg.Server.Listen = ""

	err := cfg.Validate()

	assertErrorContains(t, err, "server.listen is required")
}

func TestValidateDefaultReceiversReferenceUnknownReceiver(t *testing.T) {
	cfg := validConfig()
	cfg.Routing.DefaultReceivers = []string{"missing"}

	err := cfg.Validate()

	assertErrorContains(t, err, `routing.default_receivers references unknown receiver "missing"`)
}

func TestValidateUnsupportedReceiverType(t *testing.T) {
	cfg := validConfig()
	cfg.Receivers["ops_feishu"] = config.ReceiverConfig{
		Type: "pagerduty",
	}

	err := cfg.Validate()

	assertErrorContains(t, err, `receiver ops_feishu has unsupported type "pagerduty"`)
}

func TestValidateEmptyFeishuWebhook(t *testing.T) {
	cfg := validConfig()
	cfg.Receivers["ops_feishu"] = config.ReceiverConfig{
		Type:    "feishu",
		Webhook: "   ",
	}

	err := cfg.Validate()

	assertErrorContains(t, err, "receiver ops_feishu webhook is required")
}

func TestValidateEmptyEmailRecipientList(t *testing.T) {
	cfg := validConfig()
	cfg.Receivers["ops_mail"] = config.ReceiverConfig{
		Type: "email",
		To:   nil,
	}

	err := cfg.Validate()

	assertErrorContains(t, err, "receiver ops_mail to is required")
}

func TestValidateRequiresSMTPWhenEmailProviderEnabledAndUsedByDefaultReceivers(t *testing.T) {
	cfg := validConfig()
	cfg.Providers.Email.SMTP.Host = ""
	cfg.Providers.Email.SMTP.Port = 0
	cfg.Providers.Email.SMTP.From = ""

	err := cfg.Validate()

	assertErrorContains(t, err, "providers.email.smtp.host is required when enabled email receivers are referenced")
}

func TestValidateRequiresSMTPWhenEmailProviderEnabledAndUsedByRouteReceivers(t *testing.T) {
	cfg := validConfig()
	cfg.Routing.DefaultReceivers = []string{"ops_feishu"}
	cfg.Routing.Routes = []config.RouteConfig{
		{
			Name:      "email-route",
			Receivers: []string{"ops_mail"},
		},
	}
	cfg.Providers.Email.SMTP.Host = ""

	err := cfg.Validate()

	assertErrorContains(t, err, "providers.email.smtp.host is required when enabled email receivers are referenced")
}

func TestValidateAllowsDisabledEmailProviderWithReferencedEmailReceiver(t *testing.T) {
	cfg := validConfig()
	cfg.Providers.Email.Enabled = false
	cfg.Providers.Email.SMTP = config.SMTPConfig{}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate returned error: %v", err)
	}
}

func TestValidateRejectsInvalidFeishuTimeout(t *testing.T) {
	cfg := validConfig()
	cfg.Providers.Feishu.Timeout = "not-a-duration"

	err := cfg.Validate()

	assertErrorContains(t, err, "providers.feishu.timeout must be a valid duration")
}

func TestValidateRejectsInvalidEmailTimeout(t *testing.T) {
	cfg := validConfig()
	cfg.Providers.Email.Timeout = "not-a-duration"

	err := cfg.Validate()

	assertErrorContains(t, err, "providers.email.timeout must be a valid duration")
}

func TestValidateWebConfigRequiresAdminUsernameWhenEnabled(t *testing.T) {
	cfg := validConfig()
	cfg.Web = config.WebConfig{
		Enabled:           true,
		AdminPasswordHash: "$2a$12$abcdefghijklmnopqrstuuJ0LYC0Ik4F1Yo0U/8SLc7cE0G2M",
		SessionSecret:     "secret",
	}

	err := cfg.Validate()

	assertErrorContains(t, err, "web.admin_username is required when web.enabled is true")
}

func TestValidateWebConfigRequiresAdminPasswordHashWhenEnabled(t *testing.T) {
	cfg := validConfig()
	cfg.Web = config.WebConfig{
		Enabled:       true,
		AdminUsername: "admin",
		SessionSecret: "secret",
	}

	err := cfg.Validate()

	assertErrorContains(t, err, "web.admin_password_hash is required when web.enabled is true")
}

func TestValidateWebConfigRequiresSessionSecretWhenEnabled(t *testing.T) {
	cfg := validConfig()
	cfg.Web = config.WebConfig{
		Enabled:           true,
		AdminUsername:     "admin",
		AdminPasswordHash: "$2a$12$abcdefghijklmnopqrstuuJ0LYC0Ik4F1Yo0U/8SLc7cE0G2M",
	}

	err := cfg.Validate()

	assertErrorContains(t, err, "web.session_secret is required when web.enabled is true")
}

func TestValidateStorageConfigRequiresSQLitePath(t *testing.T) {
	cfg := validConfig()
	cfg.Storage.SQLitePath = ""

	err := cfg.Validate()

	assertErrorContains(t, err, "storage.sqlite_path is required")
}

func TestValidateStorageConfigRequiresPositiveRetentionDaysDefault(t *testing.T) {
	cfg := validConfig()
	cfg.Storage.RetentionDaysDefault = 0

	err := cfg.Validate()

	assertErrorContains(t, err, "storage.retention_days_default must be greater than 0")
}

func loadConfigFromString(t *testing.T, content string) (*config.Config, error) {
	t.Helper()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(strings.TrimSpace(content)), 0o600); err != nil {
		t.Fatal(err)
	}

	return config.Load(cfgPath)
}

func validConfig() *config.Config {
	return &config.Config{
		Server: config.ServerConfig{
			Listen:   ":8080",
			LogLevel: "info",
		},
		Providers: config.ProvidersConfig{
			Feishu: config.FeishuProvider{
				Enabled:            true,
				Timeout:            "5s",
				InsecureSkipVerify: false,
				CAFile:             "",
			},
			Email: config.EmailProvider{
				Enabled: true,
				Timeout: "15s",
				SMTP: config.SMTPConfig{
					Host: "smtp.example.com",
					Port: 465,
					From: "alert@example.com",
				},
			},
		},
		Receivers: map[string]config.ReceiverConfig{
			"ops_feishu": {
				Type:    "feishu",
				Webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/test",
			},
			"ops_mail": {
				Type: "email",
				To:   []string{"ops@example.com"},
			},
		},
		Routing: config.RoutingConfig{
			DefaultReceivers: []string{"ops_feishu", "ops_mail"},
		},
		Render: config.RenderConfig{
			Title:    "监控告警通知",
			Timezone: "Asia/Shanghai",
		},
		Storage: config.StorageConfig{
			SQLitePath:           "/data/alert-forwarder.db",
			RetentionDaysDefault: 15,
		},
	}
}

func assertErrorContains(t *testing.T, err error, want string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected error containing %q, got nil", want)
	}

	if !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got %q", want, err.Error())
	}
}
