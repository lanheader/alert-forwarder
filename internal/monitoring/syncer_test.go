package monitoring

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunConfigSyncWritesValidatedBundleAndReloads(t *testing.T) {
	files := map[string]string{"alertmanager.yml": "route:\n  receiver: sink\nreceivers:\n  - name: sink\n"}
	bundle := SyncBundle{Version: 3, Files: files, Checksum: checksumFiles(files)}
	var reloadCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/config/v1/bundle/alertmanager":
			if r.Header.Get("Authorization") != "Bearer test-token" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(bundle)
		case "/-/reload":
			reloadCount.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	tokenPath := filepath.Join(root, "token")
	if err := os.WriteFile(tokenPath, []byte("test-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	validatorPath := filepath.Join(root, "amtool")
	if err := os.WriteFile(validatorPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	targetDirectory := filepath.Join(root, "config")

	if err := RunConfigSync(context.Background(), SyncOptions{
		Component: "alertmanager", Directory: targetDirectory, BaseURL: server.URL,
		TokenFile: tokenPath, ReloadURL: server.URL + "/-/reload", Once: true,
		Interval: time.Second, Amtool: validatorPath,
	}); err != nil {
		t.Fatalf("RunConfigSync returned error: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(targetDirectory, "alertmanager.yml"))
	if err != nil {
		t.Fatalf("read synchronized config: %v", err)
	}
	if string(raw) != files["alertmanager.yml"] {
		t.Fatalf("unexpected synchronized config: %s", raw)
	}
	if reloadCount.Load() != 1 {
		t.Fatalf("expected one reload request, got %d", reloadCount.Load())
	}
}

func TestSafeBundlePathRejectsTraversal(t *testing.T) {
	if _, err := safeBundlePath(t.TempDir(), "../secret"); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
}

func TestValidateBundleUsesVictoriaMetricsNativeValidators(t *testing.T) {
	tests := []struct {
		name      string
		component string
		file      string
		content   string
		wantArgs  []string
	}{
		{
			name:      "vmagent config",
			component: "vmagent",
			file:      "vmagent.yml",
			content:   "global:\n  scrape_interval: 30s\nscrape_configs: []\n",
			wantArgs:  []string{"-promscrape.config=CONFIG_FILE", "-promscrape.config.dryRun"},
		},
		{
			name:      "vmalert rules",
			component: "vmalert",
			file:      "rules.yml",
			content:   "groups: []\n",
			wantArgs:  []string{"-dryRun", "-rule=CONFIG_FILE"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			configPath := filepath.Join(directory, test.file)
			if err := os.WriteFile(configPath, []byte(test.content), 0o644); err != nil {
				t.Fatal(err)
			}
			argsPath := filepath.Join(directory, "args")
			validatorPath := filepath.Join(directory, "validator")
			script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsPath + "\n"
			if err := os.WriteFile(validatorPath, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			options := SyncOptions{Component: test.component}
			if test.component == "vmagent" {
				options.VMAgentTool = validatorPath
			} else {
				options.VMAlertTool = validatorPath
			}
			if err := validateBundle(context.Background(), options, directory); err != nil {
				t.Fatalf("validateBundle returned error: %v", err)
			}
			raw, err := os.ReadFile(argsPath)
			if err != nil {
				t.Fatal(err)
			}
			got := string(raw)
			for _, argument := range test.wantArgs {
				argument = strings.ReplaceAll(argument, "CONFIG_FILE", configPath)
				if !strings.Contains(got, argument+"\n") {
					t.Fatalf("expected argument %q, got %q", argument, got)
				}
			}
		})
	}
}

func TestRunConfigSyncWritesLokiRulesWithoutReloadEndpoint(t *testing.T) {
	files := map[string]string{"fake/alert_rules.yaml": "groups: []\n"}
	bundle := SyncBundle{Version: 6, Files: files, Checksum: checksumFiles(files)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/config/v1/bundle/loki" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(bundle)
	}))
	defer server.Close()

	root := t.TempDir()
	tokenPath := filepath.Join(root, "token")
	if err := os.WriteFile(tokenPath, []byte("test-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	targetDirectory := filepath.Join(root, "rules")
	if err := RunConfigSync(context.Background(), SyncOptions{
		Component: "loki", Directory: targetDirectory, BaseURL: server.URL,
		TokenFile: tokenPath, Once: true, Interval: time.Second,
	}); err != nil {
		t.Fatalf("RunConfigSync returned error: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(targetDirectory, "fake", "alert_rules.yaml")); err != nil || string(raw) != files["fake/alert_rules.yaml"] {
		t.Fatalf("unexpected synchronized Loki rules: %q, error: %v", raw, err)
	}
}

func TestRunConfigSyncRetriesInitialDownloadFailure(t *testing.T) {
	files := map[string]string{"alertmanager.yml": "route:\n  receiver: sink\nreceivers:\n  - name: sink\n"}
	bundle := SyncBundle{Version: 4, Files: files, Checksum: checksumFiles(files)}
	var downloadCount atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/config/v1/bundle/alertmanager":
			if downloadCount.Add(1) == 1 {
				http.Error(w, "temporary failure", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(bundle)
		case "/-/reload":
			w.WriteHeader(http.StatusOK)
			cancel()
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	tokenPath := filepath.Join(root, "token")
	if err := os.WriteFile(tokenPath, []byte("test-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	validatorPath := filepath.Join(root, "amtool")
	if err := os.WriteFile(validatorPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := RunConfigSync(ctx, SyncOptions{
		Component: "alertmanager", Directory: filepath.Join(root, "config"), BaseURL: server.URL,
		TokenFile: tokenPath, ReloadURL: server.URL + "/-/reload", Interval: 10 * time.Millisecond,
		Amtool: validatorPath,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation after successful retry, got %v", err)
	}
	if downloadCount.Load() < 2 {
		t.Fatalf("expected initial failure to be retried, got %d download attempts", downloadCount.Load())
	}
}

func TestRunConfigSyncDoesNotRequireWritableParentDirectory(t *testing.T) {
	files := map[string]string{"alertmanager.yml": "route:\n  receiver: sink\nreceivers:\n  - name: sink\n"}
	bundle := SyncBundle{Version: 5, Files: files, Checksum: checksumFiles(files)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(bundle)
	}))
	defer server.Close()

	root := t.TempDir()
	targetDirectory := filepath.Join(root, "mounted-config")
	if err := os.Mkdir(targetDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	tokenPath := filepath.Join(targetDirectory, "token")
	if err := os.WriteFile(tokenPath, []byte("test-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	validatorPath := filepath.Join(targetDirectory, "amtool")
	if err := os.WriteFile(validatorPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })

	if err := RunConfigSync(context.Background(), SyncOptions{
		Component: "alertmanager", Directory: targetDirectory, BaseURL: server.URL,
		TokenFile: tokenPath, Once: true, Interval: time.Second, Amtool: validatorPath,
	}); err != nil {
		t.Fatalf("RunConfigSync returned error with read-only parent: %v", err)
	}
}
