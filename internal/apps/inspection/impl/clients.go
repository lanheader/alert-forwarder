package impl

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type prometheusVectorRow struct {
	Labels map[string]string
	Value  float64
}

func queryPrometheusScalar(ctx context.Context, client *http.Client, baseURL, bearerToken, expr string) (float64, error) {
	rows, resultType, err := queryPrometheus(ctx, client, baseURL, bearerToken, expr)
	if err != nil {
		return 0, err
	}
	switch resultType {
	case "scalar":
		if len(rows) == 0 {
			return 0, nil
		}
		return rows[0].Value, nil
	case "vector":
		if len(rows) == 0 {
			return 0, nil
		}
		return rows[0].Value, nil
	default:
		return 0, fmt.Errorf("unsupported prometheus result type %q", resultType)
	}
}

func queryPrometheusVector(ctx context.Context, client *http.Client, baseURL, bearerToken, expr string) ([]prometheusVectorRow, error) {
	rows, _, err := queryPrometheus(ctx, client, baseURL, bearerToken, expr)
	return rows, err
}

func queryPrometheus(ctx context.Context, client *http.Client, baseURL, bearerToken, expr string) ([]prometheusVectorRow, string, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/") + "/api/v1/query")
	if err != nil {
		return nil, "", fmt.Errorf("parse prometheus url: %w", err)
	}
	query := u.Query()
	query.Set("query", expr)
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", fmt.Errorf("create prometheus request: %w", err)
	}
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("prometheus request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read prometheus response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("prometheus returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var envelope struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			ResultType string          `json:"resultType"`
			Result     json.RawMessage `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, "", fmt.Errorf("decode prometheus response: %w", err)
	}
	if envelope.Status != "success" {
		return nil, "", fmt.Errorf("prometheus query error: %s", firstNonEmpty(envelope.Error, "unknown error"))
	}

	switch envelope.Data.ResultType {
	case "scalar":
		var scalar []any
		if err := json.Unmarshal(envelope.Data.Result, &scalar); err != nil {
			return nil, "", fmt.Errorf("decode prometheus scalar: %w", err)
		}
		if len(scalar) != 2 {
			return nil, "", fmt.Errorf("unexpected prometheus scalar result")
		}
		value, err := parsePrometheusValue(scalar[1])
		if err != nil {
			return nil, "", err
		}
		return []prometheusVectorRow{{Value: value, Labels: map[string]string{}}}, "scalar", nil
	case "vector":
		var result []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
		}
		if err := json.Unmarshal(envelope.Data.Result, &result); err != nil {
			return nil, "", fmt.Errorf("decode prometheus vector: %w", err)
		}
		rows := make([]prometheusVectorRow, 0, len(result))
		for _, item := range result {
			if len(item.Value) != 2 {
				continue
			}
			value, err := parsePrometheusValue(item.Value[1])
			if err != nil {
				return nil, "", err
			}
			rows = append(rows, prometheusVectorRow{Labels: item.Metric, Value: value})
		}
		return rows, "vector", nil
	default:
		return nil, "", fmt.Errorf("unsupported prometheus result type %q", envelope.Data.ResultType)
	}
}

func parsePrometheusValue(value any) (float64, error) {
	switch typed := value.(type) {
	case string:
		parsed, err := strconv.ParseFloat(typed, 64)
		if err != nil {
			return 0, fmt.Errorf("parse prometheus value %q: %w", typed, err)
		}
		return parsed, nil
	case float64:
		return typed, nil
	default:
		return 0, fmt.Errorf("unsupported prometheus value type %T", value)
	}
}

func (c *Collector) kubernetesBearerToken() (string, error) {
	if c != nil && c.cfg != nil {
		if token := strings.TrimSpace(c.cfg.Inspect.Kubernetes.BearerToken); token != "" {
			return token, nil
		}
	}

	tokenPath := "/var/run/secrets/kubernetes.io/serviceaccount/token"
	data, err := os.ReadFile(tokenPath)
	if err == nil {
		if token := strings.TrimSpace(string(data)); token != "" {
			return token, nil
		}
	}

	return "", fmt.Errorf("kubernetes bearer token is empty")
}

func (c *Collector) listNamespacesByKubectl(ctx context.Context) ([]string, error) {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return nil, fmt.Errorf("kubectl not found")
	}

	cmd := exec.CommandContext(ctx, "kubectl", "get", "namespaces", "-o", "json", "--request-timeout=10s")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("run kubectl: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	var resp struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("decode kubectl namespaces: %w", err)
	}

	names := make([]string, 0, len(resp.Items))
	for _, item := range resp.Items {
		name := strings.TrimSpace(item.Metadata.Name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (c *Collector) listNamespacesByKubernetesAPI(ctx context.Context) ([]string, error) {
	if c == nil || c.cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	baseURL := firstNonEmpty(strings.TrimSpace(c.cfg.Inspect.Kubernetes.URL), inClusterKubernetesURL())
	if baseURL == "" {
		return nil, fmt.Errorf("kubernetes apiserver url is empty")
	}

	token, err := c.kubernetesBearerToken()
	if err != nil {
		return nil, err
	}

	client, err := c.newHTTPClient(
		firstNonEmpty(c.cfg.Inspect.Kubernetes.Timeout, "5s"),
		c.cfg.Inspect.Kubernetes.InsecureSkipVerify,
		firstNonEmpty(c.cfg.Inspect.Kubernetes.CAFile, defaultServiceAccountCAFile()),
	)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := queryKubernetesJSON(ctx, client, baseURL, token, "/api/v1/namespaces", &resp); err != nil {
		return nil, err
	}

	names := make([]string, 0, len(resp.Items))
	for _, item := range resp.Items {
		name := strings.TrimSpace(item.Metadata.Name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func inClusterKubernetesURL() string {
	host := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_HOST"))
	port := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_PORT"))
	if host == "" || port == "" {
		return ""
	}
	return "https://" + host + ":" + port
}

func defaultServiceAccountCAFile() string {
	path := "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

func queryKubernetesJSON(ctx context.Context, client *http.Client, baseURL, bearerToken, path string, out any) error {
	u := strings.TrimRight(baseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("create kubernetes request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("kubernetes request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read kubernetes response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("kubernetes returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode kubernetes response: %w", err)
	}
	return nil
}

func parseSQLiteTimeString(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}

	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05 +0000 UTC",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, raw)
		if err == nil {
			return parsed.UTC()
		}
	}

	return time.Time{}
}

func queryLokiLogs(ctx context.Context, client *http.Client, baseURL, bearerToken, query string, start, end time.Time, limit int) ([]LogEntry, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/") + "/loki/api/v1/query_range")
	if err != nil {
		return nil, fmt.Errorf("parse loki url: %w", err)
	}
	values := u.Query()
	values.Set("query", query)
	values.Set("limit", strconv.Itoa(limit))
	values.Set("direction", "BACKWARD")
	values.Set("start", strconv.FormatInt(start.UnixNano(), 10))
	values.Set("end", strconv.FormatInt(end.UnixNano(), 10))
	u.RawQuery = values.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create loki request: %w", err)
	}
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("loki request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read loki response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("loki returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var envelope struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Stream map[string]string `json:"stream"`
				Values [][]string        `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode loki response: %w", err)
	}
	if envelope.Status != "success" {
		return nil, fmt.Errorf("loki query failed")
	}

	entries := make([]LogEntry, 0, limit)
	for _, stream := range envelope.Data.Result {
		for _, value := range stream.Values {
			if len(value) < 2 {
				continue
			}
			ts, err := strconv.ParseInt(value[0], 10, 64)
			if err != nil {
				continue
			}
			entries = append(entries, LogEntry{
				Time:    time.Unix(0, ts).UTC(),
				Labels:  stream.Stream,
				Message: strings.TrimSpace(value[1]),
				Source:  "loki",
			})
			if len(entries) >= limit {
				return entries, nil
			}
		}
	}

	return entries, nil
}

func (c *Collector) newHTTPClient(timeoutRaw string, insecureSkipVerify bool, caFile string) (*http.Client, error) {
	timeout := 5 * time.Second
	if strings.TrimSpace(timeoutRaw) != "" {
		parsed, err := time.ParseDuration(timeoutRaw)
		if err != nil {
			return nil, fmt.Errorf("parse timeout %q: %w", timeoutRaw, err)
		}
		timeout = parsed
	}

	tlsConfig := &tls.Config{
		InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // 用户显式配置时允许
	}
	if strings.TrimSpace(caFile) != "" {
		pemData, err := os.ReadFile(strings.TrimSpace(caFile))
		if err != nil {
			return nil, fmt.Errorf("read ca_file %s: %w", caFile, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, fmt.Errorf("append ca_file %s failed", caFile)
		}
		tlsConfig.RootCAs = pool
	}

	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
	}, nil
}
