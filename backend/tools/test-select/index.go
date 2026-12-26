// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// indexTypes type-checks the module with its tests and the integration tag,
// and fills the map's names, links, embedded files and packages.
func indexTypes(backend, modPath string, m *testMap, intern func(string) int) error {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedEmbedFiles | packages.NeedImports |
			packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Tests:      true,
		BuildFlags: []string{"-tags=integration"},
		Dir:        backend,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return err
	}
	if n := packages.PrintErrors(pkgs); n > 0 {
		return fmt.Errorf("the module has %d load or type errors; a map of a broken tree would miss names", n)
	}
	dirOf := func(pkgPath string) (string, bool) {
		if pkgPath == modPath {
			return ".", true
		}
		dir, ok := strings.CutPrefix(pkgPath, modPath+"/")
		return dir, ok
	}
	refs := map[string]map[int]bool{}
	imports := map[string]map[string]bool{}
	testDirs := map[string]bool{}
	m.Embeds = map[string]embed{}
	packageDirs := map[string]bool{}
	seenFiles := map[string]bool{}
	for _, p := range pkgs {
		dir, ok := dirOf(strings.TrimSuffix(p.PkgPath, "_test"))
		if !ok {
			continue
		}
		packageDirs[dir] = true
		addImports(imports, dir, p, dirOf)
		if strings.HasSuffix(p.ID, ".test]") {
			testDirs[dir] = true
		}
		for _, file := range p.Syntax {
			name := p.Fset.Position(file.Pos()).Filename
			if strings.HasSuffix(name, "_test.go") || seenFiles[name] {
				continue
			}
			seenFiles[name] = true
			addRefs(refs, dir, file, p.TypesInfo, dirOf, intern)
			if err := addEmbeds(m.Embeds, backend, dir, filepath.Dir(name), file); err != nil {
				return err
			}
		}
	}
	m.Refs = map[string][]int{}
	for object, funcs := range refs {
		m.Refs[object] = slices.Sorted(maps.Keys(funcs))
	}
	m.Links = map[string][]string{}
	for dir := range testDirs {
		m.Links[dir] = linkedFrom(dir, imports)
	}
	m.Packages = slices.Sorted(maps.Keys(packageDirs))
	return nil
}

// addImports records the module packages one package imports, by directory. A
// test variant adds its test files' imports to its package's.
func addImports(imports map[string]map[string]bool, dir string, p *packages.Package, dirOf func(string) (string, bool)) {
	if imports[dir] == nil {
		imports[dir] = map[string]bool{}
	}
	for _, imp := range p.Imports {
		if linked, ok := dirOf(strings.TrimSuffix(imp.PkgPath, "_test")); ok && linked != dir {
			imports[dir][linked] = true
		}
	}
}

// linkedFrom follows the imports of dir to the module packages its test
// binary links.
func linkedFrom(dir string, imports map[string]map[string]bool) []string {
	seen := map[string]bool{dir: true}
	queue := []string{dir}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for imp := range imports[next] {
			if !seen[imp] {
				seen[imp] = true
				queue = append(queue, imp)
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// addRefs records, for each package-level type, constant and variable of the
// module, the functions of one file whose bodies name it. A field, method or
// local carries its change in the type or function that holds it.
func addRefs(refs map[string]map[int]bool, dir string, file *ast.File, info *types.Info, dirOf func(string) (string, bool), intern func(string) int) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		caller := intern(funcKey(dir, fn))
		ast.Inspect(fn, func(n ast.Node) bool {
			ident, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			obj := info.Uses[ident]
			if obj == nil || obj.Pkg() == nil || obj.Parent() != obj.Pkg().Scope() {
				return true
			}
			switch obj.(type) {
			case *types.TypeName, *types.Const, *types.Var:
			default:
				return true
			}
			if objDir, ok := dirOf(obj.Pkg().Path()); ok {
				key := objDir + "." + obj.Name()
				if refs[key] == nil {
					refs[key] = map[int]bool{}
				}
				refs[key][caller] = true
			}
			return true
		})
	}
}

// addEmbeds records each file a `//go:embed` line of one file takes in, keyed
// by its path relative to backend/, with the variable it fills.
func addEmbeds(embeds map[string]embed, backend, dir, fileDir string, file *ast.File) error {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			doc := value.Doc
			if doc == nil {
				doc = gen.Doc
			}
			if err := addEmbed(embeds, backend, dir, fileDir, value, doc); err != nil {
				return err
			}
		}
	}
	return nil
}

func addEmbed(embeds map[string]embed, backend, dir, fileDir string, value *ast.ValueSpec, doc *ast.CommentGroup) error {
	for _, pattern := range embedPatterns(doc) {
		files, err := embeddedFiles(fileDir, pattern)
		if err != nil {
			return err
		}
		for _, f := range files {
			rel, err := filepath.Rel(backend, f)
			if err != nil {
				return err
			}
			e := embeds[filepath.ToSlash(rel)]
			e.Pkg = dir
			for _, ident := range value.Names {
				e.Vars = append(e.Vars, dir+"."+ident.Name)
			}
			embeds[filepath.ToSlash(rel)] = e
		}
	}
	return nil
}

func embedPatterns(doc *ast.CommentGroup) []string {
	if doc == nil {
		return nil
	}
	var patterns []string
	for _, c := range doc.List {
		if rest, ok := strings.CutPrefix(c.Text, "//go:embed "); ok {
			for pattern := range strings.FieldsSeq(rest) {
				patterns = append(patterns, strings.TrimPrefix(pattern, "all:"))
			}
		}
	}
	return patterns
}

// embeddedFiles expands one pattern the way `go:embed` does: a match that is a
// directory takes in every file below it.
func embeddedFiles(dir, pattern string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern)))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, match := range matches {
		err := filepath.WalkDir(match, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files = append(files, p)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
