package console

import (
	"testing"

	"alert-forwarder/internal/runtimecfg"
)

func TestNewRuntimeProfileFallsBackToBuiltInTemplates(t *testing.T) {
	got := newRuntimeProfile(runtimecfg.RuntimeSettings{})
	wantTitle, wantBody := runtimecfg.DefaultMessageTemplates()

	if got.MessageTitleTemplate != wantTitle {
		t.Fatalf("expected built-in default title template %q, got %q", wantTitle, got.MessageTitleTemplate)
	}
	if got.MessageBodyTemplate != wantBody {
		t.Fatalf("expected built-in default body template %q, got %q", wantBody, got.MessageBodyTemplate)
	}
}
