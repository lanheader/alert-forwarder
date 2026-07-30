package email

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"alert-forwarder/internal/config"
)

func TestSendValidatesPayload(t *testing.T) {
	client := NewClient(config.SMTPConfig{
		Host: "smtp.example.com",
		Port: 465,
		From: "alert@example.com",
	}, 0)
	receiver := config.ReceiverConfig{
		To: []string{"ops@example.com"},
	}

	testCases := []struct {
		name    string
		payload map[string]any
		wantErr string
	}{
		{
			name:    "missing subject",
			payload: map[string]any{PayloadKeyHTML: "<p>alert</p>"},
			wantErr: `payload "subject" is required`,
		},
		{
			name:    "missing html",
			payload: map[string]any{PayloadKeySubject: "Alert"},
			wantErr: `payload "html" is required`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := client.Send(context.Background(), receiver, tc.payload)
			if err == nil {
				t.Fatalf("expected Send to return an error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error to contain %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestSendReturnsPromptlyWhenContextIsCanceledAfterConnect(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen returned error: %v", err)
	}
	defer listener.Close()

	accepted := make(chan struct{}, 1)
	serverDone := make(chan struct{})

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		accepted <- struct{}{}
		<-serverDone
	}()

	host, portValue, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("SplitHostPort returned error: %v", err)
	}

	port, err := strconv.Atoi(portValue)
	if err != nil {
		t.Fatalf("Atoi returned error: %v", err)
	}

	client := NewClient(config.SMTPConfig{
		Host: host,
		Port: port,
		From: "alert@example.com",
	}, 250*time.Millisecond)
	receiver := config.ReceiverConfig{
		To: []string{"ops@example.com"},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- client.Send(ctx, receiver, map[string]any{
			PayloadKeySubject: "Alert",
			PayloadKeyHTML:    "<p>alert</p>",
		})
	}()

	select {
	case <-accepted:
		cancel()
	case <-time.After(2 * time.Second):
		close(serverDone)
		t.Fatalf("timed out waiting for smtp server to accept the connection")
	}

	start := time.Now()
	select {
	case err := <-errCh:
		close(serverDone)
		if err == nil {
			t.Fatalf("expected Send to return an error after cancellation")
		}
		if time.Since(start) > time.Second {
			t.Fatalf("expected Send to return promptly after cancellation")
		}
	case <-time.After(2 * time.Second):
		close(serverDone)
		t.Fatalf("Send did not return promptly after cancellation")
	}
}

func TestNewClientUsesConfiguredTimeout(t *testing.T) {
	client := NewClient(config.SMTPConfig{
		Host: "smtp.example.com",
		Port: 465,
		From: "alert@example.com",
	}, 3*time.Second)

	if got := client.timeout(); got != 3*time.Second {
		t.Fatalf("expected timeout to be 3s, got %s", got)
	}
}

func TestEffectiveDeadlineUsesProviderTimeoutAsUpperBound(t *testing.T) {
	now := time.Date(2026, time.July, 20, 10, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithDeadline(context.Background(), now.Add(30*time.Second))
	defer cancel()

	got := effectiveDeadline(now, 5*time.Second, ctx)
	want := now.Add(5 * time.Second)

	if !got.Equal(want) {
		t.Fatalf("expected deadline %s, got %s", want, got)
	}
}

func TestEffectiveDeadlineHonorsEarlierContextDeadline(t *testing.T) {
	now := time.Date(2026, time.July, 20, 10, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithDeadline(context.Background(), now.Add(2*time.Second))
	defer cancel()

	got := effectiveDeadline(now, 5*time.Second, ctx)
	want := now.Add(2 * time.Second)

	if !got.Equal(want) {
		t.Fatalf("expected deadline %s, got %s", want, got)
	}
}
