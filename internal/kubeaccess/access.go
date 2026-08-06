package kubeaccess

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

const (
	// ModeInCluster 仅用于兼容历史配置，运行时统一迁移为 configured。
	ModeInCluster  = "in_cluster"
	ModeConfigured = "configured"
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
	case "", ModeInCluster, ModeConfigured:
		return ModeConfigured
	default:
		return strings.ToLower(strings.TrimSpace(mode))
	}
}

func ValidateMode(mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeConfigured:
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
		ConnectionMode: ModeConfigured,
		Timeout:        firstNonEmpty(settings.Timeout, "5s"),
	}
	resolved.URL = strings.TrimRight(strings.TrimSpace(settings.URL), "/")
	if resolved.URL == "" {
		return Resolved{}, fmt.Errorf("请先在基础设置中配置 Kubernetes API 地址")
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

// LoadCA 支持文件路径或直接粘贴的 PEM 证书，便于只通过基础设置连接外部集群。
func LoadCA(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if strings.Contains(value, "-----BEGIN CERTIFICATE-----") {
		return []byte(value), nil
	}
	raw, err := os.ReadFile(value)
	if err != nil {
		return nil, fmt.Errorf("读取 Kubernetes CA 证书失败: %w", err)
	}
	return raw, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
