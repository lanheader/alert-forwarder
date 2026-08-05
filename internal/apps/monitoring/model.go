package monitoring

import (
	"strings"
	"time"
)

const (
	ModeForm = "form"
	ModeYAML = "yaml"
)

// Config 是监控系统在页面中维护的完整期望状态。
type Config struct {
	Stack            StackSpec            `json:"stack"`
	VictoriaMetrics  VictoriaMetricsSpec  `json:"victoria_metrics"`
	Loki             LokiSpec             `json:"loki"`
	Alertmanager     AlertmanagerSpec     `json:"alertmanager"`
	SyncToken        string               `json:"sync_token,omitempty"`
	LegacyPrometheus *VictoriaMetricsSpec `json:"prometheus,omitempty"`
}

type StackSpec struct {
	Namespace            string                     `json:"namespace"`
	ControlPlaneURL      string                     `json:"control_plane_url"`
	ImageRegistry        string                     `json:"image_registry"`
	ImagePullSecret      string                     `json:"image_pull_secret"`
	StorageClass         string                     `json:"storage_class"`
	ServiceType          string                     `json:"service_type"`
	Common               CommonConfigSpec           `json:"common"`
	RedisExporter        RedisExporterSpec          `json:"redis_exporter"`
	Modules              ModuleSpec                 `json:"modules"`
	Storage              StorageSpec                `json:"storage"`
	Images               ImageSpec                  `json:"images"`
	Resources            ComponentLimits            `json:"resources"`
	MonitoringComponents map[string]ApplicationSpec `json:"monitoring_components"`
	Manifests            map[string]string          `json:"manifests"`
	Applications         map[string]ApplicationSpec `json:"applications"`
}

type CommonConfigSpec struct {
	SelectedEnvironment string                  `json:"selected_environment"`
	Environments        []CommonEnvironmentSpec `json:"environments"`
	DefaultNamespace    string                  `json:"default_namespace"`
	Database            CommonDatabaseSpec      `json:"database"`
}

type CommonEnvironmentSpec struct {
	Key             string             `json:"key"`
	Name            string             `json:"name"`
	Namespace       string             `json:"namespace"`
	ControlPlaneURL string             `json:"control_plane_url"`
	ImageRegistry   string             `json:"image_registry"`
	ImagePullSecret string             `json:"image_pull_secret"`
	StorageClass    string             `json:"storage_class"`
	ServiceType     string             `json:"service_type"`
	Database        CommonDatabaseSpec `json:"database"`
}

type CommonDatabaseSpec struct {
	Host               string `json:"host"`
	Port               string `json:"port"`
	User               string `json:"user"`
	Password           string `json:"password"`
	NacosDBName        string `json:"nacos_db_name"`
	XXLJobDBName       string `json:"xxljob_db_name"`
	ApolloConfigDBName string `json:"apollo_config_db_name"`
	ApolloPortalDBName string `json:"apollo_portal_db_name"`
}

// RedisExporterSpec 是 redis-exporter 的连接参数。密码只引用已有 Secret。
type RedisExporterSpec struct {
	Address              string `json:"address"`
	PasswordSecretName   string `json:"password_secret_name"`
	PasswordSecretKey    string `json:"password_secret_key"`
	SkipLatencyHistogram bool   `json:"skip_latency_histogram"`
}

type ModuleSpec struct {
	VMAgent          bool `json:"vmagent"`
	VictoriaMetrics  bool `json:"victoria_metrics"`
	VMAlert          bool `json:"vmalert"`
	Alertmanager     bool `json:"alertmanager"`
	KubeStateMetrics bool `json:"kube_state_metrics"`
	NodeExporter     bool `json:"node_exporter"`
	Grafana          bool `json:"grafana"`
	Loki             bool `json:"loki"`
	Alloy            bool `json:"alloy"`
	MetricsServer    bool `json:"metrics_server"`
	RedisExporter    bool `json:"redis_exporter"`
	LegacyPrometheus bool `json:"prometheus,omitempty"`
	LegacyPromtail   bool `json:"promtail,omitempty"`
}

type StorageSpec struct {
	VictoriaMetricsSize  string `json:"victoria_metrics_size"`
	VMAgentQueueSize     string `json:"vmagent_queue_size"`
	AlertmanagerSize     string `json:"alertmanager_size"`
	LokiSize             string `json:"loki_size"`
	GrafanaSize          string `json:"grafana_size"`
	LegacyPrometheusSize string `json:"prometheus_size,omitempty"`
}

type ImageSpec struct {
	VMAgent          string `json:"vmagent"`
	VictoriaMetrics  string `json:"victoria_metrics"`
	VMAlert          string `json:"vmalert"`
	Alertmanager     string `json:"alertmanager"`
	KubeStateMetrics string `json:"kube_state_metrics"`
	NodeExporter     string `json:"node_exporter"`
	Grafana          string `json:"grafana"`
	Loki             string `json:"loki"`
	Alloy            string `json:"alloy"`
	MetricsServer    string `json:"metrics_server"`
	RedisExporter    string `json:"redis_exporter"`
	ConfigSync       string `json:"config_sync"`
	LegacyPrometheus string `json:"prometheus,omitempty"`
	LegacyPromtail   string `json:"promtail,omitempty"`
}

