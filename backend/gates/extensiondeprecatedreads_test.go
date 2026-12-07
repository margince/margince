// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// No unit in this tree calls a system read marked Deprecated. Such a read takes
// no actAs and answers as the system actor, so no grant, row scope or field
// mask narrows it. The reads stay on the published surface, which only grows
// (pkg-freeze); this keeps them unused here. The list comes from the
// Deprecated notes in systemread.go, so a read deprecated later is covered.
//
// Without type information a call counts when its receiver is the port's
// accessor (rt.Deals().Get), or a name bound from one or declared as the port
// type. A port passed through a struct field is the form this cannot see.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const systemReadSource = "pkg/extension/systemread.go"

// deprecatedReads names each Deprecated method of a system-read port, keyed
// by port: "Deals" holds "Get".
func deprecatedReads(t *testing.T) map[string][]string {
	t.Helper()
	file, err := gatekit.ParseFile(systemReadSource, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			iface, ok := typeSpec.Type.(*ast.InterfaceType)
			if !ok {
				continue
			}
			for _, method := range iface.Methods.List {
				if method.Doc == nil || !strings.Contains(method.Doc.Text(), "Deprecated:") {
					continue
				}
				for _, name := range method.Names {
					out[typeSpec.Name.Name] = append(out[typeSpec.Name.Name], name.Name)
				}
			}
		}
	}
	return out
}

// deprecatedCalls answers each call in file of a read in deprecated, as
// "Port.Method".
func deprecatedCalls(file *ast.File, deprecated map[string][]string) []string {
	bound := map[string]string{} // a name bound to a port, mapped to the port
	portOf := func(expr ast.Expr) string {
		switch x := expr.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && len(x.Args) == 0 {
				if _, port := deprecated[sel.Sel.Name]; port {
					return sel.Sel.Name
				}
			}
		case *ast.Ident:
			return bound[x.Name]
		}
		return ""
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i, rhs := range x.Rhs {
				if port := portOf(rhs); port != "" && i < len(x.Lhs) {
					if id, ok := x.Lhs[i].(*ast.Ident); ok {
						bound[id.Name] = port
					}
				}
			}
		case *ast.Field:
			bindDeclared(bound, x.Names, x.Type, deprecated)
		case *ast.ValueSpec:
			bindDeclared(bound, x.Names, x.Type, deprecated)
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if port := portOf(sel.X); port != "" && slices.Contains(deprecated[port], sel.Sel.Name) {
				found = append(found, port+"."+sel.Sel.Name)
			}
		}
		return true
	})
	return found
}

// bindDeclared binds names declared as a port type (extension.Deals).
func bindDeclared(bound map[string]string, names []*ast.Ident, typ ast.Expr, deprecated map[string][]string) {
	sel, ok := typ.(*ast.SelectorExpr)
	if !ok {
		return
	}
	if _, port := deprecated[sel.Sel.Name]; !port {
		return
	}
	for _, name := range names {
		bound[name.Name] = sel.Sel.Name
	}
}

func TestNoUnitCallsADeprecatedSystemRead(t *testing.T) {
	t.Parallel()
	deprecated := deprecatedReads(t)
	reads := 0
	for _, methods := range deprecated {
		reads += len(methods)
	}
	if reads < 3 {
		t.Fatalf("read %d Deprecated system reads in %s, want at least Deals.Get, Deals.Responsible and Directory.Emails: the notes or the parse changed",
			reads, systemReadSource)
	}
	files := 0
	for _, tree := range unitTrees {
		walkGoSources(t, tree, func(path string, file *ast.File) {
			files++
			for _, call := range deprecatedCalls(file, deprecated) {
				t.Errorf("%s calls %s, a deprecated system read that answers as the system actor: use its As form under the unit's service member", path, call)
			}
		})
	}
	if files == 0 {
		t.Fatal("no unit source was read, so this gate proves nothing")
	}
}

// The census sees each form it claims to: an accessor call, a name bound from
// one, a parameter of the port type, and it leaves a seat-bound read alone.
func TestTheDeprecatedReadCensusSeesEachForm(t *testing.T) {
	t.Parallel()
	const unit = `package unit
func tick(ctx context.Context, rt extension.Runtime, d extension.Directory) {
	rt.Deals().Get(ctx, "x")
	deals := rt.Deals()
	deals.Responsible(ctx, "x")
	d.Emails(ctx, nil)
	rt.Deals().GetAs(ctx, "m", "x")
	cache.Get("x")
}`
	file, err := parser.ParseFile(token.NewFileSet(), "unit.go", unit, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := deprecatedCalls(file, deprecatedReads(t))
	want := []string{"Deals.Get", "Deals.Responsible", "Directory.Emails"}
	if !slices.Equal(got, want) {
		t.Fatalf("the census found %v, want %v", got, want)
	}
}
