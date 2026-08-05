package impl

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreflightBuiltInApplicationsContinuesAfterApplicationFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`))
			return
		}
		if r.Method != http.MethodPatch {
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
			return
		}
		if strings.Contains(r.URL.Path, "/deployments/nginx") {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","message":"nginx deployment rejected","reason":"Invalid","code":422}`))
			return
		}
		if strings.Contains(r.URL.Path, "/statefulsets/loki") {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","message":"loki statefulset rejected","reason":"Invalid","code":422}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client, err := NewKubernetesClient(KubernetesAccess{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	config, _ := ensureBuiltInApplicationsSeeded(DefaultConfig())
	config.Stack.Namespace = "monitoring"
	config.Stack.Common.Environments[0].Namespace = "monitoring"
	config.Stack.Applications = map[string]ApplicationSpec{
		"nginx":     config.Stack.Applications["nginx"],
		"zookeeper": config.Stack.Applications["zookeeper"],
	}

	checks := preflightBuiltInApplications(context.Background(), client, NormalizeConfig(config))
	if len(checks) != 2 {
		t.Fatalf("expected two application checks, got %#v", checks)
	}
	byApplication := make(map[string]ApplicationPreflightCheck, len(checks))
	for _, check := range checks {
		byApplication[check.Application] = check
	}
	nginx := byApplication["nginx"]
	if nginx.Success || !strings.Contains(nginx.Error, "nginx deployment rejected") || nginx.CheckedResource == 0 {
		t.Fatalf("expected nginx preflight failure with resource details, got %#v", nginx)
	}
	zookeeper := byApplication["zookeeper"]
	if !zookeeper.Success || zookeeper.ResourceCount == 0 || zookeeper.CheckedResource != zookeeper.ResourceCount {
		t.Fatalf("expected zookeeper preflight success, got %#v", zookeeper)
	}

	monitoringConfig := NormalizeConfig(config)
	monitoringConfig.Stack.MonitoringComponents = map[string]ApplicationSpec{
		"grafana": monitoringConfig.Stack.MonitoringComponents["grafana"],
		"loki":    monitoringConfig.Stack.MonitoringComponents["loki"],
	}
	checks = preflightMonitoringComponents(context.Background(), client, monitoringConfig)
	if len(checks) != 2 {
		t.Fatalf("expected two monitoring component checks, got %#v", checks)
	}
	byComponent := make(map[string]ApplicationPreflightCheck, len(checks))
	for _, check := range checks {
		byComponent[check.Application] = check
	}
	grafana := byComponent["grafana"]
	if !grafana.Success || grafana.ResourceCount == 0 || grafana.CheckedResource != grafana.ResourceCount {
		t.Fatalf("expected grafana preflight success, got %#v", grafana)
	}
	loki := byComponent["loki"]
	if loki.Success || !strings.Contains(loki.Error, "loki statefulset rejected") || loki.CheckedResource == 0 {
		t.Fatalf("expected loki preflight failure with resource details, got %#v", loki)
	}
}

