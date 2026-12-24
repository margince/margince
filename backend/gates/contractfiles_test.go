// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

import (
	"go/ast"
	"go/parser"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	// contractDir is the generated contract, relative to the module root.
	contractDir = "internal/contracts"
	// contractImportPath imports the server package; the tag packages sit below it.
	contractImportPath = "github.com/margince/margince/backend/internal/contracts"
)

// contractGenFiles lists the files split-contract writes: the server in
// contractDir and one api_gen.go per tag package beside it. A gate that reads
// the generated contract reads them all, because a model lives in its tag's.
func contractGenFiles(t *testing.T) []string {
	t.Helper()
	files := []string{filepath.Join(contractDir, "api_gen.go")}
	for _, dir := range contractSubpackages(t) {
		path := filepath.Join(dir, "api_gen.go")
		if _, err := gatekit.ReadFile(path); err == nil {
			files = append(files, path)
		}
	}
	if len(files) < 3 {
		t.Fatalf("found %d generated contract files under %s, want the server, common and the tag packages", len(files), contractDir)
	}
	return files
}

// contractGoFiles lists every hand-written and generated Go file of the
// contract packages, tests left out.
func contractGoFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, dir := range append([]string{contractDir}, contractSubpackages(t)...) {
		files = append(files, packageGoFiles(t, dir)...)
	}
	return files
}

// goFilesIn lists the Go files of pkgDir, tests left out; for contractDir it
// lists every contract package's, because the split put the models in those.
func goFilesIn(t *testing.T, pkgDir string) []string {
	t.Helper()
	if filepath.Clean(pkgDir) == contractDir {
		return contractGoFiles(t)
	}
	return packageGoFiles(t, pkgDir)
}

func packageGoFiles(t *testing.T, pkgDir string) []string {
	t.Helper()
	entries, err := gatekit.ReadDir(pkgDir)
	if err != nil {
		t.Fatalf("reading %s: %v", pkgDir, err)
	}
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			files = append(files, filepath.Join(pkgDir, name))
		}
	}
	return files
}

// isContractPackage reports an import path of the generated contract.
func isContractPackage(path string) bool {
	return path == contractImportPath || strings.HasPrefix(path, contractImportPath+"/")
}

// contractQualifiers answers the names a file reaches the contract packages
// under, and whether it dot-imports one of them.
func contractQualifiers(file *ast.File) (map[string]bool, bool) {
	qualifiers, dotImported := map[string]bool{}, false
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || !isContractPackage(path) {
			continue
		}
		qualifier, dot := gatekit.ImportedAs(file, path)
		dotImported = dotImported || dot
		if qualifier != "" {
			qualifiers[qualifier] = true
		}
	}
	return qualifiers, dotImported
}

// parsedContract parses every generated contract file with mode.
func parsedContract(t *testing.T, mode parser.Mode) []*ast.File {
	t.Helper()
	var files []*ast.File
	for _, path := range contractGenFiles(t) {
		file, err := gatekit.ParseFile(path, mode)
		if err != nil {
			t.Fatalf("parsing %s: %v", path, err)
		}
		files = append(files, file)
	}
	return files
}

// generatedContractFile joins the declarations of every contractGenFiles file.
// A gate that walks one file's declarations then walks the whole contract.
func generatedContractFile(t *testing.T, mode parser.Mode) *ast.File {
	t.Helper()
	files := parsedContract(t, mode)
	merged := &ast.File{Name: files[0].Name}
	for _, file := range files {
		merged.Decls = append(merged.Decls, file.Decls...)
		merged.Comments = append(merged.Comments, file.Comments...)
	}
	return merged
}

// parsedSource parses path, or the whole generated contract when path is
// contractDir, for a helper that reads both the contract and other files.
func parsedSource(t *testing.T, path string, mode parser.Mode) *ast.File {
	t.Helper()
	if filepath.Clean(path) == contractDir {
		return generatedContractFile(t, mode)
	}
	file, err := gatekit.ParseFile(filepath.Clean(path), mode)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return file
}

// contractText is the text of every generated contract file, one after another.
func contractText(t *testing.T) string {
	t.Helper()
	var text strings.Builder
	for _, path := range contractGenFiles(t) {
		body, err := gatekit.ReadText(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		text.WriteString(body)
		text.WriteString("\n")
	}
	return text.String()
}

func contractSubpackages(t *testing.T) []string {
	t.Helper()
	entries, err := gatekit.ReadDir(contractDir)
	if err != nil {
		t.Fatalf("reading %s: %v", contractDir, err)
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			dirs = append(dirs, filepath.Join(contractDir, entry.Name()))
		}
	}
	return dirs
}

// contractTypeHomes maps each generated contract type to the package folder
// that declares it, read once from every contract package.
var contractTypeHomes = sync.OnceValues(func() (map[string]string, error) {
	homes := map[string]string{}
	dirs, err := gatekit.ReadDir(contractDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range dirs {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(contractDir, entry.Name())
		file, err := gatekit.ParseFile(filepath.Join(dir, "api_gen.go"), parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range gen.Specs {
					if typeSpec, ok := spec.(*ast.TypeSpec); ok {
						homes[typeSpec.Name.Name] = dir
					}
				}
			}
		}
	}
	return homes, nil
})

// goTypeKey names a Go type as the vocabulary census keys it. A type a binding
// places in contractDir is looked up in the package the split gave it.
func goTypeKey(pkgDir, typeName string) string {
	if filepath.Clean(pkgDir) == contractDir {
		if homes, err := contractTypeHomes(); err == nil && homes[typeName] != "" {
			return homes[typeName] + "." + typeName
		}
	}
	return pkgDir + "." + typeName
}
