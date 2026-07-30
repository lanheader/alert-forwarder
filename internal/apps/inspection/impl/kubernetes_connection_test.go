package impl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"alert-forwarder/internal/config"
	"alert-forwarder/internal/kubeaccess"
)

func TestListNamespacesUsesConfiguredKubernetesConnection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/namespaces" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer configured-token" {
			http.Error(w, "missing configured token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"project-a"}},{"metadata":{"name":"logging"}}]}`))
	}))
	defer server.Close()

	collector := NewCollector(&config.Config{Inspect: config.InspectConfig{
		Kubernetes: config.InspectDataSourceConfig{
			ConnectionMode: kubeaccess.ModeConfigured,
			URL:            server.URL,
			Timeout:        "2s",
			BearerToken:    "configured-token",
		},
	}}, nil)
	namespaces, err := collector.ListNamespaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(namespaces, []string{"logging", "project-a"}) {
		t.Fatalf("unexpected namespaces: %#v", namespaces)
	}
}
