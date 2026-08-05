package monitoring

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderDefaultConfig(t *testing.T) {
	bundle, err := Render(DefaultConfig())
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}

	for name, value := range map[string]string{
		"stack":         bundle.StackYAML,
		"vmagent":       bundle.VMAgentYAML,
		"vmalert rules": bundle.VMAlertRulesYAML,
		"loki rules":    bundle.LokiRulesYAML,
		"alertmanager":  bundle.AlertmanagerYAML,
	} {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("expected %s yaml", name)
		}
	}
	if len(bundle.Checksum) != 64 {
		t.Fatalf("expected sha256 checksum, got %q", bundle.Checksum)
	}
	if !strings.Contains(bundle.VMAgentYAML, "job_name: vmagent") {
		t.Fatalf("expected vmagent job in generated yaml:\n%s", bundle.VMAgentYAML)
	}
	if !strings.Contains(bundle.VMAgentYAML, "job_name: alert-forwarder") {
		t.Fatalf("expected alert-forwarder job in generated yaml:\n%s", bundle.VMAgentYAML)
	}
	if !strings.Contains(bundle.VMAgentYAML, "honor_labels: true") {
		t.Fatalf("expected alert-forwarder scrape job to preserve probe labels:\n%s", bundle.VMAgentYAML)
	}
	if strings.Contains(bundle.VMAgentYAML, "job_name: redis-exporter") || strings.Contains(bundle.VMAgentYAML, "redis-exporter:9121") {
		t.Fatalf("expected legacy static redis-exporter job to be absent:\n%s", bundle.VMAgentYAML)
	}
	if !strings.Contains(bundle.VMAgentYAML, "action: keepequal") || strings.Contains(bundle.VMAgentYAML, `(.+);\\1`) {
		t.Fatalf("expected middleware port matching to use keepequal:\n%s", bundle.VMAgentYAML)
	}
	if !strings.Contains(bundle.VMAgentYAML, "static_configs:") || !strings.Contains(bundle.VMAgentYAML, "victoria-metrics:8428") {
		t.Fatalf("expected vmagent static targets:\n%s", bundle.VMAgentYAML)
	}
	for _, expected := range []string{
		"name: node_alerts_custom",
		"alert: NodeDown",
		"alert: MiddlewareInstanceDown",
		"alert: MicroserviceMetricsEndpointDown",
		"alert_forwarder_component_probe_success",
		"alert: RedisMaxMemoryUsageHigh",
	} {
		if !strings.Contains(bundle.VMAlertRulesYAML, expected) {
			t.Fatalf("expected default rules yaml to contain %q:\n%s", expected, bundle.VMAlertRulesYAML)
		}
	}
	if !strings.Contains(bundle.AlertmanagerYAML, "receiver: alert-forwarder") {
		t.Fatalf("expected default receiver in generated yaml:\n%s", bundle.AlertmanagerYAML)
	}
	if !strings.Contains(bundle.StackYAML, "name: victoria-metrics") || !strings.Contains(bundle.StackYAML, "name: vmagent") || !strings.Contains(bundle.StackYAML, "name: vmalert") {
		t.Fatalf("expected complete VictoriaMetrics stack")
	}
	if !strings.Contains(bundle.StackYAML, "-sync-component=vmagent") ||
		!strings.Contains(bundle.StackYAML, "-sync-component=vmalert") ||
		!strings.Contains(bundle.StackYAML, "-sync-component=loki") ||
		!strings.Contains(bundle.StackYAML, "mountPath: /etc/loki-rules") {
		t.Fatalf("expected authenticated dynamic configuration sidecars")
	}
	for _, image := range []string{
		"docker.e6gpshk.com:8443/e6yun-common/vmagent:v1.144.0",
		"docker.e6gpshk.com:8443/e6yun-common/victoria-metrics:v1.144.0",
		"docker.e6gpshk.com:8443/e6yun-common/vmalert:v1.144.0",
		"docker.e6gpshk.com:8443/e6yun-common/loki:3.7.2",
		"docker.e6gpshk.com:8443/e6yun-common/alloy:v1.16.1",
	} {
		if !strings.Contains(bundle.StackYAML, "image: "+image) {
			t.Fatalf("expected generated stack to use %s", image)
		}
	}
	if strings.Contains(bundle.StackYAML, "imagePullSecrets:") {
		t.Fatalf("expected public component repository to work without an image pull secret")
	}
	if !strings.Contains(bundle.StackYAML, "name: grafana\n  namespace: monitoring") || !strings.Contains(bundle.StackYAML, "type: Recreate") {
		t.Fatalf("expected Recreate strategy for a deployment backed by a RWO volume")
	}
	if documents, err := parseResourceDocuments(bundle.StackYAML); err != nil {
		t.Fatalf("generated stack yaml is invalid: %v\n%s", err, bundle.StackYAML)
	} else if len(documents) < 20 {
		t.Fatalf("expected complete monitoring stack, got %d resources", len(documents))
	}
	if strings.Contains(bundle.StackYAML, `resources: ["nodes", "nodes/metrics", "services", "endpoints", "pods"]`) {
		t.Fatalf("vmagent must not request list/watch for nodes/metrics:\n%s", bundle.StackYAML)
	}
	if !strings.Contains(bundle.StackYAML, "resources: [\"nodes/metrics\"]\n    verbs: [\"get\"]") {
		t.Fatalf("vmagent nodes/metrics permission must be get-only:\n%s", bundle.StackYAML)
	}
}

func TestRenderMetricsServerSupportsClusterLocalKubeletCertificates(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Modules.MetricsServer = true

	bundle, err := Render(config)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	if strings.Contains(bundle.StackYAML, `resources: ["pods", "nodes", "nodes/stats", "namespaces", "configmaps"]`) {
		t.Fatalf("metrics-server must not request list/watch for nodes/stats:\n%s", bundle.StackYAML)
	}
	if !strings.Contains(bundle.StackYAML, "resources: [\"nodes/stats\"]\n    verbs: [\"get\"]") {
		t.Fatalf("metrics-server nodes/stats permission must be get-only:\n%s", bundle.StackYAML)
	}
	if !strings.Contains(bundle.StackYAML, "--kubelet-insecure-tls") {
		t.Fatalf("expected metrics-server to support kubelets using a cluster-local certificate authority")
	}
}

