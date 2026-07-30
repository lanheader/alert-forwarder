package monitoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type SyncOptions struct {
	Component   string
	Directory   string
	BaseURL     string
	TokenFile   string
	ReloadURL   string
	Interval    time.Duration
	Once        bool
	HTTPClient  *http.Client
	VMAgentTool string
	VMAlertTool string
	Amtool      string
}

func RunConfigSync(ctx context.Context, options SyncOptions) error {
	options.Component = strings.ToLower(strings.TrimSpace(options.Component))
	options.Directory = strings.TrimSpace(options.Directory)
	options.BaseURL = strings.TrimSuffix(strings.TrimSpace(options.BaseURL), "/")
	if options.Component != "vmagent" && options.Component != "vmalert" && options.Component != "alertmanager" && options.Component != "loki" {
		return fmt.Errorf("sync component must be vmagent, vmalert, alertmanager or loki")
	}
	if options.Directory == "" || options.BaseURL == "" || strings.TrimSpace(options.TokenFile) == "" {
		return fmt.Errorf("sync directory, url and token file are required")
	}
	if options.Interval <= 0 {
		options.Interval = 30 * time.Second
	}
	if options.HTTPClient == nil {
		options.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}

	syncOnce := func() error {
		changed, err := syncConfigOnce(ctx, options)
		if err != nil {
			return err
		}
		if changed {
			_, _ = fmt.Fprintf(os.Stdout, "monitoring config synchronized: component=%s\n", options.Component)
		}
		return nil
	}
	if options.Once {
		return syncOnce()
	}
	if err := syncOnce(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "monitoring config initial sync failed, will retry: component=%s error=%v\n", options.Component, err)
	}

	ticker := time.NewTicker(options.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := syncOnce(); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "monitoring config sync failed: component=%s error=%v\n", options.Component, err)
			}
		}
	}
}

