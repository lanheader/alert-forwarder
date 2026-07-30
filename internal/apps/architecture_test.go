package apps_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestServiceLayersDoNotImportControllers(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve architecture test path")
	}
	appsRoot := filepath.Dir(filename)

	err := filepath.Walk(appsRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !isServiceLayerFile(appsRoot, path) {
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
			if strings.Contains(importPath, "/controller") || strings.Contains(importPath, "/apps/console") {
				t.Errorf("service layer %s must not import controller layer %s", relativePath(appsRoot, path), importPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan app architecture: %v", err)
	}
}

func isServiceLayerFile(appsRoot, path string) bool {
	relative := relativePath(appsRoot, path)
	parts := strings.Split(filepath.ToSlash(relative), "/")
	for _, part := range parts[:len(parts)-1] {
		if part == "service" {
			return true
		}
	}
	return strings.HasPrefix(filepath.Base(path), "service")
}

func relativePath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(relative)
}
