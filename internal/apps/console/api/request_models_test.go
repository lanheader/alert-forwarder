package api

import (
	"testing"

	"alert-forwarder/internal/kubeaccess"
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

func TestApplyAPISettingsUpdateAlwaysUsesConfiguredKubernetesConnection(t *testing.T) {
	current := runtimecfg.DefaultRuntimeSettings(nil)
	settings, err := applyAPISettingsUpdate(current, apiSettingsUpdateRequest{
		DefaultWindowHours: 168,
		Kubernetes: apiInspectEndpointRequest{
			ConnectionMode: kubeaccess.ModeConfigured,
			URL:            "https://kubernetes.example.com",
			Timeout:        "8s",
			BearerToken:    "token",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Inspect.Kubernetes.ConnectionMode != kubeaccess.ModeConfigured || settings.Inspect.Kubernetes.URL != "https://kubernetes.example.com" {
		t.Fatalf("unexpected Kubernetes settings: %#v", settings.Inspect.Kubernetes)
	}

	settings, err = applyAPISettingsUpdate(current, apiSettingsUpdateRequest{
		DefaultWindowHours: 168,
		Kubernetes:         apiInspectEndpointRequest{ConnectionMode: kubeaccess.ModeInCluster},
	})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Inspect.Kubernetes.ConnectionMode != kubeaccess.ModeConfigured {
		t.Fatalf("legacy mode should be normalized to configured: %#v", settings.Inspect.Kubernetes)
	}
}