func TestRenderRedisExporterApplication(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Namespace = "autoaudit"
	config.Stack.Modules.RedisExporter = true
	config.Stack.RedisExporter.Address = "redis://redis.autoaudit:6379"
	config.Stack.RedisExporter.PasswordSecretName = "redis-auth"
	config.Stack.RedisExporter.PasswordSecretKey = "password"

	bundle, err := Render(config)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	for _, expected := range []string{
		"name: redis-exporter",
		"image: docker.e6gpshk.com:8443/e6yun-common/redis_exporter:v1.77.0",
		"value: \"redis://redis.autoaudit:6379\"",
		"name: redis-auth",
		"key: password",
		"port: 9121",
	} {
		if !strings.Contains(bundle.StackYAML, expected) {
			t.Fatalf("expected Redis exporter resource to contain %q:\n%s", expected, bundle.StackYAML)
		}
	}
	if strings.Contains(bundle.StackYAML, "REDIS_PASSWORD:") || strings.Contains(bundle.StackYAML, "E6gps@redis") {
		t.Fatalf("Redis password must not be written into generated YAML")
	}

	manifest, err := RenderApplicationManifest(config, "redis_exporter", true)
	if err != nil {
		t.Fatalf("RenderApplicationManifest returned error: %v", err)
	}
	for _, expected := range []string{
		"{{APP_PARAM:image}}",
		"{{APP_PARAM:address}}",
		"{{APP_PARAM:skip_latency_histogram}}",
		"{{APP_PARAM:password_secret_name}}",
		"{{APP_PARAM:password_secret_key}}",
		"{{APP_PARAM:request_cpu}}",
		"{{APP_PARAM:request_memory}}",
		"{{APP_PARAM:limit_cpu}}",
		"{{APP_PARAM:limit_memory}}",
	} {
		if !strings.Contains(manifest, expected) {
			t.Fatalf("expected Redis exporter generated manifest to contain %q, got:\n%s", expected, manifest)
		}
	}
	if strings.Contains(manifest, "kind: Namespace") || strings.Contains(manifest, "kind: Secret") {
		t.Fatalf("Redis exporter manifest must not contain shared resources:\n%s", manifest)
	}
	documents, err := parseResourceDocuments(manifest)
	if err != nil {
		t.Fatalf("Redis exporter manifest is invalid: %v", err)
	}
	if len(documents) != 2 {
		t.Fatalf("expected Redis exporter Deployment and Service, got %d resources", len(documents))
	}
}

func TestRenderGeneratedMonitoringComponentManifestUsesPlaceholdersAcrossComponents(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Namespace = "logging"
	config.Stack.ImagePullSecret = "regcred"
	config.Stack.ServiceType = "NodePort"
	config.Stack.StorageClass = "managed-nfs-storage"

	for _, key := range []string{"grafana", "victoria_metrics", "alertmanager", "vmagent", "redis_exporter"} {
		manifest, err := RenderApplicationManifest(config, key, true)
		if err != nil {
			t.Fatalf("RenderApplicationManifest(%s) returned error: %v", key, err)
		}
		if !strings.Contains(manifest, "{{APP_PARAM:image}}") {
			t.Fatalf("expected %s generated manifest to use image placeholder, got:\n%s", key, manifest)
		}
		if strings.Contains(manifest, "storageClassName: managed-nfs-storage") && !strings.Contains(manifest, "{{APP_PARAM:storage_class}}") {
			t.Fatalf("expected %s generated manifest to use storage_class placeholder, got:\n%s", key, manifest)
		}
		if strings.Contains(manifest, "type: NodePort") && !strings.Contains(manifest, "{{APP_PARAM:service_type}}") {
			t.Fatalf("expected %s generated manifest to use service_type placeholder, got:\n%s", key, manifest)
		}
		if strings.Contains(manifest, "name: regcred") && !strings.Contains(manifest, "{{APP_PARAM:image_pull_secret}}") {
			t.Fatalf("expected %s generated manifest to use image_pull_secret placeholder, got:\n%s", key, manifest)
		}
	}
}

func TestNormalizeConfigNormalizesMonitoringComponentManifestNamespace(t *testing.T) {
	config := DefaultConfig()
	component := config.Stack.MonitoringComponents["redis_exporter"]
	component.Manifest = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: redis-exporter
  namespace: project-jitu
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: redis-exporter
  template:
    metadata:
      labels:
        app.kubernetes.io/name: redis-exporter
    spec:
      containers:
        - name: redis-exporter
          image: "{{APP_PARAM:image}}"
          env:
            - name: REDIS_ADDR
              value: "{{APP_PARAM:address}}"
`
	config.Stack.Namespace = "logging"
	config.Stack.MonitoringComponents["redis_exporter"] = component

	normalized := NormalizeConfig(config)
	manifest := normalized.Stack.MonitoringComponents["redis_exporter"].Manifest
	if !strings.Contains(manifest, "namespace: logging") {
		t.Fatalf("expected monitoring component manifest namespace to normalize to logging, got:\n%s", manifest)
	}
	if err := ValidateConfig(normalized); err != nil {
		t.Fatalf("expected normalized monitoring component manifest to validate, got %v", err)
	}
}

func TestRenderSelectedManifestResolvesMonitoringComponentPlaceholders(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Namespace = "logging"
	config.Stack.ImageRegistry = "docker.e6gpshk.com:8443/e6yun-common"
	config.Stack.Modules.RedisExporter = true
	config.Stack.RedisExporter.Address = "redis://redis.logging:6379"
	config.Stack.RedisExporter.PasswordSecretName = "redis-auth"
	config.Stack.RedisExporter.PasswordSecretKey = "password"
	config.Stack.RedisExporter.SkipLatencyHistogram = true
	component := config.Stack.MonitoringComponents["redis_exporter"]
	component.Manifest = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: redis-exporter
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: redis-exporter
  template:
    metadata:
      labels:
        app.kubernetes.io/name: redis-exporter
    spec:
      containers:
        - name: redis-exporter
          image: "{{APP_PARAM:image}}"
          env:
            - name: REDIS_ADDR
              value: "{{APP_PARAM:address}}"
            - name: SKIP_LATENCY_HISTOGRAM
              value: "{{APP_PARAM:skip_latency_histogram}}"
            - name: REDIS_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: "{{APP_PARAM:password_secret_name}}"
                  key: "{{APP_PARAM:password_secret_key}}"
---
apiVersion: v1
kind: Service
metadata:
  name: redis-exporter
spec:
  selector:
    app.kubernetes.io/name: redis-exporter
  ports:
    - name: metrics
      port: 9121
      targetPort: metrics
`
	config.Stack.MonitoringComponents["redis_exporter"] = component

	manifest, err := RenderSelectedManifest(config, InstallSelection{Modules: []string{"redis_exporter"}})
	if err != nil {
		t.Fatalf("RenderSelectedManifest returned error: %v", err)
	}
	for _, expected := range []string{
		"namespace: logging",
		"image: docker.e6gpshk.com:8443/e6yun-common/redis_exporter:v1.77.0",
		`value: redis://redis.logging:6379`,
		`value: "true"`,
		"name: redis-auth",
		"key: password",
	} {
		if !strings.Contains(manifest, expected) {
			t.Fatalf("expected rendered selected manifest to contain %q, got:\n%s", expected, manifest)
		}
	}
}