type ComponentLimits struct {
	VMAgent          ResourceSpec  `json:"vmagent"`
	VictoriaMetrics  ResourceSpec  `json:"victoria_metrics"`
	VMAlert          ResourceSpec  `json:"vmalert"`
	Alertmanager     ResourceSpec  `json:"alertmanager"`
	KubeStateMetrics ResourceSpec  `json:"kube_state_metrics"`
	NodeExporter     ResourceSpec  `json:"node_exporter"`
	Grafana          ResourceSpec  `json:"grafana"`
	Loki             ResourceSpec  `json:"loki"`
	Alloy            ResourceSpec  `json:"alloy"`
	MetricsServer    ResourceSpec  `json:"metrics_server"`
	RedisExporter    ResourceSpec  `json:"redis_exporter"`
	LegacyPrometheus *ResourceSpec `json:"prometheus,omitempty"`
}

type ResourceSpec struct {
	RequestCPU    string `json:"request_cpu"`
	RequestMemory string `json:"request_memory"`
	LimitCPU      string `json:"limit_cpu"`
	LimitMemory   string `json:"limit_memory"`
}

// ApplicationSpec 描述应用商店中的标准应用或用户导入的应用。
type ApplicationSpec struct {
	Key          string                 `json:"key"`
	Name         string                 `json:"name"`
	Category     string                 `json:"category"`
	Description  string                 `json:"description"`
	BuiltIn      bool                   `json:"built_in"`
	Dependencies []string               `json:"dependencies,omitempty"`
	Enabled      bool                   `json:"enabled"`
	Manifest     string                 `json:"manifest"`
	Parameters   []ApplicationParameter `json:"parameters"`
	Values       map[string]string      `json:"values"`
}

type ApplicationParameter struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Default     string `json:"default"`
	Required    bool   `json:"required"`
}

type VictoriaMetricsSpec struct {
	Mode                string      `json:"mode,omitempty"`
	ConfigMode          string      `json:"config_mode"`
	RulesMode           string      `json:"rules_mode"`
	EvaluationInterval  string      `json:"evaluation_interval"`
	ScrapeInterval      string      `json:"scrape_interval"`
	ConfigCheckInterval string      `json:"config_check_interval"`
	Retention           string      `json:"retention"`
	Jobs                []ScrapeJob `json:"jobs"`
	RuleGroups          []RuleGroup `json:"rule_groups"`
	RawConfigYAML       string      `json:"raw_config_yaml"`
	RawRulesYAML        string      `json:"raw_rules_yaml"`
}

type ScrapeJob struct {
	ID                    string            `json:"id"`
	Name                  string            `json:"name"`
	Enabled               bool              `json:"enabled"`
	Type                  string            `json:"type"`
	Scheme                string            `json:"scheme"`
	MetricsPath           string            `json:"metrics_path"`
	Interval              string            `json:"interval"`
	Timeout               string            `json:"timeout"`
	StaticTargets         []string          `json:"static_targets"`
	Namespaces            []string          `json:"namespaces"`
	AppLabel              string            `json:"app_label"`
	AppPattern            string            `json:"app_pattern"`
	PortName              string            `json:"port_name"`
	PortNumber            int               `json:"port_number"`
	PortNameLabel         string            `json:"port_name_label"`
	MetricsPathAnnotation string            `json:"metrics_path_annotation"`
	HonorLabels           bool              `json:"honor_labels"`
	SelectorLabels        map[string]string `json:"selector_labels"`
	LabelMappings         map[string]string `json:"label_mappings"`
	ExtraLabels           map[string]string `json:"extra_labels"`
}

type RuleGroup struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Interval string      `json:"interval"`
	Enabled  bool        `json:"enabled"`
	Rules    []AlertRule `json:"rules"`
}

type AlertRule struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Enabled     bool              `json:"enabled"`
	Expr        string            `json:"expr"`
	For         string            `json:"for"`
	Severity    string            `json:"severity"`
	Dimension   string            `json:"dimension"`
	Summary     string            `json:"summary"`
	Description string            `json:"description"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
}

type LokiSpec struct {
	RulesMode          string      `json:"rules_mode"`
	EvaluationInterval string      `json:"evaluation_interval"`
	PollInterval       string      `json:"poll_interval"`
	RuleGroups         []RuleGroup `json:"rule_groups"`
	RawRulesYAML       string      `json:"raw_rules_yaml"`
}

type AlertmanagerSpec struct {
	Mode            string        `json:"mode"`
	ResolveTimeout  string        `json:"resolve_timeout"`
	GroupBy         []string      `json:"group_by"`
	GroupWait       string        `json:"group_wait"`
	GroupInterval   string        `json:"group_interval"`
	RepeatInterval  string        `json:"repeat_interval"`
	DefaultReceiver string        `json:"default_receiver"`
	Receivers       []AMReceiver  `json:"receivers"`
	Routes          []AMRoute     `json:"routes"`
	InhibitRules    []InhibitRule `json:"inhibit_rules"`
	RawYAML         string        `json:"raw_yaml"`
}

type AMReceiver struct {
	Name         string `json:"name"`
	WebhookURL   string `json:"webhook_url"`
	SendResolved bool   `json:"send_resolved"`
}

type AMRoute struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Enabled        bool      `json:"enabled"`
	Priority       int       `json:"priority"`
	Receiver       string    `json:"receiver"`
	Continue       bool      `json:"continue"`
	Matchers       []Matcher `json:"matchers"`
	GroupBy        []string  `json:"group_by"`
	GroupWait      string    `json:"group_wait"`
	GroupInterval  string    `json:"group_interval"`
	RepeatInterval string    `json:"repeat_interval"`
}

type Matcher struct {
	Label    string `json:"label"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

