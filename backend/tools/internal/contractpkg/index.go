// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package contractpkg answers which generated contract package declares a
// name. split-contract decides where a model lives, so a tool that writes Go
// spelling a contract name asks here instead of assuming a package.
package contractpkg

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

const (
	// RootImport is the package that keeps the chi server.
	RootImport = "github.com/margince/margince/backend/internal/contracts"
	// RootName is the root package's name.
	RootName = "crmcontracts"
)

// Package is one contract package: its name and import path.
type Package struct {
	Name string
	Path string
}

// Index maps each top-level name of a contract subpackage to its package.
type Index struct {
	names    map[string]Package
	declared map[string]string
}

// Read indexes the subpackages of the contracts directory dir.
func Read(dir string) (*Index, error) {
	idx := &Index{names: map[string]Package{}, declared: map[string]string{RootImport: RootName}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if err := idx.readPackage(filepath.Join(dir, entry.Name()), RootImport+"/"+entry.Name()); err != nil {
			return nil, err
		}
	}
	if len(idx.names) == 0 {
		return nil, fmt.Errorf("%s holds no contract subpackage", dir)
	}
	return idx, nil
}

// Lookup answers the package that declares name, false for a name only the
// root declares.
func (idx *Index) Lookup(name string) (Package, bool) {
	pkg, ok := idx.names[name]
	return pkg, ok
}

// NameOf answers the name a contract package declares, which an import
// without a name reaches it under.
func (idx *Index) NameOf(importPath string) (string, bool) {
	name, ok := idx.declared[importPath]
	return name, ok
}

// PathOf answers the import path of the contract package that declares name.
func (idx *Index) PathOf(name string) (string, bool) {
	for path, declared := range idx.declared {
		if declared == name {
			return path, true
		}
	}
	return "", false
}

func (idx *Index) readPackage(dir, importPath string) error {
	set := token.NewFileSet()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return err
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(set, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		pkg := Package{Name: file.Name.Name, Path: importPath}
		idx.declared[importPath] = pkg.Name
		for _, name := range topLevelNames(file) {
			if other, clash := idx.names[name]; clash && other != pkg {
				return fmt.Errorf("%s is declared in both %s and %s", name, other.Path, pkg.Path)
			}
			idx.names[name] = pkg
		}
	}
	return nil
}

func topLevelNames(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, s.Name.Name)
				case *ast.ValueSpec:
					for _, id := range s.Names {
						names = append(names, id.Name)
					}
				}
			}
		case *ast.FuncDecl:
			if d.Recv == nil {
				names = append(names, d.Name.Name)
			}
		}
	}
	return names
}
