// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind shape H2

package gates

import (
	"go/ast"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

func contractGoFiles(t *testing.T) []string {
	t.Helper()
	var paths []string
	err := gatekit.WalkDir(contractsPkgDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// Event payloads live beside the HTTP contract but have a separate schema.
func contractModelFiles(t *testing.T) []string {
	t.Helper()
	var paths []string
	for _, path := range contractGoFiles(t) {
		if filepath.Base(path) == "api_gen.go" {
			paths = append(paths, path)
		}
	}
	if !slices.Contains(paths, generatedContract) || !slices.Contains(paths, contractsPkgDir+"/common/api_gen.go") || len(paths) < 3 {
		t.Fatalf("expected the server, shared types and a feature package, found %v", paths)
	}
	return paths
}

func contractModels(t *testing.T) *ast.File {
	t.Helper()
	models := ast.File{Name: ast.NewIdent("models")}
	for _, path := range contractModelFiles(t) {
		file, err := gatekit.ParseFile(path, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", path, err)
		}
		models.Decls = append(models.Decls, file.Decls...)
	}
	return &models
}

func contractModelSource(t *testing.T) string {
	t.Helper()
	var src strings.Builder
	for _, path := range contractModelFiles(t) {
		text, err := gatekit.ReadText(path)
		if err != nil {
			t.Fatal(err)
		}
		src.WriteString(text)
	}
	return src.String()
}

func TestGeneratedResponsesKeepSharedModelsBelowBothConsumers(t *testing.T) {
	t.Parallel()
	contractModelFiles(t)
	for _, path := range contractGoFiles(t) {
		file, err := gatekit.ParseFile(path, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			name := strings.Trim(imp.Path.Value, `"`)
			if name == contractsImportPath || strings.HasPrefix(name, contractsImportPath+"/") && name != contractsImportPath+"/common" {
				t.Errorf("%s imports %s, which couples response packages through the server", path, name)
			}
		}
	}
}
