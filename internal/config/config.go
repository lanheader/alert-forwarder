package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"alert-forwarder/internal/kubeaccess"

	"gopkg.in/yaml.v3"
)

var envPlaceholderPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

type Config struct {
	Server    ServerConfig              `yaml:"server"`
	Providers ProvidersConfig           `yaml:"providers"`
	Receivers map[string]ReceiverConfig `yaml:"receivers"`
	Routing   RoutingConfig             `yaml:"routing"`
	Render    RenderConfig              `yaml:"render"`
	Web       WebConfig                 `yaml:"web"`
	Storage   StorageConfig             `yaml:"storage"`
	Inspect   InspectConfig             `yaml:"inspect"`
}

type ServerConfig struct {
	Listen       string `yaml:"listen"`
	LogLevel     string `yaml:"log_level"`
	ReadTimeout  string `yaml:"read_timeout"`
	WriteTimeout string `yaml:"write_timeout"`
}

type ProvidersConfig struct {
	Feishu FeishuProvider `yaml:"feishu"`
	Email  EmailProvider  `yaml:"email"`
}

type FeishuProvider struct {
	Enabled            bool   `yaml:"enabled"`
	Timeout            string `yaml:"timeout"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify"`
	CAFile             string `yaml:"ca_file"`
}

type EmailProvider struct {
	Enabled bool       `yaml:"enabled"`
	Timeout string     `yaml:"timeout"`
	SMTP    SMTPConfig `yaml:"smtp"`
}

type SMTPConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	From     string `yaml:"from"`
	UseTLS   bool   `yaml:"use_tls"`
}

type ReceiverConfig struct {
	Type               string     `yaml:"type"`
	Webhook            string     `yaml:"webhook,omitempty"`
	Secret             string     `yaml:"secret,omitempty"`
	To                 []string   `yaml:"to,omitempty"`
	Timeout            string     `yaml:"timeout,omitempty"`
	InsecureSkipVerify bool       `yaml:"insecure_skip_verify,omitempty"`
	CAFile             string     `yaml:"ca_file,omitempty"`
	SMTP               SMTPConfig `yaml:"smtp,omitempty"`
}

type RoutingConfig struct {
	DefaultReceivers []string      `yaml:"default_receivers"`
	Routes           []RouteConfig `yaml:"routes"`
}

type RouteConfig struct {
	Name      string              `yaml:"name"`
	Match     map[string][]string `yaml:"match"`
	Mode      string              `yaml:"mode"`
	Receivers []string            `yaml:"receivers"`
}

type RenderConfig struct {
	Title                string            `yaml:"title"`
	Timezone             string            `yaml:"timezone"`
	LevelFieldCandidates []string          `yaml:"level_field_candidates"`
	Colors               map[string]string `yaml:"colors"`
}

type WebConfig struct {
	Enabled           bool   `yaml:"enabled"`
	AdminUsername     string `yaml:"admin_username"`
	AdminPasswordHash string `yaml:"admin_password_hash"`
	SessionSecret     string `yaml:"session_secret"`
}

type StorageConfig struct {
	SQLitePath           string `yaml:"sqlite_path"`
	RetentionDaysDefault int    `yaml:"retention_days_default"`
}

type InspectConfig struct {
	Enabled            bool                    `yaml:"enabled"`
	ClusterName        string                  `yaml:"cluster_name"`
	DefaultNamespace   string                  `yaml:"default_namespace"`
	DefaultWindowHours int                     `yaml:"default_window_hours"`
	MicroserviceJob    string                  `yaml:"microservice_job"`
	MiddlewareApps     []string                `yaml:"middleware_apps"`
	Kubernetes         InspectDataSourceConfig `yaml:"kubernetes"`
	Prometheus         InspectDataSourceConfig `yaml:"prometheus"`
	Loki               InspectDataSourceConfig `yaml:"loki"`
	ComponentEndpoints []InspectEndpointConfig `yaml:"component_endpoints"`
}

type InspectDataSourceConfig struct {
	ConnectionMode     string `yaml:"connection_mode,omitempty"`
	URL                string `yaml:"url"`
	Timeout            string `yaml:"timeout"`
	BearerToken        string `yaml:"bearer_token"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify"`
	CAFile             string `yaml:"ca_file"`
}

