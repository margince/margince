// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

import (
	"go/ast"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// phraseCensusRoots answers the names a test passes as langcopytest.Census's
// table, and those a local it passes is assigned from. A test helper that passes
// a parameter there takes its callers' arguments. Only functions a test runs count.
// An external test's roots are what it selects through its import of the package.
// A function is keyed name@package, since an external test package may reuse a name.
func phraseCensusRoots(pkg *languagePackage) []string {
	funcs, qualifiers, subjects, packages := testFuncs(pkg)
	declared, results, reads := map[string][]*ast.File{}, map[string]map[string]string{}, map[string]map[string][]bool{}
	for _, file := range append(slices.Clone(pkg.files), pkg.tests...) {
		declared[file.Name.Name] = append(declared[file.Name.Name], file)
	}
	for name, files := range declared {
		results[name], reads[name] = resultTypes(files), argumentReads(files)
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
				if passes[callee.Name+"@"+packages[fn]][i] {
					args = append(args, arg)
				}
			}
		}
		return args
	}
	reached := func(fn *ast.FuncDecl, each func(string)) {
		scope := censusScope{results[packages[fn]], reads[packages[fn]], func(call *ast.CallExpr) []ast.Expr { return censused(fn, call) }}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				for _, arg := range censused(fn, call) {
					for _, name := range flowsFrom(fn, arg, scope) {
						each(name)
					}
				}
			}
			return true
		})
	}
	for grew := true; grew; {
		grew = false
		for key, fn := range funcs {
			reached(fn, func(source string) {
				if i, isParam := parameterIndex(fn, ast.NewIdent(source)); isParam && !passes[key][i] {
					if passes[key] == nil {
						passes[key] = map[int]bool{}
					}
					passes[key][i], grew = true, true
				}
			})
		}
	}
	var roots []string
	for key := range testFunctionsRun(pkg.tests) {
		local, subject := declaredIn(funcs[key]), subjects[funcs[key]]
		reached(funcs[key], func(source string) {
			table, ours := strings.CutPrefix(source, subject+".")
			if base := source[:strings.IndexAny(source+".", ".[")]; (subject == "" && !local[base]) || (subject != "" && ours) {
				roots = append(roots, table)
			}
		})
	}
	return roots
}

// testFuncs answers a package's test functions by name@package, with the name
// each one's file gives langcopytest and the package under test, and its package.
func testFuncs(pkg *languagePackage) (funcs map[string]*ast.FuncDecl, qualifiers, subjects, packages map[*ast.FuncDecl]string) {
	funcs, qualifiers, subjects, packages = map[string]*ast.FuncDecl{}, map[*ast.FuncDecl]string{}, map[*ast.FuncDecl]string{}, map[*ast.FuncDecl]string{}
	for _, file := range pkg.tests {
		qualifier, _ := gatekit.ImportedAs(file, langcopytestImport)
		subject := ""
		if len(pkg.paths) > 0 {
			subject, _ = gatekit.ImportedAs(file, modulePath+"/"+path.Dir(pkg.paths[0]))
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && fn.Recv == nil {
				funcs[fn.Name.Name+"@"+file.Name.Name] = fn
				qualifiers[fn], subjects[fn], packages[fn] = qualifier, subject, file.Name.Name
			}
		}
	}
	return funcs, qualifiers, subjects, packages
}

// censusScope is what flowsFrom reads of fn's package: each function's result type
// and parameter reads, and the arguments of a call that reach a census.
type censusScope struct {
	results  map[string]string
	reads    map[string][]bool
	censused func(*ast.CallExpr) []ast.Expr
}

// testFunctionsRun answers each test function a Test runs, directly or through
// another of its package, keyed name@package.
func testFunctionsRun(tests []*ast.File) map[string]bool {
	spelled := map[string][]string{}
	for _, file := range tests {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Recv != nil {
				continue
			}
			local, key := declaredIn(fn), fn.Name.Name+"@"+file.Name.Name
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if ident, isIdent := node.(*ast.Ident); isIdent && !local[ident.Name] {
					spelled[key] = append(spelled[key], ident.Name+"@"+file.Name.Name)
				}
				return true
			})
		}
	}
	return runByTests(spelled)
}

