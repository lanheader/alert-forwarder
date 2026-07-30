package monitoring

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestPreflightChecksNamespaceAndNamedClusterResources(t *testing.T) {
	var mu sync.Mutex
	var attributes []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/version":
			_, _ = w.Write([]byte(`{"gitVersion":"v1.31.0"}`))
		case "/api/v1/nodes", "/api/v1/namespaces", "/apis/storage.k8s.io/v1/storageclasses":
			_, _ = w.Write([]byte(`{"items":[]}`))
		case "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews":
			var body struct {
				Spec struct {
					ResourceAttributes map[string]any `json:"resourceAttributes"`
				} `json:"spec"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			attributes = append(attributes, body.Spec.ResourceAttributes)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"status":{"allowed":true}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewKubernetesClient(KubernetesAccess{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	check, err := client.Preflight(context.Background(), "customer-monitoring")
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Permissions) == 0 {
		t.Fatal("expected permission checks")
	}

	var foundNamespaced, foundNamedClusterResource, foundClusterReadPermission bool
	for _, item := range attributes {
		if item["resource"] == "configmaps" && item["namespace"] == "customer-monitoring" {
			foundNamespaced = true
		}
		if item["resource"] == "clusterroles" && item["name"] == "alert-forwarder-vmagent-customer-monitoring" {
			foundNamedClusterResource = true
		}
		if item["group"] == "discovery.k8s.io" && item["resource"] == "endpointslices" && item["verb"] == "list" {
			foundClusterReadPermission = true
		}
	}
	if !foundNamespaced || !foundNamedClusterResource || !foundClusterReadPermission {
		t.Fatalf("preflight did not include expected resource scope: %#v", attributes)
	}
	if len(check.Warnings) != 0 {
		t.Fatalf("expected custom namespace with complete bootstrap RBAC to have no warning, got %#v", check.Warnings)
	}
}

func TestShouldPreserveOnUninstall(t *testing.T) {
	tests := []struct {
		name      string
		document  resourceDocument
		purgeData bool
		want      bool
	}{
		{name: "保留命名空间", document: resourceDocument{Kind: "Namespace"}, want: true},
		{name: "保留集群角色", document: resourceDocument{Kind: "ClusterRole"}, want: true},
		{name: "保留集群角色绑定", document: resourceDocument{Kind: "ClusterRoleBinding"}, want: true},
		{
			name: "保留 metrics-server 引导角色绑定",
			document: resourceDocument{
				Kind:      "RoleBinding",
				Namespace: "kube-system",
				Name:      "alert-forwarder-metrics-server-auth-reader",
			},
			purgeData: true,
			want:      true,
		},
		{
			name:      "删除普通角色绑定",
			document:  resourceDocument{Kind: "RoleBinding", Namespace: "monitoring", Name: "component-access"},
			purgeData: true,
			want:      false,
		},
		{
			name:      "普通卸载保留数据卷",
			document:  resourceDocument{Kind: "PersistentVolumeClaim", Namespace: "monitoring", Name: "data"},
			purgeData: false,
			want:      true,
		},
		{
			name:      "清理数据时删除数据卷",
			document:  resourceDocument{Kind: "PersistentVolumeClaim", Namespace: "monitoring", Name: "data"},
			purgeData: true,
			want:      false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := shouldPreserveOnUninstall(test.document, test.purgeData); got != test.want {
				t.Fatalf("shouldPreserveOnUninstall() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestRemovedResourceYAMLOnlyContainsDisabledResources(t *testing.T) {
	previous := `apiVersion: v1
kind: Service
metadata:
  name: vmagent
  namespace: monitoring
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: grafana
  namespace: monitoring
`
	current := `apiVersion: v1
kind: Service
metadata:
  name: vmagent
  namespace: monitoring
`

	removed, count, err := removedResourceYAML(previous, current)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || !strings.Contains(removed, "name: grafana") || strings.Contains(removed, "name: vmagent") {
		t.Fatalf("unexpected removed resources: count=%d yaml=%s", count, removed)
	}
}

func TestListMiddlewareProbeTargetsOnlyReturnsHTTPCapableServices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v1/services" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{
  "items": [
    {
      "metadata": {
        "name": "apollo-service",
        "namespace": "project-jitu",
        "labels": {
          "app.kubernetes.io/part-of": "middleware",
          "app.kubernetes.io/name": "apollo",
          "alert-forwarder.e6yun.com/application": "apollo",
          "alert-forwarder.e6yun.com/category": "middleware",
          "alert-forwarder.e6yun.com/environment": "prod",
          "alert-forwarder.e6yun.com/route-scope": "jitu",
          "monitoring.e6yun.com/workload-type": "middleware",
          "monitoring.e6yun.com/middleware-type": "apollo",
          "monitoring.e6yun.com/metrics-mode": "spring-boot-manual",
          "monitoring.e6yun.com/metrics-port-name": "portal"
        },
        "annotations": {
          "monitoring.e6yun.com/metrics-path": "/metrics"
        }
      },
      "spec": {
        "clusterIP": "10.0.0.11",
        "ports": [
          {"name": "portal", "port": 8070},
          {"name": "config-internal", "port": 8080}
        ]
      }
    },
    {
      "metadata": {
        "name": "nginx",
        "namespace": "project-jitu",
        "labels": {
          "app.kubernetes.io/part-of": "middleware",
          "app.kubernetes.io/name": "nginx",
          "monitoring.e6yun.com/workload-type": "middleware",
          "monitoring.e6yun.com/middleware-type": "nginx",
          "monitoring.e6yun.com/metrics-mode": "nginx-exporter"
        },
        "annotations": {}
      },
      "spec": {
        "clusterIP": "10.0.0.12",
        "ports": [
          {"name": "http", "port": 80}
        ]
      }
    },
    {
      "metadata": {
        "name": "rabbitmq",
        "namespace": "project-jitu",
        "labels": {
          "app.kubernetes.io/part-of": "middleware",
          "app.kubernetes.io/name": "rabbitmq",
          "monitoring.e6yun.com/workload-type": "middleware",
          "monitoring.e6yun.com/middleware-type": "rabbitmq",
          "monitoring.e6yun.com/metrics-mode": "prometheus",
          "monitoring.e6yun.com/metrics-port-name": "metrics"
        },
        "annotations": {
          "monitoring.e6yun.com/metrics-path": "/metrics"
        }
      },
      "spec": {
        "clusterIP": "10.0.0.13",
        "ports": [
          {"name": "metrics", "port": 15692}
        ]
      }
    },
    {
      "metadata": {
        "name": "zookeeper-headless",
        "namespace": "project-jitu",
        "labels": {
          "app.kubernetes.io/part-of": "middleware",
          "monitoring.e6yun.com/workload-type": "middleware",
          "monitoring.e6yun.com/middleware-type": "zookeeper",
          "monitoring.e6yun.com/metrics-mode": "external-exporter"
        },
        "annotations": {}
      },
      "spec": {
        "clusterIP": "None",
        "ports": [
          {"name": "client", "port": 2181}
        ]
      }
    }
  ]
}`))
	}))
	defer server.Close()

	client, err := NewKubernetesClient(KubernetesAccess{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	targets, err := client.ListMiddlewareProbeTargets(context.Background())
	if err != nil {
		t.Fatalf("ListMiddlewareProbeTargets returned error: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("expected 2 middleware probe targets, got %d: %#v", len(targets), targets)
	}

	if targets[0].MiddlewareType != "apollo" || targets[0].Port != 8070 || targets[0].Path != "/metrics" {
		t.Fatalf("unexpected apollo probe target: %#v", targets[0])
	}
	if targets[1].MiddlewareType != "nginx" || targets[1].Port != 80 || targets[1].Path != "/" {
		t.Fatalf("unexpected nginx probe target: %#v", targets[1])
	}
}