func TestRenderSelectedMonitoringManifestIncludesCurrentSyncSecret(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Namespace = "project-jitu"
	config.SyncToken = "current-environment-sync-token"

	manifest, err := RenderSelectedManifest(config, InstallSelection{Modules: []string{"grafana", "loki"}})
	if err != nil {
		t.Fatalf("RenderSelectedManifest returned error: %v", err)
	}
	documents, err := parseResourceDocuments(manifest)
	if err != nil {
		t.Fatalf("selected monitoring manifest is invalid: %v", err)
	}
	secretCount := 0
	for _, document := range documents {
		if document.Kind == "Namespace" {
			t.Fatalf("selected monitoring manifest must not patch the target Namespace:\n%s", manifest)
		}
		if document.Kind != "Secret" || document.Name != "alert-forwarder-monitoring-sync" {
			continue
		}
		secretCount++
		if document.Namespace != "project-jitu" {
			t.Fatalf("unexpected sync Secret namespace %q", document.Namespace)
		}
		for _, expected := range []string{
			"token: current-environment-sync-token",
			"grafana-admin-password: current-environment-sync-token",
		} {
			if !strings.Contains(string(document.Body), expected) {
				t.Fatalf("sync Secret is missing %q:\n%s", expected, document.Body)
			}
		}
	}
	if secretCount != 1 {
		t.Fatalf("expected exactly one shared sync Secret, got %d:\n%s", secretCount, manifest)
	}
}

func TestDefaultConfigUsesDynamicRedisExporterScrapeJob(t *testing.T) {
	config := NormalizeConfig(DefaultConfig())
	foundDynamic := false
	foundMicroservice := false
	for _, job := range config.VictoriaMetrics.Jobs {
		if job.Name == "redis-exporter" {
			t.Fatal("expected legacy static Redis exporter scrape job to be absent")
		}
		if job.Name == "middleware-prometheus-endpoints" {
			foundDynamic = true
			if job.SelectorLabels["monitoring.e6yun.com/metrics-mode"] != "prometheus" {
				t.Fatalf("unexpected middleware metrics selector: %#v", job.SelectorLabels)
			}
		}
		if job.Name == "spring-boot-microservices" {
			foundMicroservice = true
			if job.Type != "kubernetes_pods" || job.AppLabel != "app" || job.AppPattern != `^jt-.*` || job.PortNumber != 8080 {
				t.Fatalf("unexpected Java microservice scrape job: %#v", job)
			}
			if job.ExtraLabels["workload_type"] != "microservice" || job.ExtraLabels["category"] != "microservice" {
				t.Fatalf("expected Java microservice classification labels: %#v", job.ExtraLabels)
			}
		}
	}
	if !foundDynamic {
		t.Fatal("expected generic middleware Prometheus scrape job")
	}
	if !foundMicroservice {
		t.Fatal("expected Java microservice scrape job")
	}

	bundle, err := Render(config)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	for _, expected := range []string{
		"job_name: spring-boot-microservices",
		"role: pod",
		"__meta_kubernetes_pod_container_port_number",
		`regex: "8080"`,
		"replacement: microservice",
	} {
		if !strings.Contains(bundle.VMAgentYAML, expected) {
			t.Fatalf("expected Java microservice vmagent config to contain %q:\n%s", expected, bundle.VMAgentYAML)
		}
	}
}

func TestRenderUsesConfiguredCollectorResources(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Modules.MetricsServer = true
	config.Stack.Resources.KubeStateMetrics = ResourceSpec{RequestCPU: "61m", RequestMemory: "141Mi", LimitCPU: "611m", LimitMemory: "641Mi"}
	config.Stack.Resources.NodeExporter = ResourceSpec{RequestCPU: "62m", RequestMemory: "142Mi", LimitCPU: "622m", LimitMemory: "642Mi"}
	config.Stack.Resources.MetricsServer = ResourceSpec{RequestCPU: "63m", RequestMemory: "143Mi", LimitCPU: "633m", LimitMemory: "643Mi"}

	bundle, err := Render(config)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	for _, expected := range []string{
		`requests: {cpu: "61m", memory: "141Mi"}`,
		`limits: {cpu: "611m", memory: "641Mi"}`,
		`requests: {cpu: "62m", memory: "142Mi"}`,
		`limits: {cpu: "622m", memory: "642Mi"}`,
		`requests: {cpu: "63m", memory: "143Mi"}`,
		`limits: {cpu: "633m", memory: "643Mi"}`,
	} {
		if !strings.Contains(bundle.StackYAML, expected) {
			t.Fatalf("expected generated stack to contain %q", expected)
		}
	}
}

func TestRenderApplicationManifestContainsOnlySelectedApplication(t *testing.T) {
	manifest, err := RenderApplicationManifest(DefaultConfig(), "vmagent", true)
	if err != nil {
		t.Fatalf("RenderApplicationManifest returned error: %v", err)
	}
	if !strings.Contains(manifest, "name: vmagent") {
		t.Fatalf("expected vmagent resources: %s", manifest)
	}
	documents, err := parseResourceDocuments(manifest)
	if err != nil {
		t.Fatalf("generated application manifest is invalid: %v", err)
	}
	for _, document := range documents {
		if document.Kind == "Namespace" {
			t.Fatalf("application manifest must not manage the shared namespace")
		}
		if document.Name == "victoria-metrics" || document.Name == "alert-forwarder-monitoring-sync" {
			t.Fatalf("application manifest contains dependency or shared resource %s/%s", document.Kind, document.Name)
		}
	}
}

func TestRenderSelectedManifestContainsOnlyRequestedBuiltInApplication(t *testing.T) {
	config := DefaultConfig()
	catalog := DefaultApplicationCatalog()
	zookeeper := catalog["zookeeper"]
	zookeeper.Enabled = true
	zookeeper.Values = map[string]string{"replicas": "3"}
	nginx := catalog["nginx"]
	nginx.Enabled = true
	config.Stack.Applications = map[string]ApplicationSpec{
		"zookeeper": zookeeper,
		"nginx":     nginx,
	}

	manifest, err := RenderSelectedManifest(config, InstallSelection{Applications: []string{"zookeeper"}})
	if err != nil {
		t.Fatalf("RenderSelectedManifest returned error: %v", err)
	}
	if !strings.Contains(manifest, "name: zookeeper") {
		t.Fatalf("expected zookeeper resources in selected manifest:\n%s", manifest)
	}
	if strings.Contains(manifest, "name: nginx") || strings.Contains(manifest, "name: nginx-config") {
		t.Fatalf("selected manifest must not contain unrelated nginx resources:\n%s", manifest)
	}
	if strings.Contains(manifest, "name: alert-forwarder-monitoring-sync") {
		t.Fatalf("standard middleware manifest must not contain monitoring sync Secret:\n%s", manifest)
	}
}