func syncConfigOnce(ctx context.Context, options SyncOptions) (bool, error) {
	tokenRaw, err := os.ReadFile(options.TokenFile)
	if err != nil {
		return false, fmt.Errorf("read sync token: %w", err)
	}
	token := strings.TrimSpace(string(tokenRaw))
	if token == "" {
		return false, fmt.Errorf("sync token is empty")
	}

	endpoint := options.BaseURL + "/api/config/v1/bundle/" + options.Component
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := options.HTTPClient.Do(request)
	if err != nil {
		return false, fmt.Errorf("download monitoring config: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return false, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return false, fmt.Errorf("download monitoring config returned %d: %s", response.StatusCode, strings.TrimSpace(string(raw)))
	}
	var bundle SyncBundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return false, fmt.Errorf("decode monitoring config bundle: %w", err)
	}
	if bundle.Checksum == "" || len(bundle.Files) == 0 {
		return false, fmt.Errorf("monitoring config bundle is incomplete")
	}
	if checksumFiles(bundle.Files) != bundle.Checksum {
		return false, fmt.Errorf("monitoring config bundle checksum mismatch")
	}

	checksumPath := filepath.Join(options.Directory, ".alert-forwarder-checksum")
	if current, err := os.ReadFile(checksumPath); err == nil && strings.TrimSpace(string(current)) == bundle.Checksum {
		return false, nil
	}

	if err := os.MkdirAll(options.Directory, 0o755); err != nil {
		return false, err
	}
	temporaryDirectory, err := os.MkdirTemp(options.Directory, ".alert-forwarder-config-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(temporaryDirectory)
	if err := writeBundleFiles(temporaryDirectory, bundle.Files); err != nil {
		return false, err
	}
	if err := validateBundle(ctx, options, temporaryDirectory); err != nil {
		return false, err
	}

	backups, err := replaceBundleFiles(options.Directory, bundle.Files)
	if err != nil {
		return false, err
	}
	rollback := func() {
		_ = restoreBundleFiles(options.Directory, backups)
	}
	if strings.TrimSpace(options.ReloadURL) != "" {
		if err := triggerReload(ctx, options.HTTPClient, options.ReloadURL); err != nil {
			rollback()
			_ = triggerReload(ctx, options.HTTPClient, options.ReloadURL)
			return false, err
		}
	}
	if err := os.WriteFile(checksumPath, []byte(bundle.Checksum+"\n"), 0o644); err != nil {
		rollback()
		if strings.TrimSpace(options.ReloadURL) != "" {
			_ = triggerReload(ctx, options.HTTPClient, options.ReloadURL)
		}
		return false, err
	}
	return true, nil
}

func validateBundle(ctx context.Context, options SyncOptions, directory string) error {
	switch options.Component {
	case "vmagent":
		tool := firstNonEmpty(options.VMAgentTool, "/usr/local/bin/vmagent")
		if _, err := os.Stat(tool); err != nil {
			if discovered, lookupErr := exec.LookPath("vmagent"); lookupErr == nil {
				tool = discovered
			} else {
				return fmt.Errorf("vmagent is required to validate downloaded configuration")
			}
		}
		return runValidationCommand(ctx, tool, "-promscrape.config="+filepath.Join(directory, "vmagent.yml"), "-promscrape.config.dryRun")
	case "vmalert":
		tool := firstNonEmpty(options.VMAlertTool, "/usr/local/bin/vmalert")
		if _, err := os.Stat(tool); err != nil {
			if discovered, lookupErr := exec.LookPath("vmalert"); lookupErr == nil {
				tool = discovered
			} else {
				return fmt.Errorf("vmalert is required to validate downloaded rules")
			}
		}
		return runValidationCommand(ctx, tool, "-dryRun", "-rule="+filepath.Join(directory, "rules.yml"))
	case "alertmanager":
		amtool := firstNonEmpty(options.Amtool, "/usr/local/bin/amtool")
		if _, err := os.Stat(amtool); err != nil {
			if discovered, lookupErr := exec.LookPath("amtool"); lookupErr == nil {
				amtool = discovered
			} else {
				return fmt.Errorf("amtool is required to validate downloaded configuration")
			}
		}
		return runValidationCommand(ctx, amtool, "check-config", filepath.Join(directory, "alertmanager.yml"))
	case "loki":
		raw, err := os.ReadFile(filepath.Join(directory, "fake", "alert_rules.yaml"))
		if err != nil {
			return err
		}
		var document struct {
			Groups []map[string]any `yaml:"groups"`
		}
		if err := yaml.Unmarshal(raw, &document); err != nil {
			return fmt.Errorf("loki rules validation failed: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("unsupported sync component %q", options.Component)
	}
}

func runValidationCommand(ctx context.Context, command string, args ...string) error {
	cmd := exec.CommandContext(ctx, command, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("configuration validation failed: %s: %w", strings.TrimSpace(string(output)), err)
	}
	return nil
}

func writeBundleFiles(directory string, files map[string]string) error {
	for _, name := range sortedFileNames(files) {
		path, err := safeBundlePath(directory, name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(files[name]), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func replaceBundleFiles(directory string, files map[string]string) (map[string][]byte, error) {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, err
	}
	backups := make(map[string][]byte, len(files))
	for _, name := range sortedFileNames(files) {
		path, err := safeBundlePath(directory, name)
		if err != nil {
			return nil, err
		}
		if current, readErr := os.ReadFile(path); readErr == nil {
			backups[name] = current
		} else if !errors.Is(readErr, os.ErrNotExist) {
			return nil, readErr
		} else {
			backups[name] = nil
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		temporaryFile, err := os.CreateTemp(filepath.Dir(path), ".sync-")
		if err != nil {
			return nil, err
		}
		temporaryName := temporaryFile.Name()
		if _, err := temporaryFile.WriteString(files[name]); err != nil {
			_ = temporaryFile.Close()
			_ = os.Remove(temporaryName)
			return nil, err
		}
		if err := temporaryFile.Chmod(0o644); err != nil {
			_ = temporaryFile.Close()
			_ = os.Remove(temporaryName)
			return nil, err
		}
		if err := temporaryFile.Close(); err != nil {
			_ = os.Remove(temporaryName)
			return nil, err
		}
		if err := os.Rename(temporaryName, path); err != nil {
			_ = os.Remove(temporaryName)
			_ = restoreBundleFiles(directory, backups)
			return nil, err
		}
	}
	return backups, nil
}

func restoreBundleFiles(directory string, backups map[string][]byte) error {
	var joined error
	for _, name := range sortedFileNamesBytes(backups) {
		path, err := safeBundlePath(directory, name)
		if err != nil {
			joined = errors.Join(joined, err)
			continue
		}
		if backups[name] == nil {
			joined = errors.Join(joined, os.Remove(path))
			continue
		}
		joined = errors.Join(joined, os.WriteFile(path, backups[name], 0o644))
	}
	return ignoreNotExist(joined)
}

func triggerReload(ctx context.Context, client *http.Client, reloadURL string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(reloadURL), nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("trigger configuration reload: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		return fmt.Errorf("configuration reload returned %d: %s", response.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func safeBundlePath(directory, name string) (string, error) {
	name = filepath.Clean(strings.TrimSpace(name))
	if name == "." || filepath.IsAbs(name) || strings.HasPrefix(name, ".."+string(filepath.Separator)) || name == ".." {
		return "", fmt.Errorf("unsafe bundle file path %q", name)
	}
	return filepath.Join(directory, name), nil
}

func sortedFileNames(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedFileNamesBytes(values map[string][]byte) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func ignoreNotExist(err error) error {
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
