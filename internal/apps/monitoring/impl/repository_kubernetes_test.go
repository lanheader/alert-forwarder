package impl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"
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

	var foundNamespaced, foundNamedClusterResource, foundClusterReadPermission, foundNodeSubresourcePermission bool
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
		if item["group"] == "" && item["resource"] == "nodes/stats" && item["verb"] == "get" {
			foundNodeSubresourcePermission = true
		}
	}
	if !foundNamespaced || !foundNamedClusterResource || !foundClusterReadPermission || !foundNodeSubresourcePermission {
		t.Fatalf("preflight did not include expected resource scope: %#v", attributes)
	}
	if len(check.Warnings) != 0 {
		t.Fatalf("expected custom namespace with complete bootstrap RBAC to have no warning, got %#v", check.Warnings)
	}
}

func TestApplyDryRunHandlesBindingToRoleDeclaredInSameManifest(t *testing.T) {
	var bindingPatched bool
	var permissionChecked bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPatch && r.URL.Path == "/apis/rbac.authorization.k8s.io/v1/clusterroles/example-reader":
			if r.URL.Query().Get("dryRun") != "All" {
				t.Fatalf("expected role server dry-run, got %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apis/rbac.authorization.k8s.io/v1/clusterroles/example-reader":
			http.NotFound(w, r)
		case r.Method == http.MethodGet && r.URL.Path == "/apis/rbac.authorization.k8s.io/v1/clusterrolebindings/example-reader":
			http.NotFound(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews":
			var body struct {
				Spec struct {
					ResourceAttributes map[string]any `json:"resourceAttributes"`
				} `json:"spec"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			attributes := body.Spec.ResourceAttributes
			if attributes["resource"] != "clusterrolebindings" || attributes["verb"] != "create" {
				t.Fatalf("unexpected permission check: %#v", attributes)
			}
			permissionChecked = true
			_, _ = w.Write([]byte(`{"status":{"allowed":true}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/apis/rbac.authorization.k8s.io/v1/clusterrolebindings/example-reader":
			bindingPatched = true
			http.Error(w, "binding must not be dry-run before its role exists", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewKubernetesClient(KubernetesAccess{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	manifest := `apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: example-reader
rules:
  - apiGroups: [""]
    resources: ["pods"]
    verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: example-reader
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: example-reader
subjects:
  - kind: ServiceAccount
    name: example
    namespace: monitoring
`
	results, err := client.Apply(context.Background(), manifest, true)
	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	if len(results) != 2 || !results[0].Success || !results[1].Success {
		t.Fatalf("unexpected dry-run results: %#v", results)
	}
	if bindingPatched {
		t.Fatal("binding server dry-run must be deferred until the declared role exists")
	}
	if !permissionChecked || !strings.Contains(results[1].Message, "实际安装时先创建") {
		t.Fatalf("expected dependency-aware permission preflight, got %#v", results[1])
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

func TestApplyPreservesExistingDeploymentSelector(t *testing.T) {
	var patched map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{
  "apiVersion":"apps/v1",
  "kind":"Deployment",
  "metadata":{"name":"apollo","namespace":"project-jitu-uat"},
  "spec":{
    "selector":{"matchLabels":{"name":"apollo"}},
    "template":{"metadata":{"labels":{"name":"apollo"}}}
  }
}`))
		case http.MethodPatch:
			if r.URL.Query().Get("dryRun") != "All" {
				t.Fatalf("expected server dry-run, got query %s", r.URL.RawQuery)
			}
			if err := yaml.NewDecoder(r.Body).Decode(&patched); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	client, err := NewKubernetesClient(KubernetesAccess{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	manifest := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: apollo
  namespace: project-jitu-uat
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: apollo
  template:
    metadata:
      labels:
        app.kubernetes.io/name: apollo
    spec:
      containers:
        - name: apollo
          image: example/apollo:latest
`
	if _, err := client.Apply(context.Background(), manifest, true); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}

	spec, _ := nestedObject(patched, "spec")
	selector, _ := nestedObject(spec, "selector")
	matchLabels, _ := nestedObject(selector, "matchLabels")
	if matchLabels["name"] != "apollo" || matchLabels["app.kubernetes.io/name"] != nil {
		t.Fatalf("existing deployment selector was not preserved: %#v", matchLabels)
	}
	template, _ := nestedObject(spec, "template")
	metadata, _ := nestedObject(template, "metadata")
	labels, _ := nestedObject(metadata, "labels")
	if labels["name"] != "apollo" || labels["app.kubernetes.io/name"] != "apollo" {
		t.Fatalf("pod labels do not satisfy old and new labels: %#v", labels)
	}
}

func TestApplyPreservesExistingStatefulSetImmutableFields(t *testing.T) {
	var patched map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{
  "apiVersion":"apps/v1",
  "kind":"StatefulSet",
  "metadata":{"name":"redis","namespace":"project-jitu-uat"},
  "spec":{
    "serviceName":"legacy-redis-headless",
    "podManagementPolicy":"Parallel",
    "selector":{"matchLabels":{"app":"redis"}},
    "template":{"metadata":{"labels":{"app":"redis"}}},
    "volumeClaimTemplates":[{"metadata":{"name":"data"},"spec":{"resources":{"requests":{"storage":"10Gi"}}}}]
  }
}`))
		case http.MethodPatch:
			if err := yaml.NewDecoder(r.Body).Decode(&patched); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	client, err := NewKubernetesClient(KubernetesAccess{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	manifest := `apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: redis
  namespace: project-jitu-uat
spec:
  serviceName: redis-headless
  selector:
    matchLabels:
      app.kubernetes.io/name: redis
  template:
    metadata:
      labels:
        app.kubernetes.io/name: redis
    spec:
      containers:
        - name: redis
          image: example/redis:latest
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        resources:
          requests:
            storage: 20Gi
`
	if _, err := client.Apply(context.Background(), manifest, true); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}

	spec, _ := nestedObject(patched, "spec")
	if spec["serviceName"] != "legacy-redis-headless" || spec["podManagementPolicy"] != "Parallel" {
		t.Fatalf("statefulset immutable fields were not preserved: %#v", spec)
	}
	selector, _ := nestedObject(spec, "selector")
	matchLabels, _ := nestedObject(selector, "matchLabels")
	if matchLabels["app"] != "redis" {
		t.Fatalf("statefulset selector was not preserved: %#v", matchLabels)
	}
	claims, ok := spec["volumeClaimTemplates"].([]any)
	if !ok || len(claims) != 1 {
		t.Fatalf("statefulset volume claim templates were not preserved: %#v", spec["volumeClaimTemplates"])
	}
	claim, _ := claims[0].(map[string]any)
	claimSpec, _ := nestedObject(claim, "spec")
	resources, _ := nestedObject(claimSpec, "resources")
	requests, _ := nestedObject(resources, "requests")
	if requests["storage"] != "10Gi" {
		t.Fatalf("existing volume request was not preserved: %#v", requests)
	}
}

func TestApplyPreservesExistingPersistentVolumeClaimSpec(t *testing.T) {
	var patched map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{
  "apiVersion":"v1",
  "kind":"PersistentVolumeClaim",
  "metadata":{"name":"alert-forwarder-victoria-metrics-data","namespace":"monitoring"},
  "spec":{
    "accessModes":["ReadWriteOnce"],
    "resources":{"requests":{"storage":"20Gi"}},
    "storageClassName":"legacy-storage",
    "volumeMode":"Filesystem",
    "volumeName":"pvc-existing-volume"
  }
}`))
		case http.MethodPatch:
			if r.URL.Query().Get("dryRun") != "All" {
				t.Fatalf("expected server dry-run, got query %s", r.URL.RawQuery)
			}
			if err := yaml.NewDecoder(r.Body).Decode(&patched); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	client, err := NewKubernetesClient(KubernetesAccess{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	manifest := `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: alert-forwarder-victoria-metrics-data
  namespace: monitoring
spec:
  accessModes: [ReadWriteMany]
  storageClassName: new-storage
  resources:
    requests:
      storage: 100Gi
`
	if _, err := client.Apply(context.Background(), manifest, true); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}

	spec, _ := nestedObject(patched, "spec")
	if spec["storageClassName"] != "legacy-storage" || spec["volumeName"] != "pvc-existing-volume" {
		t.Fatalf("existing PVC binding fields were not preserved: %#v", spec)
	}
	resources, _ := nestedObject(spec, "resources")
	requests, _ := nestedObject(resources, "requests")
	if requests["storage"] != "20Gi" {
		t.Fatalf("existing PVC capacity was not preserved: %#v", requests)
	}
	accessModes, ok := spec["accessModes"].([]any)
	if !ok || len(accessModes) != 1 || accessModes[0] != "ReadWriteOnce" {
		t.Fatalf("existing PVC access modes were not preserved: %#v", spec["accessModes"])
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