type InhibitRule struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Enabled        bool      `json:"enabled"`
	SourceMatchers []Matcher `json:"source_matchers"`
	TargetMatchers []Matcher `json:"target_matchers"`
	Equal          []string  `json:"equal"`
}

type Bundle struct {
	StackYAML        string `json:"stack_yaml"`
	VMAgentYAML      string `json:"vmagent_yaml"`
	VMAlertRulesYAML string `json:"vmalert_rules_yaml"`
	LokiRulesYAML    string `json:"loki_rules_yaml"`
	AlertmanagerYAML string `json:"alertmanager_yaml"`
	Checksum         string `json:"checksum"`
}

type InstallSelection struct {
	Applications []string `json:"applications,omitempty"`
	Modules      []string `json:"modules,omitempty"`
}

func (s InstallSelection) Empty() bool {
	for _, values := range [][]string{s.Applications, s.Modules} {
		for _, value := range values {
			if strings.TrimSpace(value) != "" {
				return false
			}
		}
	}
	return true
}

type Revision struct {
	ID               int64     `json:"id"`
	Version          int       `json:"version"`
	Status           string    `json:"status"`
	Checksum         string    `json:"checksum"`
	ChangeSummary    string    `json:"change_summary"`
	CreatedBy        string    `json:"created_by"`
	CreatedAt        time.Time `json:"created_at"`
	StackYAML        string    `json:"stack_yaml,omitempty"`
	VMAgentYAML      string    `json:"vmagent_yaml,omitempty"`
	VMAlertRulesYAML string    `json:"vmalert_rules_yaml,omitempty"`
	LokiRulesYAML    string    `json:"loki_rules_yaml,omitempty"`
	AlertmanagerYAML string    `json:"alertmanager_yaml,omitempty"`
}

type HTTPTargetGroup struct {
	Targets []string          `json:"targets"`
	Labels  map[string]string `json:"labels,omitempty"`
}

type Deployment struct {
	ID          int64          `json:"id"`
	RevisionID  int64          `json:"revision_id"`
	Operation   string         `json:"operation"`
	Status      string         `json:"status"`
	Summary     string         `json:"summary"`
	Details     map[string]any `json:"details"`
	StartedBy   string         `json:"started_by"`
	StartedAt   time.Time      `json:"started_at"`
	CompletedAt *time.Time     `json:"completed_at,omitempty"`
}

type State struct {
	Config           Config                     `json:"config"`
	Catalog          map[string]ApplicationSpec `json:"catalog,omitempty"`
	ActiveRevisionID int64                      `json:"active_revision_id"`
	ActiveRevision   *Revision                  `json:"active_revision,omitempty"`
	Revisions        []Revision                 `json:"revisions"`
	Deployments      []Deployment               `json:"deployments"`
}

type ClusterCheck struct {
	Connected             bool                        `json:"connected"`
	Version               string                      `json:"version"`
	Architecture          []string                    `json:"architectures"`
	StorageClasses        []string                    `json:"storage_classes"`
	Namespaces            []string                    `json:"namespaces"`
	Permissions           []PermissionCheck           `json:"permissions"`
	ApplicationPreflights []ApplicationPreflightCheck `json:"application_preflights"`
	MonitoringPreflights  []ApplicationPreflightCheck `json:"monitoring_preflights"`
	Warnings              []string                    `json:"warnings"`
}

type ApplicationPreflightCheck struct {
	Application     string           `json:"application"`
	Name            string           `json:"name"`
	Category        string           `json:"category"`
	Namespace       string           `json:"namespace"`
	Success         bool             `json:"success"`
	ResourceCount   int              `json:"resource_count"`
	CheckedResource int              `json:"checked_resource_count"`
	Error           string           `json:"error,omitempty"`
	Resources       []ResourceResult `json:"resources,omitempty"`
}

type PermissionCheck struct {
	Resource     string `json:"resource"`
	ResourceName string `json:"resource_name,omitempty"`
	Namespace    string `json:"namespace,omitempty"`
	Verb         string `json:"verb"`
	Allowed      bool   `json:"allowed"`
}
