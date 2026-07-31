package feishu

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"alert-forwarder/internal/config"
	"alert-forwarder/internal/redact"
)

const defaultHTTPTimeout = 10 * time.Second

const (
	payloadKeyTimestamp = "timestamp"
	payloadKeySign      = "sign"
)

type Client struct {
	HTTPClient  *http.Client
	Now         func() time.Time
	Timeout     time.Duration
	TLS         TLSOptions
	limiter     webhookRateLimiter
	sleep       func(context.Context, time.Duration) error
	minInterval time.Duration
	retryDelays []time.Duration
}

type TLSOptions struct {
	InsecureSkipVerify bool
	CAFile             string
}

func NewClient(httpClient *http.Client, timeout time.Duration, tlsOptions TLSOptions) *Client {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	if httpClient == nil {
		httpClient = &http.Client{
			Timeout:   timeout,
			Transport: newTransport(tlsOptions),
		}
	} else if httpClient.Timeout == 0 {
		cloned := *httpClient
		cloned.Timeout = timeout
		if cloned.Transport == nil {
			cloned.Transport = newTransport(tlsOptions)
		}
		httpClient = &cloned
	}

	return &Client{
		HTTPClient: httpClient,
		Now:        time.Now,
		Timeout:    timeout,
		TLS:        tlsOptions,
	}
}

func (c *Client) Send(ctx context.Context, receiver config.ReceiverConfig, payload map[string]any) error {
	if strings.TrimSpace(receiver.Webhook) == "" {
		return fmt.Errorf("receiver webhook is required")
	}

	httpClient := c.httpClient()
	if strings.TrimSpace(receiver.Timeout) != "" || receiver.InsecureSkipVerify || strings.TrimSpace(receiver.CAFile) != "" {
		timeout := c.timeout()
		if strings.TrimSpace(receiver.Timeout) != "" {
			parsedTimeout, parseErr := time.ParseDuration(receiver.Timeout)
			if parseErr != nil {
				return fmt.Errorf("invalid feishu timeout: %w", parseErr)
			}
			timeout = parsedTimeout
		}
		httpClient = NewClient(nil, timeout, TLSOptions{
			InsecureSkipVerify: receiver.InsecureSkipVerify,
			CAFile:             receiver.CAFile,
		}).httpClient()
	}

	gate := c.limiter.gate(receiver.Webhook)
	gate.mu.Lock()
	defer gate.mu.Unlock()

	retryDelays := c.effectiveRetryDelays()
	for attempt := 0; ; attempt++ {
		if err := c.waitForRequestSlot(ctx, gate); err != nil {
			return err
		}

		rateLimited, retryAfter, err := c.sendOnce(ctx, httpClient, receiver, payload)
		if err == nil {
			return nil
		}
		if !rateLimited || attempt >= len(retryDelays) {
			return err
		}

		delay := retryDelays[attempt]
		if retryAfter > delay {
			delay = retryAfter
		}
		if sleepErr := c.sleepContext(ctx, delay); sleepErr != nil {
			return fmt.Errorf("wait before retrying feishu webhook: %w", sleepErr)
		}
	}
}

func (c *Client) sendOnce(
	ctx context.Context,
	httpClient *http.Client,
	receiver config.ReceiverConfig,
	payload map[string]any,
) (bool, time.Duration, error) {
	requestPayload, err := c.buildPayload(receiver, payload)
	if err != nil {
		return false, 0, err
	}
	body, err := json.Marshal(requestPayload)
	if err != nil {
		return false, 0, fmt.Errorf("marshal feishu payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, receiver.Webhook, bytes.NewReader(body))
	if err != nil {
		return false, 0, fmt.Errorf("build feishu request: invalid webhook URL")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return false, 0, fmt.Errorf("send feishu request to %s: %s", redact.URL(receiver.Webhook), redact.ErrorText(err, receiver.Webhook, receiver.Secret))
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	responseText := strings.TrimSpace(string(respBody))
	rateLimited := isRateLimitedResponse(resp.StatusCode, responseText)
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return rateLimited, parseRetryAfter(resp.Header, time.Now()), fmt.Errorf("feishu webhook returned %s: %s", resp.Status, responseText)
	}
	if responseErr := feishuResponseError(responseText); responseErr != nil {
		return rateLimited, parseRetryAfter(resp.Header, time.Now()), responseErr
	}

	return false, 0, nil
}

func (c *Client) httpClient() *http.Client {
	if c == nil || c.HTTPClient == nil {
		return &http.Client{
			Timeout:   c.timeout(),
			Transport: newTransport(c.TLS),
		}
	}
	return c.HTTPClient
}

func (c *Client) timeout() time.Duration {
	if c == nil || c.Timeout <= 0 {
		return defaultHTTPTimeout
	}

	return c.Timeout
}

func (c *Client) buildPayload(receiver config.ReceiverConfig, payload map[string]any) (map[string]any, error) {
	requestPayload := clonePayload(payload)
	secret := strings.TrimSpace(receiver.Secret)
	if secret == "" {
		return requestPayload, nil
	}

	timestamp := c.now().Unix()
	sign, err := generateSign(secret, timestamp)
	if err != nil {
		return nil, fmt.Errorf("sign feishu payload: %w", err)
	}

	requestPayload[payloadKeyTimestamp] = strconv.FormatInt(timestamp, 10)
	requestPayload[payloadKeySign] = sign

	return requestPayload, nil
}

func generateSign(secret string, timestamp int64) (string, error) {
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, secret)
	mac := hmac.New(sha256.New, []byte(stringToSign))
	if _, err := mac.Write([]byte{}); err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

func clonePayload(payload map[string]any) map[string]any {
	if payload == nil {
		return map[string]any{}
	}

	cloned := make(map[string]any, len(payload))
	for key, value := range payload {
		cloned[key] = value
	}

	return cloned
}

func (c *Client) now() time.Time {
	if c == nil || c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

func newTransport(opts TLSOptions) *http.Transport {
	tlsConfig := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: opts.InsecureSkipVerify,
	}

	if strings.TrimSpace(opts.CAFile) != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if pemBytes, readErr := os.ReadFile(opts.CAFile); readErr == nil {
			pool.AppendCertsFromPEM(pemBytes)
			tlsConfig.RootCAs = pool
		}
	}

	return &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: tlsConfig,
	}
}