func TestPublishedVMAgentBundleIncludesStaticTargetUpdates(t *testing.T) {
	ctx := context.Background()
	controller := NewController(filepath.Join(t.TempDir(), "monitoring.db"))
	state, err := controller.State(ctx)
	if err != nil {
		t.Fatalf("State returned error: %v", err)
	}
	initialBundle, err := Render(state.Config)
	if err != nil {
		t.Fatalf("Render initial config: %v", err)
	}
	if _, err := controller.Publish(ctx, state.Config, "tester", "initial"); err != nil {
		t.Fatalf("Publish initial config: %v", err)
	}

	state.Config.VictoriaMetrics.Jobs[0].StaticTargets = []string{"vmagent-new:8429"}
	state.Config.VictoriaMetrics.Jobs[0].ExtraLabels = map[string]string{"environment": "production"}
	updatedBundle, err := Render(state.Config)
	if err != nil {
		t.Fatalf("Render updated config: %v", err)
	}
	if initialBundle.VMAgentYAML == updatedBundle.VMAgentYAML {
		t.Fatalf("static target changes must rewrite vmagent.yml")
	}
	if initialBundle.Checksum == updatedBundle.Checksum {
		t.Fatalf("full revision checksum should include HTTP SD target changes")
	}
	if _, err := controller.Publish(ctx, state.Config, "tester", "update static target"); err != nil {
		t.Fatalf("Publish updated config: %v", err)
	}

	bundle, err := controller.SyncBundle(ctx, "vmagent", state.Config.SyncToken)
	if err != nil {
		t.Fatalf("SyncBundle returned error: %v", err)
	}
	if !strings.Contains(bundle.Files["vmagent.yml"], "vmagent-new:8429") {
		t.Fatalf("updated target missing from vmagent bundle: %#v", bundle.Files)
	}
	if !strings.Contains(bundle.Files["vmagent.yml"], "environment: production") {
		t.Fatalf("updated labels missing from vmagent bundle: %#v", bundle.Files)
	}
	if _, err := controller.SyncBundle(ctx, "vmagent", "wrong-token"); !errors.Is(err, ErrInvalidSyncToken) {
		t.Fatalf("expected invalid token error, got %v", err)
	}
}

func TestActivateMakesConfigurationAvailableWithoutDeployment(t *testing.T) {
	ctx := context.Background()
	controller := NewController(filepath.Join(t.TempDir(), "monitoring.db"))
	state, err := controller.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	state.Config.VictoriaMetrics.Jobs[0].StaticTargets = []string{"saved-target:8428"}
	revision, err := controller.Activate(ctx, state.Config, "tester", "更新采集任务")
	if err != nil {
		t.Fatal(err)
	}
	if revision.ID <= 0 {
		t.Fatal("expected an internal audit revision")
	}
	bundle, err := controller.SyncBundle(ctx, "vmagent", state.Config.SyncToken)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bundle.Files["vmagent.yml"], "saved-target:8428") {
		t.Fatalf("activated target missing from sync bundle: %s", bundle.Files["vmagent.yml"])
	}
}

func TestSanitizeConfigForInstallPersistenceClearsBuiltInApplicationEnabled(t *testing.T) {
	config := DefaultConfig()
	config.Stack.Applications = seededApplicationCatalog()
	app := config.Stack.Applications["apollo"]
	app.Enabled = true
	config.Stack.Applications["apollo"] = app

	sanitized := sanitizeConfigForInstallPersistence(config, InstallSelection{Applications: []string{"apollo"}})
	if sanitized.Stack.Applications["apollo"].Enabled {
		t.Fatal("expected built-in application enabled flag to be cleared before persistence")
	}
}

func TestInstallRejectsEmptySelection(t *testing.T) {
	controller := NewController(filepath.Join(t.TempDir(), "monitoring.db"))
	_, _, _, err := controller.Install(context.Background(), DefaultConfig(), KubernetesAccess{}, "tester", InstallSelection{})
	if !errors.Is(err, ErrInstallSelectionRequired) || !strings.Contains(err.Error(), "请选择要安装或更新的应用") {
		t.Fatalf("expected empty selection error, got %v", err)
	}
}

func TestResolveInstallSelectionInfersOnlyNewlyEnabledRedis(t *testing.T) {
	ctx := context.Background()
	controller := NewController(filepath.Join(t.TempDir(), "monitoring.db"))
	state, err := controller.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	current := state.Config
	apollo := current.Stack.Applications["apollo"]
	apollo.Enabled = true
	apollo.Values["db_password"] = "test-password"
	current.Stack.Applications["apollo"] = apollo
	if _, err := controller.SaveDraft(ctx, current, "tester"); err != nil {
		t.Fatal(err)
	}

	incoming := NormalizeConfig(current)
	redis := incoming.Stack.Applications["redis"]
	redis.Enabled = true
	incoming.Stack.Applications["redis"] = redis
	selection, err := controller.resolveInstallSelection(ctx, incoming, InstallSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if len(selection.Modules) != 0 || len(selection.Applications) != 1 || selection.Applications[0] != "redis" {
		t.Fatalf("expected only Redis to be inferred, got %#v", selection)
	}
}
