// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

import (
	"cmp"
	"go/ast"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// phraseCensusRoots answers the names a test passes as langcopytest.Census's
// table, and those a local it passes is assigned from. A test helper that passes
// a parameter there takes its callers' arguments. Only functions a test runs count.
func phraseCensusRoots(tests []*ast.File) []string {
	funcs, qualifiers, spelled := map[string]*ast.FuncDecl{}, map[*ast.FuncDecl]string{}, map[string][]string{}
	for _, file := range tests {
		qualifier, _ := gatekit.ImportedAs(file, langcopytestImport)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Recv != nil {
				continue
			}
			funcs[fn.Name.Name], qualifiers[fn] = fn, qualifier
			local := declaredIn(fn)
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if ident, isIdent := node.(*ast.Ident); isIdent && !local[ident.Name] {
					spelled[fn.Name.Name] = append(spelled[fn.Name.Name], ident.Name)
				}
				return true
			})
		}
	}
	passes := map[string]map[int]bool{}
	censused := func(fn *ast.FuncDecl, call *ast.CallExpr) []ast.Expr {
		if selector, ok := uninstantiated(call).(*ast.SelectorExpr); ok {
			if qualifiers[fn] != "" && selects(selector, qualifiers[fn], "Census") && len(call.Args) > 1 {
				return call.Args[1:2]
			}
			return nil
		}
		var args []ast.Expr
		if callee, ok := uninstantiated(call).(*ast.Ident); ok {
			for i, arg := range call.Args {
				if passes[callee.Name][i] {
					args = append(args, arg)
				}
			}
		}
		return args
	}
	reached := func(fn *ast.FuncDecl, each func(string)) {
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				for _, arg := range censused(fn, call) {
					for _, name := range flowsFrom(fn, arg) {
						each(name)
					}
				}
			}
			return true
		})
	}
	for grew := true; grew; {
		grew = false
		for name, fn := range funcs {
			reached(fn, func(source string) {
				if i, isParam := parameterIndex(fn, ast.NewIdent(source)); isParam && !passes[name][i] {
					if passes[name] == nil {
						passes[name] = map[int]bool{}
					}
					passes[name][i], grew = true, true
				}
			})
		}
	}
	var roots []string
	for name := range runByTests(spelled) {
		local := declaredIn(funcs[name])
		reached(funcs[name], func(source string) {
			if base, _, _ := strings.Cut(source, "."); !local[base] {
				roots = append(roots, source)
			}
		})
	}
	return roots
}

// flowsFrom answers the names expr is built from in fn. A local is followed to
// what it is assigned, or to the table its range value comes from.
//
// A selected member is kept as name.Member, and a method as Type.method, or as
// *.method when the receiver's type is not spelled. An index reads its table, never its key.
func flowsFrom(fn *ast.FuncDecl, expr ast.Expr) []string {
	sources := localSources(fn)
	var names []string
	seen := map[string]bool{}
	var visit func(node ast.Expr, member string)
	visit = func(node ast.Expr, member string) {
		switch n := ast.Unparen(node).(type) {
		case *ast.SelectorExpr:
			visit(n.X, "."+n.Sel.Name)
		case *ast.IndexExpr:
			visit(n.X, "")
		case *ast.KeyValueExpr:
			visit(n.Value, "")
		case *ast.CallExpr:
			if method, ok := n.Fun.(*ast.SelectorExpr); ok {
				names = append(names, cmp.Or(spelledReceiverType(method.X, sources), "*")+"."+method.Sel.Name)
			} else {
				visit(n.Fun, "")
			}
			for _, arg := range n.Args {
				visit(arg, "")
			}
		case *ast.Ident:
			if key := n.Name + member; !seen[key] {
				seen[key] = true
				names = append(names, key)
				for _, source := range sources[n.Name] {
					visit(source, member)
				}
			}
		default:
			ast.Inspect(n, func(child ast.Node) bool {
				if inner, isExpr := child.(ast.Expr); isExpr && child != n {
					visit(inner, "")
					return false
				}
				return true
			})
		}
	}
	visit(expr, "")
	return names
}

// spelledReceiverType names the type of a method's receiver where the test spells it:
// a literal of the type, or a local assigned one.
func spelledReceiverType(receiver ast.Expr, sources map[string][]ast.Expr) string {
	switch r := ast.Unparen(receiver).(type) {
	case *ast.CompositeLit:
		return namedTypeOf(r.Type)
	case *ast.UnaryExpr:
		return spelledReceiverType(r.X, sources)
	case *ast.Ident:
		for _, source := range sources[r.Name] {
			if name := spelledReceiverType(source, nil); name != "" {
				return name
			}
		}
	}
	return ""
}

func namedTypeOf(typ ast.Expr) string {
	switch t := ast.Unparen(typ).(type) {
	case *ast.StarExpr:
		return namedTypeOf(t.X)
	case *ast.IndexExpr:
		return namedTypeOf(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func localSources(node ast.Node) map[string][]ast.Expr {
	sources := map[string][]ast.Expr{}
	assign := func(targets, values []ast.Expr) {
		for i, target := range targets {
			name := rootName(target)
			switch {
			case name == "":
			case len(values) == len(targets):
				sources[name] = append(sources[name], values[i])
			case len(values) == 1:
				sources[name] = append(sources[name], values[0])
			}
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			assign(n.Lhs, n.Rhs)
		case *ast.RangeStmt:
			if n.Value != nil {
				assign([]ast.Expr{n.Value}, []ast.Expr{n.X})
			}
		case *ast.ValueSpec:
			targets := make([]ast.Expr, len(n.Names))
			for i, name := range n.Names {
				targets[i] = name
			}
			assign(targets, n.Values)
		}
		return true
	})
	return sources
}

// wholeRoots turns roots into the names the census reads whole. A table is read
// through its members only when each member holding a phrase is selected.
func wholeRoots(roots []string, scan phraseScan) []string {
	var whole []string
	selected := map[string]map[string]bool{}
	for _, root := range roots {
		base, member, selects := strings.Cut(root, ".")
		_, method := scan.tables[root]
		switch {
		case base == "*":
			for name := range scan.tables {
				if strings.HasSuffix(name, "."+member) {
					whole = append(whole, name)
				}
			}
		case method || !selects:
			whole = append(whole, root)
		default:
			if selected[base] == nil {
				selected[base] = map[string]bool{}
			}
			selected[base][member] = true
		}
	}
	for base, members := range selected {
		phrases, known := scan.members[base]
		if !known || !slices.ContainsFunc(phrases, func(member string) bool { return !members[member] }) {
			whole = append(whole, base)
		}
	}
	return whole
}
