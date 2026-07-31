package impl

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorePersistsDraftRevisionAndSyncToken(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "monitoring.db"))
	ctx := context.Background()

	state, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if state.Config.SyncToken == "" {
		t.Fatal("expected generated sync token")
	}
	originalToken := state.Config.SyncToken

	draft := state.Config
	draft.SyncToken = ""
	draft.Stack.Namespace = "observability"
	saved, err := store.SaveDraft(ctx, draft, "admin")
	if err != nil {
		t.Fatalf("SaveDraft returned error: %v", err)
	}
	if saved.SyncToken != originalToken {
		t.Fatal("expected blank API token to preserve stored sync token")
	}

	bundle, err := Render(saved)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	revision, err := store.Publish(ctx, saved, bundle, "admin", "first release")
	if err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	if revision.Version != 1 || revision.ID <= 0 {
		t.Fatalf("unexpected revision: %#v", revision)
	}

	active, activeConfig, err := store.ActiveBundle(ctx)
	if err != nil {
		t.Fatalf("ActiveBundle returned error: %v", err)
	}
	if active.ID != revision.ID || activeConfig.SyncToken != originalToken {
		t.Fatalf("active revision or token mismatch")
	}
}

func TestStoreLoadSeedsBuiltinApplicationsIntoDatabase(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "monitoring.db"))
	ctx := context.Background()

	db, err := store.open()
	if err != nil {
		t.Fatalf("open returned error: %v", err)
	}
	legacy := DefaultConfig()
	legacy.Stack.Applications = map[string]ApplicationSpec{}
	if err := saveConfig(ctx, db, legacy, 0, "tester"); err != nil {
		_ = db.Close()
		t.Fatalf("saveConfig returned error: %v", err)
	}
	_ = db.Close()

	state, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(state.Config.Stack.Applications) == 0 {
		t.Fatal("expected built-in applications to be seeded into config")
	}
	apollo, ok := state.Config.Stack.Applications["apollo"]
	if !ok || !apollo.BuiltIn {
		t.Fatalf("expected apollo built-in application to be present, got %#v", apollo)
	}
	if got := apollo.Values["jdbc_options"]; got != "useSSL=false" {
		t.Fatalf("expected apollo jdbc_options default to be seeded from catalog, got %q", got)
	}
	if _, ok := state.Catalog["apollo"]; !ok {
		t.Fatal("expected state catalog to be derived from persisted built-in applications")
	}

	db, err = store.open()
	if err != nil {
		t.Fatalf("reopen returned error: %v", err)
	}
	defer db.Close()

	var raw string
	if err := db.QueryRowContext(ctx, `SELECT config_json FROM monitoring_configs WHERE id = 1`).Scan(&raw); err != nil {
		t.Fatalf("query config_json returned error: %v", err)
	}
	var persisted Config
	if err := json.Unmarshal([]byte(raw), &persisted); err != nil {
		t.Fatalf("unmarshal persisted config returned error: %v", err)
	}
	if _, ok := persisted.Stack.Applications["apollo"]; !ok {
		t.Fatal("expected seeded built-in applications to be persisted back into database")
	}
}

