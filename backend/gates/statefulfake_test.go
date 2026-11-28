// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// No test fake answers a query from what an earlier statement sent it. Such a
// fake is a second database, so a test against it proves only the fake.
//
// A fake that records statements, or counts them to fail the Nth, passes. What
// its Query hands back is what the test scripted. No fake is waived.
//
// Not seen: state in a package variable or a closure, or behind a func field
// the test fills. Nor a write through a pointer alias, or an unlisted store.
// Promoted methods merge flat, so a method two embeddings declare at different
// depths is judged by whichever was walked last.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// fakeStatementMethods are the methods pgx.Tx and extension.Tx take a statement
// through; fakeAnswerMethods are those of them that hand rows back.
var (
	fakeStatementMethods = []string{"Exec", "SendBatch", "CopyFrom", "Query", "QueryRow"}
	fakeAnswerMethods    = []string{"Query", "QueryRow"}
)

// fieldStoreMethods put a value into the field they are called on: sync.Map's
// writers and the usual names of a hand-written store. Any other method called
// with a sent value, a forward to a real Tx among them, stores nothing here.
var fieldStoreMethods = []string{"Store", "LoadOrStore", "Swap", "CompareAndSwap", "Set", "Put", "Add", "Push"}

// fakeRoots are the trees whose tests may hold a fake: this module, and the
// extensions that compose into it from modules of their own.
var fakeRoots = []string{".", filepath.Join("..", "extensions")}

func TestNoTestFakeAnswersAQueryFromWhatAStatementStored(t *testing.T) {
	t.Parallel()
	for _, root := range fakeRoots {
		packages := testPackagesUnder(t, root)
		judged := 0
		for _, pkg := range packages {
			for _, fake := range pkg.fakes() {
				judged++
				if fields := fake.standInFields(); len(fields) > 0 {
					t.Errorf("%s: %s keeps %s from a statement it was sent and answers %s from it, "+
						"so it stands in for the database and its tests prove the fake. Test this "+
						"code against Postgres through the real writer (make test-it DIR=<pkg>), "+
						"and keep a fake only to script answers or inject failures",
						fake.at, fake.name, strings.Join(fields, ", "), strings.Join(fakeAnswerMethods, "/"))
				}
			}
		}
		if judged == 0 {
			t.Errorf("%s holds no test type with a %s method, so this gate judged nothing there: "+
				"the walk or the method names have drifted from the tree", root,
				strings.Join(fakeAnswerMethods, " or "))
		}
	}
}

// fakePackage is one package's test sources: each receiver type's methods and
// the types its struct embeds, so a promoted method is judged with the type.
type fakePackage struct {
	methods  map[string]map[string]*ast.FuncDecl
	embeds   map[string][]string
	declared map[string]token.Pos
	unnamed  []token.Pos
}

// testPackagesUnder groups the test sources under root by directory and
// package name. A test source is a _test.go file or one only the integration
// tag builds; testdata is skipped because the toolchain builds nothing there.
func testPackagesUnder(t *testing.T, root string) []*fakePackage {
	t.Helper()
	packages := map[string]*fakePackage{}
	err := gatekit.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			testOnly, err := builtOnlyForIntegration(path)
			if err != nil || !testOnly {
				return err
			}
		}
		file, err := gatekit.ParseFile(path, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", path, err)
		}
		key := filepath.Dir(path) + " " + file.Name.Name
		if packages[key] == nil {
			packages[key] = newFakePackage()
		}
		packages[key].add(file)
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	var found []*fakePackage
	for _, key := range slices.Sorted(maps.Keys(packages)) {
		pkg := packages[key]
		for _, at := range pkg.unnamed {
			t.Errorf("%s: a statement method on a receiver type this gate cannot name, so it cannot "+
				"judge the fake: teach receiverTypeName the spelling", gatekit.SourceFileSet().Position(at))
		}
		found = append(found, pkg)
	}
	return found
}

func newFakePackage() *fakePackage {
	return &fakePackage{
		methods:  map[string]map[string]*ast.FuncDecl{},
		embeds:   map[string][]string{},
		declared: map[string]token.Pos{},
	}
}

func (pkg *fakePackage) add(file *ast.File) {
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil || decl.Body == nil {
				continue
			}
			typeName := receiverTypeName(decl)
			if typeName == "" {
				if slices.Contains(fakeStatementMethods, decl.Name.Name) {
					pkg.unnamed = append(pkg.unnamed, decl.Pos())
				}
				continue
			}
			if pkg.methods[typeName] == nil {
				pkg.methods[typeName] = map[string]*ast.FuncDecl{}
			}
			pkg.methods[typeName][decl.Name.Name] = decl
		case *ast.GenDecl:
			pkg.addTypes(decl)
		}
	}
}

