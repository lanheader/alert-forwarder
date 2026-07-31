package feishu

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"alert-forwarder/internal/config"
)

func TestSendPostsJSONPayload(t *testing.T) {
	var gotMethod string
	var gotContentType string
	var gotPayload map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.Client(), 0, TLSOptions{})
	err := client.Send(context.Background(), config.ReceiverConfig{Webhook: server.URL}, map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"title": "demo",
		},
	})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Fatalf("expected POST method, got %q", gotMethod)
	}
	if gotContentType != "application/json" {
		t.Fatalf("expected application/json content type, got %q", gotContentType)
	}
	if gotPayload["msg_type"] != "interactive" {
		t.Fatalf("expected msg_type interactive, got %#v", gotPayload["msg_type"])
	}
}

func TestSendReturnsErrorOnNon2xx(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer server.Close()

	client := NewClient(server.Client(), 0, TLSOptions{})
	err := client.Send(context.Background(), config.ReceiverConfig{Webhook: server.URL}, map[string]any{"msg_type": "interactive"})
	if err == nil {
		t.Fatalf("expected Send to return an error")
	}
	if !strings.Contains(err.Error(), "502") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected error to include upstream status and body, got %v", err)
	}
}

func TestSendRetriesFeishuRateLimitResponse(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "application/json")
		if attempts < 3 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":9499,"msg":"too many request","data":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client(), 0, TLSOptions{})
	client.minInterval = -1
	client.retryDelays = []time.Duration{time.Second, 2 * time.Second}
	var delays []time.Duration
	client.sleep = func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	}

	err := client.Send(context.Background(), config.ReceiverConfig{Webhook: server.URL}, map[string]any{"msg_type": "interactive"})
	if err != nil {
		t.Fatalf("expected rate-limited request to recover, got %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
	if len(delays) != 2 || delays[0] != time.Second || delays[1] != 2*time.Second {
		t.Fatalf("unexpected retry delays: %v", delays)
	}
}

func TestSendDoesNotRetryNonRateLimitBadRequest(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":19024,"msg":"invalid signature"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client(), 0, TLSOptions{})
	client.minInterval = -1
	client.retryDelays = []time.Duration{time.Millisecond}
	client.sleep = func(context.Context, time.Duration) error {
		t.Fatal("non-rate-limit errors must not be retried")
		return nil
	}

	err := client.Send(context.Background(), config.ReceiverConfig{Webhook: server.URL}, map[string]any{"msg_type": "interactive"})
	if err == nil || !strings.Contains(err.Error(), "invalid signature") {
		t.Fatalf("expected signature error, got %v", err)
	}
	if attempts != 1 {
		t.Fatalf("expected one attempt, got %d", attempts)
	}
}

func TestSendTreatsSuccessfulHTTPErrorCodeAsFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":19024,"msg":"invalid signature"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client(), 0, TLSOptions{})
	client.minInterval = -1
	err := client.Send(context.Background(), config.ReceiverConfig{Webhook: server.URL}, map[string]any{"msg_type": "interactive"})
	if err == nil || !strings.Contains(err.Error(), "code 19024") {
		t.Fatalf("expected feishu response code error, got %v", err)
	}
}

func TestSendSignsPayloadWhenSecretPresent(t *testing.T) {
	const (
		secret       = "demo-secret"
		timestamp    = int64(1599360473)
		expectedSign = "3/MaVZ8JLIy4TUG+7KSFJqvUkTKd+HWY8g+56DZWq8s="
	)

	var gotPayload map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.Client(), 0, TLSOptions{})
	client.Now = func() time.Time { return time.Unix(timestamp, 0) }

	originalPayload := map[string]any{"msg_type": "interactive"}
	err := client.Send(context.Background(), config.ReceiverConfig{
		Webhook: server.URL,
		Secret:  secret,
	}, originalPayload)
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	if _, ok := originalPayload["timestamp"]; ok {
		t.Fatalf("expected original payload to remain unchanged")
	}

	if gotPayload["timestamp"] != "1599360473" {
		t.Fatalf("expected timestamp to be added, got %#v", gotPayload["timestamp"])
	}
	if gotPayload["sign"] != expectedSign {
		t.Fatalf("expected sign %q, got %#v", expectedSign, gotPayload["sign"])
	}
}

func TestSendRedactsWebhookOnTransportError(t *testing.T) {
	const webhook = "https://open.feishu.cn/open-apis/bot/v2/hook/secret-token"

	client := NewClient(&http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New(`Post "` + webhook + `": network down`)
		}),
	}, 2*time.Second, TLSOptions{})

	err := client.Send(context.Background(), config.ReceiverConfig{Webhook: webhook}, map[string]any{"msg_type": "interactive"})
	if err == nil {
		t.Fatalf("expected Send to return an error")
	}
	if strings.Contains(err.Error(), webhook) || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("expected webhook to be redacted, got %v", err)
	}
	if !strings.Contains(err.Error(), "open.feishu.cn") {
		t.Fatalf("expected redacted host context, got %v", err)
	}
}

func TestNewClientUsesConfiguredTimeout(t *testing.T) {
	client := NewClient(&http.Client{}, 3*time.Second, TLSOptions{})

	if got := client.httpClient().Timeout; got != 3*time.Second {
		t.Fatalf("expected timeout to be 3s, got %s", got)
	}
}

func TestSendSupportsInsecureSkipVerifyForSelfSignedServer(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(nil, 0, TLSOptions{InsecureSkipVerify: true})
	err := client.Send(context.Background(), config.ReceiverConfig{Webhook: server.URL}, map[string]any{"msg_type": "interactive"})
	if err != nil {
		t.Fatalf("expected self-signed TLS request to succeed with insecure skip verify, got %v", err)
	}
}

func TestSendSupportsCustomCAFile(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	certDER := server.TLS.Certificates[0].Certificate[0]
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		t.Fatalf("ParseCertificate returned error: %v", err)
	}

	tmp, err := os.CreateTemp(t.TempDir(), "feishu-ca-*.pem")
	if err != nil {
		t.Fatalf("CreateTemp returned error: %v", err)
	}
	defer tmp.Close()

	if err := pem.Encode(tmp, &pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}); err != nil {
		t.Fatalf("pem.Encode returned error: %v", err)
	}

	client := NewClient(nil, 0, TLSOptions{CAFile: tmp.Name()})
	err = client.Send(context.Background(), config.ReceiverConfig{Webhook: server.URL}, map[string]any{"msg_type": "interactive"})
	if err != nil {
		t.Fatalf("expected TLS request to succeed with custom CA file, got %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}