func TestRenderSelectedRedisManifestDoesNotContainEnabledApollo(t *testing.T) {
	config := DefaultConfig()
	catalog := DefaultApplicationCatalog()
	redis := catalog["redis"]
	redis.Enabled = true
	redis.Values["password"] = "test-password"
	apollo := catalog["apollo"]
	apollo.Enabled = true
	config.Stack.Applications = map[string]ApplicationSpec{
		"redis":  redis,
		"apollo": apollo,
	}

	manifest, err := RenderSelectedManifest(config, InstallSelection{Applications: []string{"redis"}})
	if err != nil {
		t.Fatalf("RenderSelectedManifest returned error: %v", err)
	}
	documents, err := parseResourceDocuments(manifest)
	if err != nil {
		t.Fatalf("selected Redis manifest is invalid: %v", err)
	}
	redisResources := 0
	for _, document := range documents {
		if document.Name == "apollo" || document.Name == "apollo-service" {
			t.Fatalf("selected Redis manifest contains unrelated Apollo resource: %s/%s", document.Kind, document.Name)
		}
		if document.Name == "redis" || document.Name == "redis-headless" {
			redisResources++
		}
	}
	if redisResources != 3 {
		t.Fatalf("expected three Redis resources, got %d: %s", redisResources, manifest)
	}
}

func TestCustomApplicationManifestReplacesGeneratedResources(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Manifests = map[string]string{
		"victoria_metrics": `apiVersion: v1
kind: Service
metadata:
  name: victoria-metrics
  namespace: monitoring
  labels:
    app.kubernetes.io/managed-by: alert-forwarder
spec:
  selector:
    app.kubernetes.io/name: victoria-metrics
  ports:
    - name: http
      port: 8428
      targetPort: http
`,
	}

	bundle, err := Render(config)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	documents, err := parseResourceDocuments(bundle.StackYAML)
	if err != nil {
		t.Fatal(err)
	}
	var victoriaServiceCount int
	for _, document := range documents {
		if document.Name != "victoria-metrics" {
			continue
		}
		if document.Kind == "Service" {
			victoriaServiceCount++
		}
		if document.Kind == "StatefulSet" || document.Kind == "PersistentVolumeClaim" {
			t.Fatalf("default VictoriaMetrics resource was not replaced: %s/%s", document.Kind, document.Name)
		}
	}
	if victoriaServiceCount != 1 {
		t.Fatalf("expected one custom VictoriaMetrics service, got %d", victoriaServiceCount)
	}
}

func TestValidateApplicationManifestRejectsResourcesOwnedByAnotherApplication(t *testing.T) {
	config := DefaultConfig()
	manifest, err := RenderApplicationManifest(config, "victoria_metrics", true)
	if err != nil {
		t.Fatal(err)
	}
	config.Stack.Manifests = map[string]string{"vmagent": manifest}
	if err := ValidateConfig(config); err == nil || !strings.Contains(err.Error(), "VictoriaMetrics") && !strings.Contains(err.Error(), "victoria_metrics") {
		t.Fatalf("expected cross-application ownership error, got %v", err)
	}
}

func TestValidateApplicationManifestNormalizesBuiltinManifestNamespace(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Manifests = map[string]string{
		"grafana": `apiVersion: v1
kind: Service
metadata:
  name: grafana-extra
  namespace: production
`,
	}
	normalized := NormalizeConfig(config)
	manifest := normalized.Stack.Manifests["grafana"]
	if !strings.Contains(manifest, "namespace: monitoring") {
		t.Fatalf("expected builtin custom manifest namespace to normalize to monitoring, got:\n%s", manifest)
	}
	if err := ValidateConfig(normalized); err != nil {
		t.Fatalf("expected normalized builtin manifest to validate, got %v", err)
	}
}

func TestValidateApplicationManifestRejectsDuplicateResources(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Manifests = map[string]string{
		"grafana": `apiVersion: v1
kind: Service
metadata:
  name: grafana-extra
  namespace: monitoring
---
apiVersion: v1
kind: Service
metadata:
  name: grafana-extra
  namespace: monitoring
`,
	}
	if err := ValidateConfig(config); err == nil || !strings.Contains(err.Error(), "包含重复资源 Service/grafana-extra") {
		t.Fatalf("expected duplicate resource validation error, got %v", err)
	}
}