func TestStoreLoadMigratesManagedScrapeJobs(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "monitoring.db"))
	ctx := context.Background()

	db, err := store.open()
	if err != nil {
		t.Fatalf("open returned error: %v", err)
	}
	legacy := DefaultConfig()
	jobs := make([]ScrapeJob, 0, len(legacy.VictoriaMetrics.Jobs))
	for _, job := range legacy.VictoriaMetrics.Jobs {
		if job.ID == "spring-boot-microservices" {
			job.Type = "kubernetes_endpoints"
			job.Namespaces = []string{"project-jitu-uat"}
			job.AppPattern = ""
			job.PortName = "http|http-.*|tcp8080"
			job.PortNumber = 0
			job.MetricsPathAnnotation = "monitoring.e6yun.com/metrics-path"
			job.SelectorLabels = map[string]string{
				"monitoring.e6yun.com/workload-type": "microservice",
				"monitoring.e6yun.com/scrape":        "true",
			}
			job.LabelMappings = map[string]string{"app": "app.kubernetes.io/name"}
			job.ExtraLabels = nil
		}
		if job.ID != "alert-forwarder" {
			jobs = append(jobs, job)
		}
	}
	jobs = append(jobs, ScrapeJob{
		ID: "redis-exporter", Name: "redis-exporter", Enabled: true, Type: "static",
		Scheme: "http", MetricsPath: "/metrics", Interval: "30s", Timeout: "10s",
		StaticTargets: []string{"redis-exporter:9121"},
	})
	legacy.VictoriaMetrics.Jobs = jobs
	legacyBundle, err := Render(legacy)
	if err != nil {
		_ = db.Close()
		t.Fatalf("render legacy config returned error: %v", err)
	}
	legacyBundle.VMAgentYAML = `global:
  scrape_interval: 15s
scrape_configs:
  - job_name: spring-boot-microservices
    kubernetes_sd_configs:
      - role: endpoints
    metrics_path: /actuator/prometheus
`
	if !vmagentYAMLHasLegacyMicroserviceJob(legacyBundle.VMAgentYAML) {
		t.Fatalf("expected legacy vmagent bundle to be detected:\n%s", legacyBundle.VMAgentYAML)
	}
	if !usesManagedMicroserviceScrapeJob(NormalizeConfig(legacy)) {
		t.Fatalf("expected normalized legacy config to use managed microservice job: %#v", NormalizeConfig(legacy).VictoriaMetrics.Jobs)
	}
	legacyRevision, err := publishConfig(ctx, db, legacy, legacyBundle, "system", "legacy release")
	if err != nil {
		_ = db.Close()
		t.Fatalf("publishConfig returned error: %v", err)
	}
	_ = db.Close()

	state, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	assertManagedScrapeJobsMigrated(t, state.Config.VictoriaMetrics.Jobs)
	if state.ActiveRevisionID == legacyRevision.ID {
		t.Fatalf("expected managed scrape migration to publish a new active revision, still %d", state.ActiveRevisionID)
	}
	activeRevision, _, err := store.ActiveBundle(ctx)
	if err != nil {
		t.Fatalf("ActiveBundle returned error: %v", err)
	}
	for _, expected := range []string{"job_name: spring-boot-microservices", "role: pod", `regex: "8080"`} {
		if !strings.Contains(activeRevision.VMAgentYAML, expected) {
			t.Fatalf("expected migrated active vmagent config to contain %q:\n%s", expected, activeRevision.VMAgentYAML)
		}
	}

	db, err = store.open()
	if err != nil {
		t.Fatalf("reopen returned error: %v", err)
	}
	defer db.Close()
	var raw string
	if err := db.QueryRowContext(ctx, `SELECT config_json FROM monitoring_configs WHERE id = 1`).Scan(&raw); err != nil {
		t.Fatalf("query config_json returned error: %v", err)
	}
	var persisted Config
	if err := json.Unmarshal([]byte(raw), &persisted); err != nil {
		t.Fatalf("unmarshal persisted config returned error: %v", err)
	}
	assertManagedScrapeJobsMigrated(t, persisted.VictoriaMetrics.Jobs)
}

func assertManagedScrapeJobsMigrated(t *testing.T, jobs []ScrapeJob) {
	t.Helper()
	foundAlertForwarder := false
	foundMicroservice := false
	for _, job := range jobs {
		if job.ID == "alert-forwarder" {
			foundAlertForwarder = true
			if !job.HonorLabels {
				t.Fatal("expected alert-forwarder scrape job to preserve probe labels")
			}
		}
		if isLegacyStaticRedisExporterJob(job) {
			t.Fatal("expected legacy static redis-exporter job to be removed")
		}
		if job.ID == "spring-boot-microservices" {
			foundMicroservice = true
			if job.Type != "kubernetes_pods" || job.AppPattern != `^jt-.*` || job.PortNumber != 8080 || job.PortName != "" {
				t.Fatalf("expected legacy microservice job to migrate, got %#v", job)
			}
			if len(job.Namespaces) != 1 || job.Namespaces[0] != "project-jitu-uat" {
				t.Fatalf("expected microservice namespace to be preserved, got %#v", job.Namespaces)
			}
			if _, exists := job.LabelMappings["app"]; exists {
				t.Fatalf("expected stale app.kubernetes.io/name mapping to be removed: %#v", job.LabelMappings)
			}
			if job.ExtraLabels["workload_type"] != "microservice" || job.ExtraLabels["category"] != "microservice" {
				t.Fatalf("expected migrated microservice classification labels: %#v", job.ExtraLabels)
			}
		}
	}
	if !foundAlertForwarder {
		t.Fatal("expected alert-forwarder scrape job to be added")
	}
	if !foundMicroservice {
		t.Fatal("expected spring-boot-microservices scrape job")
	}
}
