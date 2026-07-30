package kubeaccess

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

const (
	ModeInCluster  = "in_cluster"
	ModeConfigured = "configured"

	serviceAccountTokenFile = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	serviceAccountCAFile    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)

type Settings struct {
	ConnectionMode     string
	URL                string
	Timeout            string
	BearerToken        string
	InsecureSkipVerify bool
	CAFile             string
}

type Resolved struct {
	ConnectionMode     string
	URL                string
	Timeout            string
	BearerToken        string
	InsecureSkipVerify bool
	CAFile             string
}

func NormalizeMode(mode, configuredURL string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeInCluster:
		return ModeInCluster
	case ModeConfigured:
		return ModeConfigured
	case "":
		if strings.TrimSpace(configuredURL) != "" {
			return ModeConfigured
		}
		return ModeInCluster
	default:
		return strings.ToLower(strings.TrimSpace(mode))
	}
}

func ValidateMode(mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeInCluster, ModeConfigured:
		return nil
	default:
		return fmt.Errorf("不支持的 Kubernetes 连接模式 %q", mode)
	}
}

func Resolve(settings Settings) (Resolved, error) {
	mode := NormalizeMode(settings.ConnectionMode, settings.URL)
	if err := ValidateMode(mode); err != nil {
		return Resolved{}, err
	}
	resolved := Resolved{
		ConnectionMode: mode,
		Timeout:        firstNonEmpty(settings.Timeout, "5s"),
	}
	if mode == ModeConfigured {
		resolved.URL = strings.TrimRight(strings.TrimSpace(settings.URL), "/")
		if resolved.URL == "" {
			return Resolved{}, fmt.Errorf("使用基础设置中的 Kubernetes 连接时，Kubernetes API 地址不能为空")
		}
		if _, err := url.ParseRequestURI(resolved.URL); err != nil {
			return Resolved{}, fmt.Errorf("Kubernetes API 地址无效: %w", err)
		}
		parsedURL, _ := url.Parse(resolved.URL)
		if (parsedURL.Scheme != "https" && parsedURL.Scheme != "http") || strings.TrimSpace(parsedURL.Host) == "" {
			return Resolved{}, fmt.Errorf("Kubernetes API 地址必须是完整的 http 或 https URL")
		}
		resolved.BearerToken = strings.TrimSpace(settings.BearerToken)
		resolved.InsecureSkipVerify = settings.InsecureSkipVerify
		resolved.CAFile = strings.TrimSpace(settings.CAFile)
		return resolved, nil
	}

	host := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_HOST"))
	port := firstNonEmpty(os.Getenv("KUBERNETES_SERVICE_PORT_HTTPS"), os.Getenv("KUBERNETES_SERVICE_PORT"), "443")
	if host == "" {
		return Resolved{}, fmt.Errorf("Alert Forwarder 当前不在 Kubernetes 集群内，无法使用当前集群连接")
	}
	tokenRaw, err := os.ReadFile(serviceAccountTokenFile)
	if err != nil {
		return Resolved{}, fmt.Errorf("读取当前集群 ServiceAccount Token 失败: %w", err)
	}
	if strings.TrimSpace(string(tokenRaw)) == "" {
		return Resolved{}, fmt.Errorf("当前集群 ServiceAccount Token 为空")
	}
	resolved.URL = "https://" + host + ":" + port
	resolved.BearerToken = strings.TrimSpace(string(tokenRaw))
	if _, err := os.Stat(serviceAccountCAFile); err == nil {
		resolved.CAFile = serviceAccountCAFile
	}
	return resolved, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