func (pkg *fakePackage) addTypes(decl *ast.GenDecl) {
	for _, spec := range decl.Specs {
		typeSpec, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		pkg.declared[typeSpec.Name.Name] = typeSpec.Pos()
		structType, ok := typeSpec.Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, field := range structType.Fields.List {
			if len(field.Names) > 0 {
				continue
			}
			embedded := field.Type
			if star, ok := embedded.(*ast.StarExpr); ok {
				embedded = star.X
			}
			if ident, ok := embedded.(*ast.Ident); ok {
				pkg.embeds[typeSpec.Name.Name] = append(pkg.embeds[typeSpec.Name.Name], ident.Name)
			}
		}
	}
}

// fake is one type to judge, with every method it has, promoted ones included.
type fake struct {
	name    string
	at      token.Position
	methods map[string]*ast.FuncDecl
}

// fakes are the types that declare a statement method of their own and answer
// rows, directly or through an embedded type. A type that only embeds a fake
// is judged where the fake is.
func (pkg *fakePackage) fakes() []fake {
	var found []fake
	for _, name := range slices.Sorted(maps.Keys(pkg.methods)) {
		own := pkg.methods[name]
		if !slices.ContainsFunc(fakeStatementMethods, func(m string) bool { return own[m] != nil }) {
			continue
		}
		methods := pkg.methodSet(name, map[string]bool{})
		if !slices.ContainsFunc(fakeAnswerMethods, func(m string) bool { return methods[m] != nil }) {
			continue
		}
		at, declared := pkg.declared[name]
		if !declared {
			at = own[slices.Sorted(maps.Keys(own))[0]].Pos()
		}
		found = append(found, fake{name: name, at: gatekit.SourceFileSet().Position(at), methods: methods})
	}
	return found
}

func (pkg *fakePackage) methodSet(name string, seen map[string]bool) map[string]*ast.FuncDecl {
	seen[name] = true
	set := map[string]*ast.FuncDecl{}
	for _, embedded := range pkg.embeds[name] {
		if seen[embedded] {
			continue
		}
		maps.Copy(set, pkg.methodSet(embedded, seen))
	}
	maps.Copy(set, pkg.methods[name])
	return set
}

// standInFields answers the fields some statement method stores from what it
// was sent and some answer method then reads, following calls on the receiver.
func (f fake) standInFields() []string {
	stored := map[string]bool{}
	for _, decl := range f.reach(fakeStatementMethods) {
		for field := range storedFromStatement(decl) {
			stored[field] = true
		}
	}
	var both []string
	for _, decl := range f.reach(fakeAnswerMethods) {
		for field := range answerReads(decl) {
			if stored[field] && !slices.Contains(both, field) {
				both = append(both, field)
			}
		}
	}
	slices.Sort(both)
	return both
}

// reach is the named methods and every method of the fake they call on their
// own receiver, transitively.
func (f fake) reach(names []string) []*ast.FuncDecl {
	var reached []*ast.FuncDecl
	seen := map[*ast.FuncDecl]bool{}
	var visit func(string)
	visit = func(name string) {
		decl := f.methods[name]
		if decl == nil || seen[decl] {
			return
		}
		seen[decl] = true
		reached = append(reached, decl)
		recv := receiverVarName(decl)
		ast.Inspect(decl.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if field, ok := receiverField(call.Fun, recv); ok {
					visit(field)
				}
			}
			return true
		})
	}
	for _, name := range names {
		visit(name)
	}
	return reached
}

// storedFromStatement answers the receiver fields a method assigns from what it
// was sent. That is a value or map key derived from a non-context parameter.
// A len or cap of what was sent carries no row, so it derives from nothing.
func storedFromStatement(decl *ast.FuncDecl) map[string]bool {
	recv := receiverVarName(decl)
	sent := sentValues(decl)
	stored := map[string]bool{}
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for i, target := range node.Lhs {
				field, ok := assignedField(target, recv)
				if ok && (mentionsAny(sourceOf(node, i), sent) || mentionsAny(target, sent)) {
					stored[field] = true
				}
			}
		case *ast.CallExpr:
			method, ok := node.Fun.(*ast.SelectorExpr)
			if !ok || !slices.Contains(fieldStoreMethods, method.Sel.Name) {
				return true
			}
			field, ok := receiverField(method.X, recv)
			if ok && slices.ContainsFunc(node.Args, func(e ast.Expr) bool { return mentionsAny(e, sent) }) {
				stored[field] = true
			}
		}
		return true
	})
	return stored
}

