package monitoring

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const AppName = "monitoring"

var ErrInvalidSyncToken = errors.New("invalid monitoring sync token")
var ErrDiscoveryJobNotFound = errors.New("dynamic discovery job not found")
var ErrInstallSelectionRequired = errors.New("install selection is required")

type Preview struct {
	Config Config `json:"config"`
	Bundle Bundle `json:"bundle"`
}

type SyncBundle struct {
	Version  int               `json:"version"`
	Checksum string            `json:"checksum"`
	Files    map[string]string `json:"files"`
}

type KubernetesAccess struct {
	ConnectionMode     string
	URL                string
	BearerToken        string
	CAFile             string
	InsecureSkipVerify bool
	Timeout            string
}

type ResourceResult struct {
	APIVersion string `json:"api_version"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
	Action     string `json:"action"`
	Success    bool   `json:"success"`
	Message    string `json:"message,omitempty"`
}

type MiddlewareProbeTarget struct {
	Name           string
	Namespace      string
	Application    string
	Environment    string
	RouteScope     string
	WorkloadType   string
	MiddlewareType string
	Category       string
	Mode           string
	Scheme         string
	Host           string
	Port           int
	Path           string
}

func (t MiddlewareProbeTarget) URL() string {
	host := strings.TrimSpace(t.Host)
	path := strings.TrimSpace(t.Path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return fmt.Sprintf("%s://%s:%d%s", firstNonEmpty(strings.TrimSpace(t.Scheme), "http"), host, t.Port, path)
}

type PrometheusAccess struct {
	URL                string
	BearerToken        string
	CAFile             string
	InsecureSkipVerify bool
	Timeout            string
}

type PromQLCheck struct {
	Success     bool     `json:"success"`
	ResultType  string   `json:"result_type"`
	SeriesCount int      `json:"series_count"`
	Warnings    []string `json:"warnings"`
	Message     string   `json:"message"`
}

type MetricsQLSuggestions struct {
	Metrics []string `json:"metrics"`
	Labels  []string `json:"labels"`
}

type SyncOptions struct {
	Component   string
	Directory   string
	BaseURL     string
	TokenFile   string
	ReloadURL   string
	Interval    time.Duration
	Once        bool
	HTTPClient  *http.Client
	VMAgentTool string
	VMAlertTool string
	Amtool      string
}

type Service interface {
	State(context.Context) (State, error)
	GetRevision(context.Context, int64) (Revision, error)
	SaveDraft(context.Context, Config, string) (Config, error)
	Preview(context.Context, Config) (Preview, error)
	ApplicationManifest(context.Context, Config, string, bool) (string, error)
	Publish(context.Context, Config, string, string) (Revision, error)
	Activate(context.Context, Config, string, string) (Revision, error)
	Install(context.Context, Config, KubernetesAccess, string, InstallSelection) (Revision, Deployment, []ResourceResult, error)
	UninstallSelection(context.Context, Config, KubernetesAccess, string, InstallSelection, bool) (Deployment, []ResourceResult, error)
	Deploy(context.Context, int64, KubernetesAccess, string, bool) (Deployment, []ResourceResult, error)
	Rollback(context.Context, int64, KubernetesAccess, string) (Revision, Deployment, []ResourceResult, error)
	Uninstall(context.Context, KubernetesAccess, string, bool) (Deployment, []ResourceResult, error)
	Preflight(context.Context, KubernetesAccess, string, *Config) (ClusterCheck, error)
	StackStatus(context.Context, KubernetesAccess) (map[string]any, error)
	SyncBundle(context.Context, string, string) (SyncBundle, error)
	HTTPDiscovery(context.Context, string, string) ([]HTTPTargetGroup, string, error)
	TestPromQL(context.Context, PrometheusAccess, string) (PromQLCheck, error)
	TestLogQL(context.Context, PrometheusAccess, string) (PromQLCheck, error)
	LoadMetricsQLSuggestions(context.Context, PrometheusAccess) (MetricsQLSuggestions, error)
}