// flowsFrom answers the names expr is built from in fn. A local is followed to
// what it is assigned, or to the table its range value comes from.
//
// A selected member is kept as name.Member, a string index as name["key"], and a
// method as Type.method. A method of an unknown receiver, or another index, names nothing.
// A call to a function the package declares passes on only the arguments it reads.
func flowsFrom(fn *ast.FuncDecl, expr ast.Expr, scope censusScope) []string {
	sources, results, reads := creditedSources(fn, scope.censused), scope.results, scope.reads
	var names []string
	seen := map[string]bool{}
	var visit func(node ast.Expr, member string)
	visit = func(node ast.Expr, member string) {
		switch n := ast.Unparen(node).(type) {
		case *ast.SelectorExpr:
			visit(n.X, "."+n.Sel.Name+member)
		case *ast.IndexExpr:
			if key, isString := n.Index.(*ast.BasicLit); isString && key.Kind == token.STRING {
				if unquoted, err := strconv.Unquote(key.Value); err == nil {
					visit(n.X, "["+unquoted+"]")
				}
			}
		case *ast.KeyValueExpr:
			visit(n.Value, "")
		case *ast.CallExpr:
			callee := ""
			if method, ok := uninstantiated(n).(*ast.SelectorExpr); ok {
				if receiver := spelledReceiverType(method.X, sources, results); receiver != "" {
					callee = receiver + "." + method.Sel.Name
					names = append(names, callee)
				}
			} else if function, named := uninstantiated(n).(*ast.Ident); named {
				callee = function.Name
				visit(function, "")
			} else {
				visit(uninstantiated(n), "")
			}
			read, declared := reads[callee]
			for i, arg := range n.Args {
				if !declared || (len(read) > 0 && read[min(i, len(read)-1)]) {
					visit(arg, "")
				}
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

// spelledReceiverType names a method receiver's type where the package spells it.
// That is a literal of the type, a call to a function declared to return it, or a local assigned either.
func spelledReceiverType(receiver ast.Expr, sources map[string][]ast.Expr, results map[string]string) string {
	switch r := ast.Unparen(receiver).(type) {
	case *ast.CompositeLit:
		return namedTypeOf(r.Type)
	case *ast.UnaryExpr:
		return spelledReceiverType(r.X, sources, results)
	case *ast.CallExpr:
		if callee, named := uninstantiated(r).(*ast.Ident); named {
			return results[callee.Name]
		}
	case *ast.Ident:
		for _, source := range sources[r.Name] {
			if name := spelledReceiverType(source, nil, results); name != "" {
				return name
			}
		}
	}
	return ""
}

// argumentReads answers, for each function or Type.method declared, whether each
// parameter is named and read in the body. A read is a name the parser resolves to
// the parameter, so a shadow is none. An argument for one that is not reaches no result.
func argumentReads(files []*ast.File) map[string][]bool {
	reads := map[string][]bool{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || fn.Body == nil {
				continue
			}
			var params []*ast.Ident
			for _, param := range fn.Type.Params.List {
				names := param.Names
				if len(names) == 0 {
					names = []*ast.Ident{nil}
				}
				params = append(params, names...)
			}
			used := map[*ast.Ident]bool{}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if ident, isIdent := node.(*ast.Ident); isIdent && ident.Obj != nil {
					for _, param := range params {
						used[param] = used[param] || (param != nil && param.Obj == ident.Obj)
					}
				}
				return true
			})
			read := make([]bool, len(params))
			for i, param := range params {
				read[i] = param != nil && param.Name != "_" && used[param]
			}
			name := fn.Name.Name
			if fn.Recv != nil && len(fn.Recv.List) == 1 {
				name = namedTypeOf(fn.Recv.List[0].Type) + "." + name
			}
			reads[name] = read
		}
	}
	return reads
}

// resultTypes names the type each top-level function declares as its first result.
func resultTypes(files []*ast.File) map[string]string {
	results := map[string]string{}
	for _, file := range files {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
				results[fn.Name.Name] = namedTypeOf(fn.Type.Results.List[0].Type)
			}
		}
	}
	return results
}

func namedTypeOf(typ ast.Expr) string {
	switch t := ast.Unparen(typ).(type) {
	case *ast.StarExpr:
		return namedTypeOf(t.X)
	case *ast.IndexExpr:
		return namedTypeOf(t.X)
	case *ast.IndexListExpr:
		return namedTypeOf(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

// creditedSources is localSources without a local set whole more than once. Which
// value such a local holds when read needs the order of the code, and this does not follow it.
func creditedSources(node ast.Node, censused func(*ast.CallExpr) []ast.Expr) map[string][]ast.Expr {
	sources, plain := localSources(node), map[string]int{}
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, target := range n.Lhs {
				if name, whole := target.(*ast.Ident); whole {
					plain[name.Name]++
				}
			}
		case *ast.ValueSpec:
			for _, name := range n.Names {
				plain[name.Name] += min(1, len(n.Values))
			}
		case *ast.RangeStmt:
			for _, target := range []ast.Expr{n.Key, n.Value} {
				if name, whole := target.(*ast.Ident); whole && n.Tok == token.ASSIGN {
					plain[name.Name]++
				}
			}
		}
		return true
	})
	maps.DeleteFunc(sources, func(name string, _ []ast.Expr) bool { return plain[name] > 1 })
	withholdSplitResults(node, sources, censused)
	return sources
}