// sourceOf is the expression target i of an assignment takes its value from:
// its own right-hand side when the counts match, else the one call returning all.
func sourceOf(node *ast.AssignStmt, i int) ast.Expr {
	if len(node.Lhs) == len(node.Rhs) {
		return node.Rhs[i]
	}
	return node.Rhs[0]
}

// sentValues answers the names in the method that hold what it was sent: its
// parameters, and the locals assigned or ranged from one of them.
func sentValues(decl *ast.FuncDecl) map[string]bool {
	sent := map[string]bool{}
	for _, param := range decl.Type.Params.List {
		if selector, ok := param.Type.(*ast.SelectorExpr); ok && selector.Sel.Name == "Context" {
			continue
		}
		for _, name := range param.Names {
			sent[name.Name] = true
		}
	}
	for grew := true; grew; {
		grew = false
		taint := func(targets []ast.Expr, sources ...ast.Expr) {
			if !slices.ContainsFunc(sources, func(e ast.Expr) bool { return e != nil && mentionsAny(e, sent) }) {
				return
			}
			for _, target := range targets {
				if ident, ok := target.(*ast.Ident); ok && ident.Name != "_" && !sent[ident.Name] {
					sent[ident.Name] = true
					grew = true
				}
			}
		}
		ast.Inspect(decl.Body, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.AssignStmt:
				for i, target := range node.Lhs {
					taint([]ast.Expr{target}, sourceOf(node, i))
				}
			case *ast.RangeStmt:
				taint([]ast.Expr{node.Key, node.Value}, node.X)
			case *ast.ValueSpec:
				targets := make([]ast.Expr, len(node.Names))
				for i, name := range node.Names {
					targets[i] = name
				}
				taint(targets, node.Values...)
			}
			return true
		})
	}
	return sent
}

// answerReads answers the receiver fields a method reads. Assigning a field,
// growing it with append, and taking its length do not read what it holds.
func answerReads(decl *ast.FuncDecl) map[string]bool {
	recv := receiverVarName(decl)
	notRead := map[ast.Node]bool{}
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for i, target := range node.Lhs {
				root := fieldRoot(target, recv)
				if root == nil {
					continue
				}
				notRead[root] = true
				if i < len(node.Rhs) && len(node.Lhs) == len(node.Rhs) {
					if grown := appendedTo(node.Rhs[i]); grown != nil && sameField(grown, root, recv) {
						notRead[grown] = true
					}
				}
			}
		case *ast.CallExpr:
			if builtin, ok := node.Fun.(*ast.Ident); ok && len(node.Args) == 1 &&
				(builtin.Name == "len" || builtin.Name == "cap") {
				notRead[node.Args[0]] = true
			}
		}
		return true
	})
	read := map[string]bool{}
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if notRead[n] {
			return false
		}
		if field, ok := receiverField(n, recv); ok {
			read[field] = true
		}
		return true
	})
	return read
}

// assignedField names the receiver field an assignment target writes into,
// through any index or nested field: s.rows[key] and s.state.rows both write
// a field of s.
func assignedField(target ast.Expr, recv string) (string, bool) {
	root := fieldRoot(target, recv)
	if root == nil {
		return "", false
	}
	return receiverField(root, recv)
}

// fieldRoot is the recv.field selector at the bottom of an assignment target.
func fieldRoot(target ast.Expr, recv string) ast.Expr {
	for {
		if _, ok := receiverField(target, recv); ok {
			return target
		}
		switch node := target.(type) {
		case *ast.IndexExpr:
			target = node.X
		case *ast.SelectorExpr:
			target = node.X
		case *ast.StarExpr:
			target = node.X
		case *ast.ParenExpr:
			target = node.X
		default:
			return nil
		}
	}
}

// receiverField reports whether node is recv.name and answers the name.
func receiverField(node ast.Node, recv string) (string, bool) {
	selector, ok := node.(*ast.SelectorExpr)
	if !ok || recv == "" || recv == "_" {
		return "", false
	}
	ident, ok := selector.X.(*ast.Ident)
	if !ok || ident.Name != recv {
		return "", false
	}
	return selector.Sel.Name, true
}

// mentionsAny reports whether expr names one of the names outside a len or cap.
func mentionsAny(expr ast.Node, names map[string]bool) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found {
			return false
		}
		switch node := n.(type) {
		case *ast.CallExpr:
			if builtin, ok := node.Fun.(*ast.Ident); ok && (builtin.Name == "len" || builtin.Name == "cap") {
				return false
			}
		case *ast.SelectorExpr:
			found = mentionsAny(node.X, names)
			return false
		case *ast.Ident:
			found = names[node.Name]
		}
		return true
	})
	return found
}

// appendedTo is the slice an append call grows, or nil when expr is no append.
func appendedTo(expr ast.Expr) ast.Expr {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return nil
	}
	if builtin, ok := call.Fun.(*ast.Ident); !ok || builtin.Name != "append" {
		return nil
	}
	return call.Args[0]
}

