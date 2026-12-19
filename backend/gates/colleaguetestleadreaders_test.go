// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

import (
	"go/ast"
	"go/token"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// A lead a colleague's website form test made is nobody's work and no report's
// count. Two gates hold that. Every reader of open leads by status leaves the
// flag out, anywhere in the tree. Every reporting function that reads the lead
// table for a population leaves it out too, judged function by function, not
// file by file.
var (
	openLeadStatuses = regexp.MustCompile(`(?is)status\s+IN\s*\(\s*'new'\s*,\s*'contacted'\s*,\s*'engaged'\s*\)`)
	testLeadAware    = regexp.MustCompile(`colleague_test_at|LeadIsColleagueTestSQL`)

	leadTableRead  = regexp.MustCompile(`(?is)\b(?:FROM|JOIN)\s+lead\b`)
	leadPopulation = regexp.MustCompile(`(?is)\b(?:owner_id|created_at|status|routed_at)\b`)
	leadSingleRow  = regexp.MustCompile(`(?is)\bid\s*(?:=\s*\$\d+|=\s*ANY\b)`)
)

var openLeadReadersOutsideWork = gatekit.Waive(map[string]string{
	"internal/modules/privacy/noticedisclosurelead.go": "decides which leads a privacy notice covers; a test lead holds a colleague's own data and is covered like any other",
	"internal/modules/privacy/retentionselectors.go":   "retention selects every open lead by age; a test lead is personal data kept and erased like any other",
})

func TestEveryReaderOfOpenLeadsLeavesAColleagueTestOut(t *testing.T) {
	t.Parallel()
	paths, err := goFilesUnder("internal")
	if err != nil {
		t.Fatalf("walking the product code: %v", err)
	}
	read := 0
	for _, path := range paths {
		raw, err := gatekit.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		if strings.HasSuffix(path, "_gen.go") || !openLeadStatuses.Match(raw) {
			continue
		}
		read++
		if testLeadAware.Match(raw) || openLeadReadersOutsideWork.Waived(t, path) {
			continue
		}
		t.Errorf("%s picks open leads by status and never leaves out a colleague's test lead; add AND colleague_test_at IS NULL or auth.LeadIsColleagueTestSQL", path)
	}
	if read < 5 {
		t.Fatalf("found only %d readers of open leads; the census is short", read)
	}
	openLeadReadersOutsideWork.AssertAllMatched(t)
}

func TestEveryReportingFunctionOverLeadsLeavesAColleagueTestOut(t *testing.T) {
	t.Parallel()
	paths, err := goFilesUnder("internal/compose")
	if err != nil {
		t.Fatalf("walking the reporting code: %v", err)
	}
	packages := map[string]*leadPackage{}
	for _, path := range paths {
		dir := leadFileDir(path)
		if strings.HasSuffix(path, "_gen.go") || (dir != "internal/compose" && dir != "internal/compose/weekly") {
			continue
		}
		file, err := gatekit.ParseFile(path, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", path, err)
		}
		if packages[dir] == nil {
			packages[dir] = &leadPackage{constants: gatekit.PackageStringConstants(t, dir), named: map[string][]ast.Decl{}}
		}
		packages[dir].add(path, file)
	}
	read := 0
	for _, pkg := range packages {
		for _, one := range pkg.decls {
			if !readsALeadPopulation(one.decl, pkg.constants) {
				continue
			}
			read++
			if pkg.leavesOut(one.decl, map[string]bool{}) {
				continue
			}
			t.Errorf("%s: %s reads leads by owner, age or status and never leaves out a colleague's test lead; use countedLeadSQL, leadMetricScope or auth.LeadIsColleagueTestSQL", one.path, leadDeclName(one.decl))
		}
	}
	if read < 15 {
		t.Fatalf("found only %d reporting functions over leads; the census is short", read)
	}
}

// leadPackage holds one package's declarations by name. A function that builds
// its where clause from a shared helper is judged by what the helper holds.
type leadPackage struct {
	constants map[string]string
	named     map[string][]ast.Decl
	decls     []leadDecl
}

type leadDecl struct {
	path string
	decl ast.Decl
}

func (p *leadPackage) add(path string, file *ast.File) {
	for _, decl := range file.Decls {
		p.decls = append(p.decls, leadDecl{path: path, decl: decl})
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			p.named[typed.Name.Name] = append(p.named[typed.Name.Name], decl)
		case *ast.GenDecl:
			for _, spec := range typed.Specs {
				if value, ok := spec.(*ast.ValueSpec); ok {
					for _, name := range value.Names {
						p.named[name.Name] = append(p.named[name.Name], decl)
					}
				}
			}
		}
	}
}

// leavesOut reports whether the declaration names the flag itself or uses a
// declaration of its package that does.
func (p *leadPackage) leavesOut(decl ast.Decl, seen map[string]bool) bool {
	aware := false
	ast.Inspect(decl, func(n ast.Node) bool {
		if aware {
			return false
		}
		switch typed := n.(type) {
		case *ast.BasicLit:
			aware = typed.Kind == token.STRING && testLeadAware.MatchString(typed.Value)
		case *ast.Ident:
			if testLeadAware.MatchString(typed.Name) {
				aware = true
			} else if !seen[typed.Name] {
				seen[typed.Name] = true
				for _, other := range p.named[typed.Name] {
					aware = aware || p.leavesOut(other, seen)
				}
			}
		}
		return !aware
	})
	return aware
}

func readsALeadPopulation(decl ast.Decl, constants map[string]string) bool {
	for _, statement := range gatekit.SQLStatementsWithConstants(decl, constants) {
		if leadTableRead.MatchString(statement) && leadPopulation.MatchString(statement) && !leadSingleRow.MatchString(statement) {
			return true
		}
	}
	return false
}

func leadDeclName(decl ast.Decl) string {
	switch typed := decl.(type) {
	case *ast.FuncDecl:
		return typed.Name.Name
	case *ast.GenDecl:
		for _, spec := range typed.Specs {
			if value, ok := spec.(*ast.ValueSpec); ok && len(value.Names) > 0 {
				return value.Names[0].Name
			}
		}
	}
	return "a declaration"
}

func leadFileDir(path string) string { return path[:strings.LastIndex(path, "/")] }