type InspectEndpointConfig struct {
	Category      string `yaml:"category"`
	Name          string `yaml:"name"`
	URL           string `yaml:"url"`
	Timeout       string `yaml:"timeout"`
	ExpectStatus  int    `yaml:"expect_status"`
	ContainsText  string `yaml:"contains_text"`
	SkipTLSVerify bool   `yaml:"skip_tls_verify"`
	CAFile        string `yaml:"ca_file"`
}

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	expanded := expandEnvPlaceholders(string(raw))

	var cfg Config
	decoder := yaml.NewDecoder(strings.NewReader(expanded))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) Validate() error {
	if strings.TrimSpace(c.Server.Listen) == "" {
		return fmt.Errorf("server.listen is required")
	}

	if err := validateDuration("providers.feishu.timeout", c.Providers.Feishu.Timeout); err != nil {
		return err
	}
	if err := validateDuration("providers.email.timeout", c.Providers.Email.Timeout); err != nil {
		return err
	}
	if err := validateWebConfig(c.Web); err != nil {
		return err
	}
	if err := validateStorageConfig(c.Storage); err != nil {
		return err
	}
	if err := validateInspectConfig(c.Inspect); err != nil {
		return err
	}

	legacyNotificationsConfigured := len(c.Receivers) > 0 || len(c.Routing.DefaultReceivers) > 0 || len(c.Routing.Routes) > 0
	if !legacyNotificationsConfigured {
		return nil
	}

	if len(c.Routing.DefaultReceivers) == 0 {
		return fmt.Errorf("routing.default_receivers is required")
	}

	referencedReceivers := make(map[string]struct{})

	for _, receiverName := range c.Routing.DefaultReceivers {
		if _, ok := c.Receivers[receiverName]; !ok {
			return fmt.Errorf("routing.default_receivers references unknown receiver %q", receiverName)
		}
		referencedReceivers[receiverName] = struct{}{}
	}

	for idx, route := range c.Routing.Routes {
		for _, receiverName := range route.Receivers {
			if _, ok := c.Receivers[receiverName]; !ok {
				return fmt.Errorf("routing.routes[%d].receivers references unknown receiver %q", idx, receiverName)
			}
			referencedReceivers[receiverName] = struct{}{}
		}
	}

	emailReceiverReferenced := false

	for name, receiver := range c.Receivers {
		switch receiver.Type {
		case "feishu":
			if strings.TrimSpace(receiver.Webhook) == "" {
				return fmt.Errorf("receiver %s webhook is required", name)
			}
		case "email":
			if len(receiver.To) == 0 {
				return fmt.Errorf("receiver %s to is required", name)
			}
			if _, ok := referencedReceivers[name]; ok {
				emailReceiverReferenced = true
			}
		default:
			return fmt.Errorf("receiver %s has unsupported type %q", name, receiver.Type)
		}
	}

	if c.Providers.Email.Enabled && emailReceiverReferenced {
		if strings.TrimSpace(c.Providers.Email.SMTP.Host) == "" {
			return fmt.Errorf("providers.email.smtp.host is required when enabled email receivers are referenced")
		}
		if c.Providers.Email.SMTP.Port == 0 {
			return fmt.Errorf("providers.email.smtp.port is required when enabled email receivers are referenced")
		}
		if strings.TrimSpace(c.Providers.Email.SMTP.From) == "" {
			return fmt.Errorf("providers.email.smtp.from is required when enabled email receivers are referenced")
		}
	}

	return nil
}

func validateWebConfig(web WebConfig) error {
	if !web.Enabled {
		return nil
	}

	if strings.TrimSpace(web.AdminUsername) == "" {
		return fmt.Errorf("web.admin_username is required when web.enabled is true")
	}
	if strings.TrimSpace(web.AdminPasswordHash) == "" {
		return fmt.Errorf("web.admin_password_hash is required when web.enabled is true")
	}
	if strings.TrimSpace(web.SessionSecret) == "" {
		return fmt.Errorf("web.session_secret is required when web.enabled is true")
	}

	return nil
}

func validateStorageConfig(storage StorageConfig) error {
	if strings.TrimSpace(storage.SQLitePath) == "" {
		return fmt.Errorf("storage.sqlite_path is required")
	}
	if storage.RetentionDaysDefault <= 0 {
		return fmt.Errorf("storage.retention_days_default must be greater than 0")
	}

	return nil
}

func validateInspectConfig(inspect InspectConfig) error {
	if inspect.DefaultWindowHours < 0 {
		return fmt.Errorf("inspect.default_window_hours must be greater than or equal to 0")
	}

	if err := validateDuration("inspect.prometheus.timeout", inspect.Prometheus.Timeout); err != nil {
		return err
	}
	if err := validateDuration("inspect.kubernetes.timeout", inspect.Kubernetes.Timeout); err != nil {
		return err
	}
	kubernetesMode := kubeaccess.NormalizeMode(inspect.Kubernetes.ConnectionMode, inspect.Kubernetes.URL)
	if err := kubeaccess.ValidateMode(kubernetesMode); err != nil {
		return fmt.Errorf("inspect.kubernetes.connection_mode: %w", err)
	}
	if kubernetesMode == kubeaccess.ModeConfigured && strings.TrimSpace(inspect.Kubernetes.URL) == "" {
		return fmt.Errorf("inspect.kubernetes.url is required when connection_mode is %q", kubeaccess.ModeConfigured)
	}
	if err := validateDuration("inspect.loki.timeout", inspect.Loki.Timeout); err != nil {
		return err
	}

	for idx, endpoint := range inspect.ComponentEndpoints {
		if strings.TrimSpace(endpoint.Name) == "" {
			return fmt.Errorf("inspect.component_endpoints[%d].name is required", idx)
		}
		if strings.TrimSpace(endpoint.URL) == "" {
			return fmt.Errorf("inspect.component_endpoints[%d].url is required", idx)
		}
		if err := validateDuration(fmt.Sprintf("inspect.component_endpoints[%d].timeout", idx), endpoint.Timeout); err != nil {
			return err
		}
		if endpoint.ExpectStatus < 0 {
			return fmt.Errorf("inspect.component_endpoints[%d].expect_status must be greater than or equal to 0", idx)
		}
	}

	return nil
}

func expandEnvPlaceholders(raw string) string {
	return envPlaceholderPattern.ReplaceAllStringFunc(raw, func(match string) string {
		name := match[2 : len(match)-1]
		return os.Getenv(name)
	})
}

func validateDuration(fieldName, value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	if _, err := time.ParseDuration(value); err != nil {
		return fmt.Errorf("%s must be a valid duration: %w", fieldName, err)
	}

	return nil
}
