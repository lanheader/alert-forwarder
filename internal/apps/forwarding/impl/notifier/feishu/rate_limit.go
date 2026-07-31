package feishu

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultMinRequestInterval = 250 * time.Millisecond

var defaultRetryDelays = []time.Duration{
	time.Second,
	2 * time.Second,
	4 * time.Second,
}

type webhookRateLimiter struct {
	mu    sync.Mutex
	gates map[string]*webhookGate
}

type webhookGate struct {
	mu          sync.Mutex
	lastAttempt time.Time
}

func (l *webhookRateLimiter) gate(webhook string) *webhookGate {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gates == nil {
		l.gates = make(map[string]*webhookGate)
	}
	if l.gates[webhook] == nil {
		l.gates[webhook] = &webhookGate{}
	}
	return l.gates[webhook]
}

func (c *Client) waitForRequestSlot(ctx context.Context, gate *webhookGate) error {
	interval := c.effectiveMinInterval()
	if interval > 0 && !gate.lastAttempt.IsZero() {
		wait := time.Until(gate.lastAttempt.Add(interval))
		if wait > 0 {
			if err := c.sleepContext(ctx, wait); err != nil {
				return fmt.Errorf("wait for feishu webhook rate limit: %w", err)
			}
		}
	}
	gate.lastAttempt = time.Now()
	return nil
}

func (c *Client) effectiveMinInterval() time.Duration {
	if c != nil && c.minInterval < 0 {
		return 0
	}
	if c == nil || c.minInterval == 0 {
		return defaultMinRequestInterval
	}
	return c.minInterval
}

func (c *Client) effectiveRetryDelays() []time.Duration {
	if c != nil && c.retryDelays != nil {
		return append([]time.Duration(nil), c.retryDelays...)
	}
	return append([]time.Duration(nil), defaultRetryDelays...)
}

func (c *Client) sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	if c != nil && c.sleep != nil {
		return c.sleep(ctx, delay)
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func isRateLimitedResponse(statusCode int, responseText string) bool {
	if statusCode == http.StatusTooManyRequests {
		return true
	}
	var response struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if json.Unmarshal([]byte(responseText), &response) == nil {
		if response.Code == 9499 || strings.Contains(strings.ToLower(response.Msg), "too many request") {
			return true
		}
	}
	return strings.Contains(strings.ToLower(responseText), "too many request")
}

func feishuResponseError(responseText string) error {
	if strings.TrimSpace(responseText) == "" {
		return nil
	}
	var response struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if json.Unmarshal([]byte(responseText), &response) != nil || response.Code == 0 {
		return nil
	}
	return fmt.Errorf("feishu webhook returned code %d: %s", response.Code, response.Msg)
}

func parseRetryAfter(header http.Header, now time.Time) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if retryAt, err := http.ParseTime(value); err == nil && retryAt.After(now) {
		return retryAt.Sub(now)
	}
	return 0
}
