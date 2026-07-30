package apps_test

import (
	"bufio"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

var appNames = []string{"forwarding", "console", "monitoring", "inspection"}

const maxProductionFileLines = 1300

func TestAppsUseRootAPIImplLayout(t *testing.T) {
	appsRoot := resolveAppsRoot(t)
	for _, appName := range appNames {
		for _, layer := range []string{"api", "impl"} {
			path := filepath.Join(appsRoot, appName, layer)
			entries, err := os.ReadDir(path)
			if err != nil {
				t.Errorf("%s app must contain %s/: %v", appName, layer, err)
				continue
			}
			if !containsGoFile(entries) {
				t.Errorf("%s/%s must contain Go implementation files", appName, layer)
			}
		}

		for _, legacy := range []string{"controller", "service", "model", "repository", "view", "renderer"} {
			if _, err := os.Stat(filepath.Join(appsRoot, appName, legacy)); err == nil {
				t.Errorf("%s app still contains legacy top-level layer %s/", appName, legacy)
			}
		}
	}
}

func TestAppDependenciesFollowContractDirection(t *testing.T) {
	appsRoot := resolveAppsRoot(t)
	err := filepath.Walk(appsRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		appName, layer, ok := appLayer(appsRoot, path)
		if !ok {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, item := range file.Imports {
			importPath, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				return err
			}
			ownApp := "/internal/apps/" + appName + "/"
			switch layer {
			case "api":
				if strings.Contains(importPath, ownApp+"impl") {
					t.Errorf("api layer %s must depend on the %s root contract, not impl: %s", relativePath(appsRoot, path), appName, importPath)
				}
			case "impl":
				if strings.Contains(importPath, ownApp+"api") {
					t.Errorf("impl layer %s must not import api: %s", relativePath(appsRoot, path), importPath)
				}
			case "root":
				if strings.Contains(importPath, ownApp+"api") || strings.Contains(importPath, ownApp+"impl") {
					t.Errorf("app root %s must not import its api or impl: %s", relativePath(appsRoot, path), importPath)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan app architecture: %v", err)
	}
}

func TestAppProductionFilesStayWithinLineBudget(t *testing.T) {
	appsRoot := resolveAppsRoot(t)
	err := filepath.Walk(appsRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}

		lineCount := 0
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			lineCount++
		}
		scanErr := scanner.Err()
		closeErr := file.Close()
		if scanErr != nil {
			return scanErr
		}
		if closeErr != nil {
			return closeErr
		}
		if lineCount > maxProductionFileLines {
			t.Errorf("%s has %d lines; split it by responsibility within the same app package (limit %d)", relativePath(appsRoot, path), lineCount, maxProductionFileLines)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan app file sizes: %v", err)
	}
}

func resolveAppsRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve architecture test path")
	}
	return filepath.Dir(filename)
}

func containsGoFile(entries []os.DirEntry) bool {
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
			return true
		}
	}
	return false
}

func appLayer(root, path string) (string, string, bool) {
	parts := strings.Split(relativePath(root, path), "/")
	if len(parts) < 2 || !contains(appNames, parts[0]) {
		return "", "", false
	}
	if len(parts) >= 3 && (parts[1] == "api" || parts[1] == "impl") {
		return parts[0], parts[1], true
	}
	return parts[0], "root", true
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func relativePath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(relative)
}