func sameField(a, b ast.Expr, recv string) bool {
	first, okFirst := receiverField(a, recv)
	second, okSecond := receiverField(b, recv)
	return okFirst && okSecond && first == second
}

// Each way a fake can answer from what it was sent is caught. The recording
// and failing fakes the tree keeps must pass.
func TestTheStandInPredicateTellsAStoreFromARecording(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"a map keyed by an argument": `type tx struct{ rows map[string][]byte }
func (s *tx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	key, _ := args[0].(string)
	value, _ := args[1].(string)
	s.rows[key] = []byte(value)
	return pgconn.CommandTag{}, nil
}
func (s *tx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	raw, found := s.rows[args[0].(string)]
	return row{raw, found}
}`,
		"a write through a helper and an embedded fake": `type base struct{ last []any }
func (b *base) keep(args []any) { b.last = args }
func (b *base) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	b.keep(args)
	return pgconn.CommandTag{}, nil
}
type tx struct{ base }
func (s *tx) QueryRow(context.Context, string, ...any) pgx.Row { return row{s.last} }`,
		"a batch stored for a later query": `type tx struct{ queued *pgx.Batch }
func (s *tx) SendBatch(_ context.Context, b *pgx.Batch) pgx.BatchResults { s.queued = b; return nil }
func (s *tx) Query(context.Context, string, ...any) (pgx.Rows, error) { return rowsOf(s.queued), nil }`,
		"a method call on a field": `type tx struct{ rows sync.Map }
func (s *tx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	s.rows.Store(args[0], args[1])
	return pgconn.CommandTag{}, nil
}
func (s *tx) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	value, _ := s.rows.Load(args[0])
	return row{value}
}`,
		"a returning insert read back": `type tx struct{ ids []string }
func (s *tx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.HasPrefix(sql, "INSERT") {
		s.ids = append(s.ids, args[0].(string))
		return row{}
	}
	return row{s.ids[0]}
}`,
	} {
		if fakesIn(t, body)[0].standInFields() == nil {
			t.Errorf("the predicate missed %s:\n%s", name, body)
		}
	}
	for name, body := range map[string]string{
		"a recording fake": `type tx struct{ sent []string; args [][]any; answer []any }
func (s *tx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	s.sent = append(s.sent, sql)
	s.args = append(s.args, args)
	return pgconn.CommandTag{}, nil
}
func (s *tx) QueryRow(context.Context, string, ...any) pgx.Row { return row{s.answer} }`,
		"a recording beside a scripted answer in one assignment": `type tx struct{ sent []any; answer []any }
func (s *tx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	s.sent, s.answer = args, []any{"scripted"}
	return pgconn.CommandTag{}, nil
}
func (s *tx) QueryRow(context.Context, string, ...any) pgx.Row { return row{s.answer} }`,
		"a fake failing from the nth statement": `type tx struct{ sent []string; calls, failFrom int; err error }
func (s *tx) record(sql string) { s.sent = append(s.sent, sql); s.calls++ }
func (s *tx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	s.record(sql)
	return pgconn.CommandTag{}, nil
}
func (s *tx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	s.record(sql)
	if len(s.sent) >= s.failFrom || s.calls >= s.failFrom {
		return nil, s.err
	}
	return nil, nil
}`,
		"a wrapper that forwards to a real Tx": `type tx struct{ pgx.Tx; trace *trace }
func (s tx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return s.Tx.Exec(ctx, sql, args...)
}
func (s tx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	s.trace.record(sql, args)
	return s.Tx.Query(ctx, sql, args...)
}`,
		"a fake refusing what a pattern matches": `type tx struct{ refuse *regexp.Regexp; err error }
func (s *tx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if s.refuse.MatchString(sql) {
		return pgconn.CommandTag{}, s.err
	}
	return pgconn.CommandTag{}, nil
}
func (s *tx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	return row{err: s.err, refused: s.refuse.MatchString(sql)}
}`,
	} {
		if fields := fakesIn(t, body)[0].standInFields(); fields != nil {
			t.Errorf("the predicate called %s a stand-in over %v:\n%s", name, fields, body)
		}
	}
}

// fakesIn parses planted source as one package and answers its fakes.
func fakesIn(t *testing.T, body string) []fake {
	t.Helper()
	pkg := newFakePackage()
	pkg.add(parseGoSource(t, "package planted\n\n"+body+"\n").File)
	fakes := pkg.fakes()
	if len(fakes) != 1 {
		t.Fatalf("want the planted source to hold one fake, found %d:\n%s", len(fakes), body)
	}
	return fakes
}
