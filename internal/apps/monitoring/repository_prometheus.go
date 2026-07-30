package monitoring

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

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

func TestPromQL(ctx context.Context, access PrometheusAccess, expression string) (PromQLCheck, error) {
	return testInstantQuery(ctx, access, expression, "PromQL", "/api/v1/query")
}

func TestLogQL(ctx context.Context, access PrometheusAccess, expression string) (PromQLCheck, error) {
	return testInstantQuery(ctx, access, expression, "LogQL", "/loki/api/v1/query")
}

func LoadMetricsQLSuggestions(ctx context.Context, access PrometheusAccess) (MetricsQLSuggestions, error) {
	client, baseURL, err := newPrometheusHTTPClient(access)
	if err != nil {
		return MetricsQLSuggestions{}, err
	}
	metrics, err := loadPrometheusStringValues(ctx, client, access, baseURL+"/api/v1/label/__name__/values")
	if err != nil {
		return MetricsQLSuggestions{}, fmt.Errorf("加载指标名称失败: %w", err)
	}
	labels, err := loadPrometheusStringValues(ctx, client, access, baseURL+"/api/v1/labels")
	if err != nil {
		return MetricsQLSuggestions{}, fmt.Errorf("加载指标标签失败: %w", err)
	}
	return MetricsQLSuggestions{
		Metrics: normalizeSuggestionValues(metrics, 4000),
		Labels:  normalizeSuggestionValues(labels, 500),
	}, nil
}

func testInstantQuery(ctx context.Context, access PrometheusAccess, expression, queryLanguage, apiPath string) (PromQLCheck, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return PromQLCheck{}, fmt.Errorf("%s 表达式不能为空", queryLanguage)
	}
	client, baseURL, err := newPrometheusHTTPClient(access)
	if err != nil {
		return PromQLCheck{}, err
	}
	endpoint := baseURL + apiPath + "?query=" + url.QueryEscape(expression)
	request, err := newPrometheusRequest(ctx, access, endpoint)
	if err != nil {
		return PromQLCheck{}, err
	}
	response, err := client.Do(request)
	if err != nil {
		return PromQLCheck{}, fmt.Errorf("查询 %s 数据源失败: %w", queryLanguage, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return PromQLCheck{}, err
	}
	var payload struct {
		Status    string   `json:"status"`
		Error     string   `json:"error"`
		ErrorType string   `json:"errorType"`
		Warnings  []string `json:"warnings"`
		Data      struct {
			ResultType string            `json:"resultType"`
			Result     []json.RawMessage `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return PromQLCheck{}, fmt.Errorf("解析 %s 响应失败: %w", queryLanguage, err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 || payload.Status != "success" {
		return PromQLCheck{}, fmt.Errorf("%s 校验失败: %s %s", queryLanguage, payload.ErrorType, payload.Error)
	}
	return PromQLCheck{
		Success: true, ResultType: payload.Data.ResultType, SeriesCount: len(payload.Data.Result),
		Warnings: payload.Warnings, Message: fmt.Sprintf("%s 可正常执行，当前命中 %d 条时间序列", queryLanguage, len(payload.Data.Result)),
	}, nil
}

func newPrometheusHTTPClient(access PrometheusAccess) (*http.Client, string, error) {
	baseURL := strings.TrimSuffix(strings.TrimSpace(access.URL), "/")
	if baseURL == "" {
		return nil, "", fmt.Errorf("尚未配置查询地址")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: access.InsecureSkipVerify} //nolint:gosec
	if !access.InsecureSkipVerify && strings.TrimSpace(access.CAFile) != "" {
		raw, err := os.ReadFile(access.CAFile)
		if err != nil {
			return nil, "", fmt.Errorf("读取指标数据源 CA 文件失败: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(raw) {
			return nil, "", fmt.Errorf("指标数据源 CA 文件不包含有效证书")
		}
		tlsConfig.RootCAs = pool
	}
	timeout := 10 * time.Second
	if parsed, err := time.ParseDuration(access.Timeout); err == nil && parsed > 0 {
		timeout = parsed
	}
	return &http.Client{Timeout: timeout, Transport: &http.Transport{TLSClientConfig: tlsConfig}}, baseURL, nil
}

func newPrometheusRequest(ctx context.Context, access PrometheusAccess, endpoint string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(access.BearerToken) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(access.BearerToken))
	}
	return request, nil
}

func loadPrometheusStringValues(ctx context.Context, client *http.Client, access PrometheusAccess, endpoint string) ([]string, error) {
	request, err := newPrometheusRequest(ctx, access, endpoint)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var payload struct {
		Status    string   `json:"status"`
		Error     string   `json:"error"`
		ErrorType string   `json:"errorType"`
		Data      []string `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("解析数据源响应失败: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 || payload.Status != "success" {
		return nil, fmt.Errorf("数据源查询失败: %s %s", payload.ErrorType, payload.Error)
	}
	return payload.Data, nil
}

func normalizeSuggestionValues(values []string, limit int) []string {
	unique := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			unique[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(unique))
	for value := range unique {
		result = append(result, value)
	}
	sort.Strings(result)
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result
}