func TestParameterizeApplicationYAML(t *testing.T) {
	result, err := ParameterizeApplicationYAML(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: demo
spec:
  replicas: 2
  template:
    spec:
      containers:
        - name: demo
          image: registry.example.com/demo:v1
          env:
            - name: DB_HOST
              value: mysql.internal
            - name: DB_PASSWORD
              value: secret-demo
`)
	if err != nil {
		t.Fatalf("ParameterizeApplicationYAML returned error: %v", err)
	}
	if !strings.Contains(result.Manifest, "{{APP_PARAM:image}}") {
		t.Fatalf("expected image placeholder, got:\n%s", result.Manifest)
	}
	if !strings.Contains(result.Manifest, "{{APP_PARAM:db_host}}") {
		t.Fatalf("expected db host placeholder, got:\n%s", result.Manifest)
	}
	if !strings.Contains(result.Manifest, "{{APP_PARAM:db_password}}") {
		t.Fatalf("expected db password placeholder, got:\n%s", result.Manifest)
	}
	if got := result.Values["image"]; got != "registry.example.com/demo:v1" {
		t.Fatalf("expected extracted image value, got %q", got)
	}
	if got := result.Values["db_host"]; got != "mysql.internal" {
		t.Fatalf("expected extracted host value, got %q", got)
	}
	if got := result.Values["db_password"]; got != "secret-demo" {
		t.Fatalf("expected extracted password value, got %q", got)
	}
}

func TestApplySharedApplicationValuesUsesCommonDatabaseDefaults(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common.Environments[0].Database = CommonDatabaseSpec{
		Host:               "mysql.shared.svc",
		Port:               "3307",
		User:               "shared-user",
		Password:           "shared-pass",
		NacosDBName:        "nacos_shared",
		XXLJobDBName:       "xxl_job_shared",
		ApolloConfigDBName: "apollo_config_shared",
		ApolloPortalDBName: "apollo_portal_shared",
	}

	nacos := applySharedApplicationValues(config, DefaultApplicationCatalog()["nacos"])
	if got := nacos.Values["db_host"]; got != "mysql.shared.svc" {
		t.Fatalf("expected nacos db_host to inherit common value, got %q", got)
	}
	if got := nacos.Values["db_name"]; got != "nacos_shared" {
		t.Fatalf("expected nacos db_name to inherit common value, got %q", got)
	}

	apollo := applySharedApplicationValues(config, DefaultApplicationCatalog()["apollo"])
	if got := apollo.Values["db_user"]; got != "shared-user" {
		t.Fatalf("expected apollo db_user to inherit common value, got %q", got)
	}
	if got := apollo.Values["config_db_name"]; got != "apollo_config_shared" {
		t.Fatalf("expected apollo config db name to inherit common value, got %q", got)
	}
	if got := apollo.Values["portal_db_name"]; got != "apollo_portal_shared" {
		t.Fatalf("expected apollo portal db name to inherit common value, got %q", got)
	}

	xxljob := applySharedApplicationValues(config, DefaultApplicationCatalog()["xxljob"])
	if got := xxljob.Values["db_name"]; got != "xxl_job_shared" {
		t.Fatalf("expected xxljob db_name to inherit common value, got %q", got)
	}
}

func TestApplySharedApplicationValuesKeepsExplicitOverride(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common.Environments[0].Database.Host = "mysql.shared.svc"
	config.Stack.Common.Environments[0].Database.Password = "shared-pass"

	app := DefaultApplicationCatalog()["nacos"]
	app.Values = map[string]string{
		"db_host":     "mysql.override.svc",
		"db_password": "custom-pass",
	}
	app = applySharedApplicationValues(config, app)

	if got := app.Values["db_host"]; got != "mysql.override.svc" {
		t.Fatalf("expected explicit db_host override to win, got %q", got)
	}
	if got := app.Values["db_password"]; got != "custom-pass" {
		t.Fatalf("expected explicit db_password override to win, got %q", got)
	}
}

func TestApplySharedApplicationValuesUsesSelectedEnvironment(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common.SelectedEnvironment = "prod"
	config.Stack.Common.Environments = []CommonEnvironmentSpec{
		{
			Key:          "test",
			Name:         "测试环境",
			Namespace:    "project-jitu-test",
			ServiceType:  "ClusterIP",
			StorageClass: "local-path",
			Database: CommonDatabaseSpec{
				Host:        "mysql.test.svc",
				Port:        "3306",
				User:        "test-user",
				NacosDBName: "nacos_test",
			},
		},
		{
			Key:          "prod",
			Name:         "生产环境",
			Namespace:    "project-jitu-prod",
			ServiceType:  "NodePort",
			StorageClass: "openebs-hostpath",
			Database: CommonDatabaseSpec{
				Host:        "mysql.prod.svc",
				Port:        "3307",
				User:        "prod-user",
				Password:    "prod-pass",
				NacosDBName: "nacos_prod",
			},
		},
	}

	nacos := applySharedApplicationValues(config, DefaultApplicationCatalog()["nacos"])
	if got := nacos.Values["db_host"]; got != "mysql.prod.svc" {
		t.Fatalf("expected selected environment db_host, got %q", got)
	}
	if got := nacos.Values["service_type"]; got != "NodePort" {
		t.Fatalf("expected selected environment service_type, got %q", got)
	}
	if got := nacos.Values["storage_class"]; got != "openebs-hostpath" {
		t.Fatalf("expected selected environment storage_class, got %q", got)
	}
	if got := nacos.Values["environment_key"]; got != "prod" {
		t.Fatalf("expected selected environment key, got %q", got)
	}
	if got := nacos.Values["environment_name"]; got != "生产环境" {
		t.Fatalf("expected selected environment name, got %q", got)
	}
	if got := nacos.Values["route_scope"]; got != "prod-nacos" {
		t.Fatalf("expected generated route_scope, got %q", got)
	}
}

func TestApplySharedApplicationValuesResolvesStandardImageWithRegistry(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common.SelectedEnvironment = "prod"
	config.Stack.Common.Environments = []CommonEnvironmentSpec{
		{
			Key:           "prod",
			Name:          "生产环境",
			Namespace:     "project-jitu",
			ImageRegistry: "docker.e6gpshk.com:8443/e6yun-common",
			Database:      config.Stack.Common.Database,
		},
	}

	rabbitmq := applySharedApplicationValues(config, DefaultApplicationCatalog()["rabbitmq"])
	if got := rabbitmq.Values["image"]; got != "docker.e6gpshk.com:8443/e6yun-common/e6-rabbitmq:3.11-management" {
		t.Fatalf("expected rabbitmq image to inherit registry prefix, got %q", got)
	}

	apollo := applySharedApplicationValues(config, DefaultApplicationCatalog()["apollo"])
	if got := apollo.Values["config_image"]; got != "docker.e6gpshk.com:8443/e6yun-common/apollo-configservice:1.5.2" {
		t.Fatalf("expected fully qualified apollo image to remain unchanged, got %q", got)
	}

	zookeeper := applySharedApplicationValues(config, DefaultApplicationCatalog()["zookeeper"])
	if got := zookeeper.Values["image"]; got != "docker.e6gpshk.com:8443/e6yun-common/e6-zookeeper:3.9" {
		t.Fatalf("expected zookeeper image to inherit registry prefix, got %q", got)
	}
}

func TestStandardMiddlewareManifestIncludesAlertingLabels(t *testing.T) {
	app := DefaultApplicationCatalog()["rabbitmq"]
	for _, expected := range []string{
		`app.kubernetes.io/part-of: middleware`,
		`alert-forwarder.e6yun.com/category: middleware`,
		`alert-forwarder.e6yun.com/environment: "{{APP_PARAM:environment_key}}"`,
		`alert-forwarder.e6yun.com/namespace: "{{APP_PARAM:namespace}}"`,
		`alert-forwarder.e6yun.com/route-scope: "{{APP_PARAM:route_scope}}"`,
		`monitoring.e6yun.com/workload-type: middleware`,
		`monitoring.e6yun.com/middleware-type: rabbitmq`,
		`monitoring.e6yun.com/scrape: "true"`,
		`monitoring.e6yun.com/metrics-job: rabbitmq`,
		`monitoring.e6yun.com/metrics-port-name: metrics`,
	} {
		if !strings.Contains(app.Manifest, expected) {
			t.Fatalf("expected rabbitmq manifest to contain %q, got:\n%s", expected, app.Manifest)
		}
	}

	for _, key := range []string{"apollo", "nacos", "xxljob"} {
		app := DefaultApplicationCatalog()[key]
		for _, expected := range []string{
			`monitoring.e6yun.com/scrape: "false"`,
			`monitoring.e6yun.com/metrics-mode: spring-boot-manual`,
		} {
			if !strings.Contains(app.Manifest, expected) {
				t.Fatalf("expected %s manifest to contain %q, got:\n%s", key, expected, app.Manifest)
			}
		}
	}

	redis := DefaultApplicationCatalog()["redis"]
	for _, expected := range []string{
		`monitoring.e6yun.com/workload-type: middleware`,
		`monitoring.e6yun.com/middleware-type: redis`,
		`monitoring.e6yun.com/scrape: "false"`,
		`monitoring.e6yun.com/metrics-mode: external-exporter`,
	} {
		if !strings.Contains(redis.Manifest, expected) {
			t.Fatalf("expected redis manifest to contain %q, got:\n%s", expected, redis.Manifest)
		}
	}
}

func TestNormalizeConfigMigratesLegacyCommonConfigToEnvironment(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common = CommonConfigSpec{
		DefaultNamespace: "project-jitu-uat",
		Database: CommonDatabaseSpec{
			Host:               "mysql.legacy.svc",
			Port:               "3308",
			User:               "legacy-user",
			Password:           "legacy-pass",
			NacosDBName:        "nacos_legacy",
			XXLJobDBName:       "xxljob_legacy",
			ApolloConfigDBName: "apollo_config_legacy",
			ApolloPortalDBName: "apollo_portal_legacy",
		},
	}

	normalized := NormalizeConfig(config)
	if len(normalized.Stack.Common.Environments) != 1 {
		t.Fatalf("expected one migrated environment, got %d", len(normalized.Stack.Common.Environments))
	}
	environment := normalized.Stack.Common.Environments[0]
	if environment.Key == "" {
		t.Fatal("expected migrated environment to have a stable key")
	}
	if environment.Namespace != "project-jitu-uat" {
		t.Fatalf("expected migrated namespace, got %q", environment.Namespace)
	}
	if environment.Database.Host != "mysql.legacy.svc" {
		t.Fatalf("expected migrated db host, got %q", environment.Database.Host)
	}
	if normalized.Stack.Common.SelectedEnvironment != environment.Key {
		t.Fatalf("expected selected environment to point at migrated environment, got %q", normalized.Stack.Common.SelectedEnvironment)
	}
}

func TestNormalizeConfigPreservesBuiltinParameterOverrides(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Applications = map[string]ApplicationSpec{
		"zookeeper": {
			Key:     "zookeeper",
			BuiltIn: true,
			Enabled: false,
			Parameters: []ApplicationParameter{
				{Key: "replicas", Label: "副本数", Type: "number", Description: "自定义副本说明。", Default: "5", Required: true},
				{Key: "heap", Label: "JVM Heap", Type: "text", Description: "自定义堆配置。", Default: "512M", Required: true},
			},
			Values: map[string]string{
				"replicas": "5",
				"heap":     "512M",
			},
		},
	}

	normalized := NormalizeConfig(config)
	app := normalized.Stack.Applications["zookeeper"]
	parameters := map[string]ApplicationParameter{}
	for _, item := range app.Parameters {
		parameters[item.Key] = item
	}
	if got := parameters["replicas"].Default; got != "5" {
		t.Fatalf("expected zookeeper replicas default override to persist, got %q", got)
	}
	if got := parameters["replicas"].Description; got != "自定义副本说明。" {
		t.Fatalf("expected zookeeper replicas description override to persist, got %q", got)
	}
	if got := parameters["heap"].Default; got != "512M" {
		t.Fatalf("expected zookeeper heap default override to persist, got %q", got)
	}
	if got := app.Values["replicas"]; got != "5" {
		t.Fatalf("expected zookeeper replicas value override to persist, got %q", got)
	}
}

func TestNormalizeConfigMigratesLegacyBuiltinManifestOverride(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Applications = seededApplicationCatalog()
	config.Stack.Manifests = map[string]string{
		"apollo": `apiVersion: v1
kind: Service
metadata:
  name: apollo-legacy
spec:
  selector:
    app: apollo
  ports:
    - port: 8080
      targetPort: 8080
`,
	}

	normalized := NormalizeConfig(config)
	if _, exists := normalized.Stack.Manifests["apollo"]; exists {
		t.Fatalf("expected legacy builtin manifest override to be removed from stack.manifests, got %#v", normalized.Stack.Manifests["apollo"])
	}
	apollo := normalized.Stack.Applications["apollo"]
	if !strings.Contains(apollo.Manifest, "name: apollo-legacy") {
		t.Fatalf("expected legacy builtin manifest override to migrate into stack.applications[apollo].manifest, got:\n%s", apollo.Manifest)
	}
}

func TestNormalizeConfigKeepsCustomApolloManifestWithoutJavaOpts(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Applications = seededApplicationCatalog()
	config.Stack.Applications["apollo"] = ApplicationSpec{
		Key:     "apollo",
		BuiltIn: true,
		Enabled: true,
		Manifest: `apiVersion: apps/v1
kind: Deployment
metadata:
  name: apollo
spec:
  template:
    spec:
      containers:
        - name: apollo-configservice
          image: docker.e6gpshk.com:8443/e6yun-common/apollo-configservice:1.5.2
          env:
            - name: DS_URL
              value: jdbc:mysql://mysql:3306/apolloconfigdb?useSSL=false
`,
	}

	normalized := NormalizeConfig(config)
	apollo := normalized.Stack.Applications["apollo"]
	if !strings.Contains(apollo.Manifest, "name: apollo-configservice") || !strings.Contains(apollo.Manifest, "jdbc:mysql://mysql:3306/apolloconfigdb?useSSL=false") {
		t.Fatalf("expected custom Apollo manifest to persist even without JAVA_OPTS marker, got:\n%s", apollo.Manifest)
	}
}

func TestDependentApplicationsDefaultToThreeZookeeperEndpoints(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common.SelectedEnvironment = "prod"
	config.Stack.Common.Environments = []CommonEnvironmentSpec{
		{
			Key:           "prod",
			Name:          "生产环境",
			Namespace:     "project-jitu",
			ImageRegistry: "docker.e6gpshk.com:8443/e6yun-common",
		},
	}
	config.Stack.Applications = seededApplicationCatalog()
	zk := config.Stack.Applications["zookeeper"]
	zk.Values["replicas"] = "1"
	config.Stack.Applications["zookeeper"] = zk

	zkui := config.Stack.Applications["zkui"]
	zkui = applySharedApplicationValues(config, zkui)
	zkui = enrichComputedApplicationValues(config, zkui)
	if got := zkui.Values["zookeeper_address"]; got != "zookeeper-0.zookeeper-headless.project-jitu.svc.cluster.local:2181,zookeeper-1.zookeeper-headless.project-jitu.svc.cluster.local:2181,zookeeper-2.zookeeper-headless.project-jitu.svc.cluster.local:2181" {
		t.Fatalf("expected zkui zookeeper_address to default to three zookeeper endpoints, got %q", got)
	}

	storm := config.Stack.Applications["storm"]
	storm = applySharedApplicationValues(config, storm)
	storm = enrichComputedApplicationValues(config, storm)
	manifest, err := resolveApplicationParameters(storm)
	if err != nil {
		t.Fatalf("resolveApplicationParameters returned error: %v", err)
	}
	for _, expected := range []string{
		`- "zookeeper-0.zookeeper-headless.project-jitu.svc.cluster.local"`,
		`- "zookeeper-1.zookeeper-headless.project-jitu.svc.cluster.local"`,
		`- "zookeeper-2.zookeeper-headless.project-jitu.svc.cluster.local"`,
	} {
		if !strings.Contains(manifest, expected) {
			t.Fatalf("expected storm manifest to contain default three-node zookeeper endpoint %q, got:\n%s", expected, manifest)
		}
	}
}

func TestStormDefaultsToThreeNimbusReplicas(t *testing.T) {
	app := DefaultApplicationCatalog()["storm"]
	parameters := map[string]ApplicationParameter{}
	for _, item := range app.Parameters {
		parameters[item.Key] = item
	}
	if got := parameters["nimbus_replicas"].Default; got != "3" {
		t.Fatalf("expected storm nimbus_replicas default to be 3, got %q", got)
	}

	app = applyApplicationValueDefaults(app)
	if got := app.Values["nimbus_replicas"]; got != "3" {
		t.Fatalf("expected storm nimbus_replicas seeded value to be 3, got %q", got)
	}
}

func TestResolveApplicationParametersUsesZookeeper39Entrypoint(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common.SelectedEnvironment = "prod"
	config.Stack.Common.Environments = []CommonEnvironmentSpec{
		{
			Key:           "prod",
			Name:          "生产环境",
			Namespace:     "project-jitu",
			ImageRegistry: "docker.e6gpshk.com:8443/e6yun-common",
		},
	}

	app := DefaultApplicationCatalog()["zookeeper"]
	app.Enabled = true
	app = applySharedApplicationValues(config, app)
	app = enrichComputedApplicationValues(config, app)

	manifest, err := resolveApplicationParameters(app)
	if err != nil {
		t.Fatalf("resolveApplicationParameters returned error: %v", err)
	}
	for _, expected := range []string{
		"serviceName: zookeeper-headless",
		"exec /docker-entrypoint.sh zkServer.sh start-foreground",
		"export ZOO_MY_ID=\"$((${HOSTNAME##*-} + 1))\"",
		"server.1=zookeeper-0.zookeeper-headless.project-jitu.svc.cluster.local:2888:3888;2181",
		"name: ZOO_INIT_LIMIT",
		"name: ZOO_CFG_EXTRA",
		"echo ruok | nc -w 2 127.0.0.1 2181 | grep imok",
	} {
		if !strings.Contains(manifest, expected) {
			t.Fatalf("expected zookeeper manifest to contain %q, got:\n%s", expected, manifest)
		}
	}
	if strings.Contains(manifest, "/start-zookeeper") || strings.Contains(manifest, "/zookeeper-ready") {
		t.Fatalf("expected legacy zookeeper startup helpers to be removed, got:\n%s", manifest)
	}
}

func TestApplicationManifestUsesEnvironmentNamespaceWithoutChangingStackNamespace(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Namespace = "logging"
	config.Stack.Common.SelectedEnvironment = "prod"
	config.Stack.Common.Environments = []CommonEnvironmentSpec{
		{
			Key:       "prod",
			Name:      "生产环境",
			Namespace: "project-jitu",
			Database:  config.Stack.Common.Database,
		},
	}
	app := ApplicationSpec{
		Key:     "demo-service",
		Name:    "Demo Service",
		Enabled: true,
		Manifest: `apiVersion: v1
kind: Service
metadata:
  name: demo-service
spec:
  selector:
    app: demo-service
  ports:
    - name: http
      port: 80
      targetPort: 8080
`,
	}

	manifest, documents, err := applicationManifestDocuments(config, app)
	if err != nil {
		t.Fatalf("applicationManifestDocuments returned error: %v", err)
	}
	if !strings.Contains(manifest, "namespace: project-jitu") {
		t.Fatalf("expected application manifest to use environment namespace, got:\n%s", manifest)
	}
	for _, document := range documents {
		if document.Namespace != "project-jitu" {
			t.Fatalf("expected all application resources to use project-jitu, got %s/%s namespace %q", document.Kind, document.Name, document.Namespace)
		}
	}
}

func TestResolveApplicationParametersRendersNumericReplicasWithoutQuotes(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Common.SelectedEnvironment = "prod"
	config.Stack.Common.Environments = []CommonEnvironmentSpec{
		{
			Key:           "prod",
			Name:          "生产环境",
			Namespace:     "project-jitu",
			ImageRegistry: "docker.e6gpshk.com:8443/e6yun-common",
			Database:      config.Stack.Common.Database,
			ServiceType:   "NodePort",
		},
	}

	app := DefaultApplicationCatalog()["apollo"]
	app.Values["replicas"] = "1"
	app.Values["db_host"] = "mysql.internal"
	app.Values["db_password"] = "secret-demo"
	app = applySharedApplicationValues(config, app)

	manifest, err := resolveApplicationParameters(app)
	if err != nil {
		t.Fatalf("resolveApplicationParameters returned error: %v", err)
	}
	if !strings.Contains(manifest, "replicas: 1\n") {
		t.Fatalf("expected numeric replicas without quotes, got:\n%s", manifest)
	}
	if strings.Contains(manifest, "replicas: \"1\"") {
		t.Fatalf("replicas must not be quoted in rendered manifest:\n%s", manifest)
	}
	configDBURL := "jdbc:mysql://mysql.internal:3306/apolloconfigdb?useSSL=false"
	portalDBURL := "jdbc:mysql://mysql.internal:3306/apolloportaldb?useSSL=false"
	if strings.Count(manifest, configDBURL) != 2 {
		t.Fatalf("expected Apollo Config/Admin DS_URL to use %q twice, got:\n%s", configDBURL, manifest)
	}
	if strings.Count(manifest, portalDBURL) != 1 {
		t.Fatalf("expected Apollo Portal DS_URL to use %q once, got:\n%s", portalDBURL, manifest)
	}
	if strings.Contains(manifest, "characterEncoding=utf8") || strings.Contains(manifest, "&useSSL=false") || strings.Contains(manifest, "useSSL=false&") {
		t.Fatalf("expected Apollo DS_URL values to keep only ?useSSL=false, got:\n%s", manifest)
	}
	if !strings.Contains(manifest, "-Dapollo_profile=github,auth -Deureka.service.url=http://localhost:8080/eureka") {
		t.Fatalf("expected portal java opts to include eureka url, got:\n%s", manifest)
	}
}

func TestResolveImage(t *testing.T) {
	tests := []struct {
		name     string
		registry string
		image    string
		want     string
	}{
		{name: "short name with tag", registry: "registry.example.com/team", image: "prometheus:3.2.0", want: "registry.example.com/team/prometheus:3.2.0"},
		{name: "repository path", registry: "registry.example.com/team", image: "grafana/grafana:10.1.5", want: "registry.example.com/team/grafana/grafana:10.1.5"},
		{name: "qualified registry", registry: "registry.example.com/team", image: "quay.io/prometheus/prometheus:v3.2.0", want: "quay.io/prometheus/prometheus:v3.2.0"},
		{name: "qualified host port", registry: "registry.example.com/team", image: "registry.local:5000/prometheus:v3.2.0", want: "registry.local:5000/prometheus:v3.2.0"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveImage(test.registry, test.image); got != test.want {
				t.Fatalf("resolveImage() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRenderYAMLModeUsesRawDocuments(t *testing.T) {
	config := DefaultConfig()
	config.VictoriaMetrics.ConfigMode = ModeYAML
	config.VictoriaMetrics.RulesMode = ModeYAML
	config.VictoriaMetrics.RawConfigYAML = "global:\n  scrape_interval: 1m\nscrape_configs: []"
	config.VictoriaMetrics.RawRulesYAML = "groups: []"
	config.Alertmanager.Mode = ModeYAML
	config.Alertmanager.RawYAML = "route:\n  receiver: null\nreceivers:\n  - name: null"

	bundle, err := Render(config)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	if bundle.VMAgentYAML != config.VictoriaMetrics.RawConfigYAML+"\n" {
		t.Fatalf("raw vmagent yaml was not preserved")
	}
}

func TestRenderUsesConfiguredControlPlaneForManagedAlertmanagerReceiver(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Namespace = "autoaudit"
	config.Stack.ControlPlaneURL = "http://alert-forwarder.autoaudit.svc:8080"

	bundle, err := Render(config)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	if !strings.Contains(bundle.AlertmanagerYAML, "url: http://alert-forwarder.autoaudit.svc:8080/prometheusalert") {
		t.Fatalf("expected alertmanager receiver to follow control plane URL:\n%s", bundle.AlertmanagerYAML)
	}
	if !strings.Contains(bundle.StackYAML, "app: node-exporter") {
		t.Fatalf("expected node-exporter service discovery label")
	}
	if !strings.Contains(bundle.StackYAML, "fieldPath: spec.nodeName") {
		t.Fatalf("expected Alloy to use the Kubernetes node name as HOSTNAME")
	}
	if !strings.Contains(bundle.StackYAML, "store: tsdb") || !strings.Contains(bundle.StackYAML, "schema: v13") {
		t.Fatalf("expected current Loki TSDB schema")
	}
	if !strings.Contains(bundle.StackYAML, "loki.source.file") ||
		!strings.Contains(bundle.StackYAML, "file_match") ||
		!strings.Contains(bundle.StackYAML, "tail_from_end = true") ||
		!strings.Contains(bundle.StackYAML, "sync_period = \"10s\"") ||
		!strings.Contains(bundle.StackYAML, "loki.write") ||
		!strings.Contains(bundle.StackYAML, "max_line_size_truncate: true") {
		t.Fatalf("expected Alloy Loki pipeline")
	}
}

func TestValidateRejectsDuplicateJobs(t *testing.T) {
	config := DefaultConfig()
	config.VictoriaMetrics.Jobs = append(config.VictoriaMetrics.Jobs, config.VictoriaMetrics.Jobs[0])
	if err := ValidateConfig(config); err == nil {
		t.Fatal("expected duplicate job validation error")
	}
}

func TestValidateRejectsInvalidScrapePortNumber(t *testing.T) {
	config := DefaultConfig()
	for index := range config.VictoriaMetrics.Jobs {
		if config.VictoriaMetrics.Jobs[index].ID == "spring-boot-microservices" {
			config.VictoriaMetrics.Jobs[index].PortNumber = 70000
			break
		}
	}
	if err := ValidateConfig(config); err == nil || !strings.Contains(err.Error(), "端口号") {
		t.Fatalf("expected invalid scrape port validation error, got %v", err)
	}
}

func TestNormalizeConfigMigratesLegacyPrometheusConfiguration(t *testing.T) {
	legacyJSON := `{
		"stack": {
			"modules": {"prometheus": true, "promtail": true},
			"storage": {"prometheus_size": "80Gi"},
			"resources": {
				"prometheus": {
					"request_cpu": "333m",
					"request_memory": "777Mi",
					"limit_cpu": "2",
					"limit_memory": "3Gi"
				}
			}
		},
		"prometheus": {
			"config_mode": "form",
			"rules_mode": "form",
			"scrape_interval": "20s",
			"jobs": [],
			"rule_groups": []
		}
	}`
	var config Config
	if err := json.Unmarshal([]byte(legacyJSON), &config); err != nil {
		t.Fatalf("decode legacy config: %v", err)
	}

	config = NormalizeConfig(config)
	if config.VictoriaMetrics.ScrapeInterval != "20s" {
		t.Fatalf("legacy scrape interval was not migrated: %#v", config.VictoriaMetrics)
	}
	if !config.Stack.Modules.VMAgent || !config.Stack.Modules.VictoriaMetrics || !config.Stack.Modules.VMAlert || !config.Stack.Modules.Alloy {
		t.Fatalf("legacy modules were not migrated: %#v", config.Stack.Modules)
	}
	if config.Stack.Storage.VictoriaMetricsSize != "80Gi" {
		t.Fatalf("legacy storage was not migrated: %#v", config.Stack.Storage)
	}
	if config.Stack.Resources.VictoriaMetrics.RequestCPU != "333m" {
		t.Fatalf("legacy resource limits were not migrated: %#v", config.Stack.Resources.VictoriaMetrics)
	}

	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatalf("encode normalized config: %v", err)
	}
	if strings.Contains(string(raw), `"prometheus"`) || strings.Contains(string(raw), `"promtail"`) {
		t.Fatalf("normalized config still exposes legacy fields: %s", raw)
	}
}