// withholdSplitResults drops a call that sets many targets from their sources,
// unless node passes each target to a census itself, directly or through a helper.
// Which result is which needs the callee.
func withholdSplitResults(node ast.Node, sources map[string][]ast.Expr, reachesCensus func(*ast.CallExpr) []ast.Expr) {
	censused := map[string]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		if call, isCall := n.(*ast.CallExpr); isCall {
			for _, arg := range reachesCensus(call) {
				if table, named := ast.Unparen(arg).(*ast.Ident); named {
					censused[table.Name] = true
				}
			}
		}
		return true
	})
	withhold := func(targets, values []ast.Expr) {
		if len(targets) < 2 || len(values) != 1 {
			return
		}
		if _, isCall := ast.Unparen(values[0]).(*ast.CallExpr); !isCall {
			return
		}
		if slices.ContainsFunc(targets, func(target ast.Expr) bool { return !censused[rootName(target)] }) {
			for _, target := range targets {
				name := rootName(target)
				sources[name] = slices.DeleteFunc(sources[name], func(source ast.Expr) bool { return source == values[0] })
			}
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			withhold(n.Lhs, n.Rhs)
		case *ast.ValueSpec:
			targets := make([]ast.Expr, len(n.Names))
			for i, name := range n.Names {
				targets[i] = name
			}
			withhold(targets, n.Values)
		}
		return true
	})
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
// through its members, or its string keys, only when each one is selected.
func wholeRoots(roots []string, scan phraseScan) []string {
	var whole []string
	selected, indexed := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, root := range roots {
		if base, key, isIndex := strings.Cut(strings.TrimSuffix(root, "]"), "["); isIndex {
			if indexed[base] == nil {
				indexed[base] = map[string]bool{}
			}
			indexed[base][key] = true
			continue
		}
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
	for base, keys := range indexed {
		if listed, known := scan.keys[base]; known && !slices.ContainsFunc(listed, func(key string) bool { return !keys[key] }) {
			whole = append(whole, base)
		}
	}
	return whole
}

// callBuiltPhraseTables maps each package variable set from a call to a function
// here that returns phrases yet spells none and relays no table. The scan reads no literal
// there, so such a variable is a table its tests must census. A call passed only tables relays them.
func callBuiltPhraseTables(pkg *languagePackage, scan phraseScan) map[string]string {
	held, results, returnsPhrase := phraseTypes(pkg.files), resultTypes(pkg.files), map[string]bool{}
	for _, file := range pkg.files {
		qualifier, _ := gatekit.ImportedAs(file, langcopyImport)
		for _, decl := range file.Decls {
			if fn, isFunc := decl.(*ast.FuncDecl); isFunc && fn.Type.Results != nil {
				for name := range phraseParts(fn) {
					returnsPhrase[name] = holdsPhrase(fn.Type.Results.List[0].Type, qualifier, held)
				}
			}
		}
	}
	read := func(name string) bool {
		_, table := scan.tables[name]
		_, relay := scan.relays[name]
		return table || relay
	}
	passesTables := func(part ast.Node) bool {
		call, isCall := part.(*ast.CallExpr)
		return isCall && len(call.Args) > 0 && !slices.ContainsFunc(call.Args, func(arg ast.Expr) bool {
			return !read(rootName(arg)) && !read(declaredCallee(arg, results))
		})
	}
	built := map[string]string{}
	for i, file := range pkg.files {
		for _, decl := range file.Decls {
			if fn, isFunc := decl.(*ast.FuncDecl); isFunc && (fn.Recv != nil || fn.Name.Name != "init") {
				continue
			}
			for name, parts := range phraseParts(decl) {
				for _, part := range parts {
					callee := declaredCallee(part, results)
					if returnsPhrase[callee] && !read(callee) && !read(name) && !passesTables(part) {
						built[name] = pkg.paths[i] + ": " + name + ", set from " + callee + ","
					}
				}
			}
		}
	}
	return built
}

// declaredCallee names the function or Type.method a call calls, where this package declares it.
func declaredCallee(node ast.Node, results map[string]string) string {
	expr, isExpr := node.(ast.Expr)
	call, isCall := ast.Unparen(expr).(*ast.CallExpr)
	if !isExpr || !isCall {
		return ""
	}
	switch fun := uninstantiated(call).(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		if receiver := spelledReceiverType(fun.X, nil, results); receiver != "" {
			return receiver + "." + fun.Sel.Name
		}
	}
	return ""
}
