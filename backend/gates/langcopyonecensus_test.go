// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind claim H2

package gates

// One census reads every langcopy.Phrase table, and no owner walks its own.
//
// A private walk over one package's table is free to read less than the table
// holds: a struct field that is a map of phrases counted as one phrase, or
// skipped, certifies untranslated entries as translated. An under-reading
// census reports the same word, PASS, over a smaller subject, and no assertion
// fires to say so.
//
// langcopytest.Census is the answer, and its doc comment says it is the one
// census every langcopy.Phrase table calls. This is the test that fails when
// that stops being true.
//
// What this gate cannot see, stated because the claim it holds is narrower
// than the sentence a reader might take from it:
//
//   - A copy table that does not use langcopy.Phrase is not governed here.
//     A map[textlang.Lang]T table keeps its own walk, and
//     langcopylanguagetables_test.go holds that a test walks it.
//   - The private-walk arm recognises a reflect walk over textlang.Shipped. A
//     walk written some other way, such as a hand-listed switch over each
//     shipped language, is invisible to it.

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	langcopyImport     = "github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	langcopytestImport = langcopyImport + "/langcopytest"
	textlangImport     = "github.com/margince/margince/backend/internal/shared/kernel/textlang"

	// langcopyTree is the census's own home, swept past rather than judged: it
	// declares Phrase, and it is the one place a reflect walk over the shipped
	// languages belongs.
	langcopyTree = "internal/shared/kernel/langcopy"
)

// phraseTableFloor sits BELOW the number of packages that own a Phrase table
// today, so a walk that stopped reaching the tree fails here rather than
// certifying an empty corpus. Raise it only alongside evidence; it is a floor
// under a broken scan, not a count of the tree.
const phraseTableFloor = 4

// phraseOwner is one package that declares a langcopy.Phrase table: whether
// anything in it calls the shared census, and every file in it that walks the
// table itself.
type phraseOwner struct {
	certifiedBy string
	privateWalk []string
	pkg         *languagePackage
}

func TestOneCensusReadsEveryPhraseTable(t *testing.T) {
	t.Parallel()
	owners := phraseOwners(t)
	if len(owners) < phraseTableFloor {
		t.Fatalf("found %d package(s) declaring a langcopy.Phrase table, and there are at least %d — "+
			"this gate is reading a smaller tree than the one it judges, which passes exactly like a "+
			"clean one", len(owners), phraseTableFloor)
	}
	for _, dir := range slices.Sorted(maps.Keys(owners)) {
		if owners[dir].certifiedBy == "" {
			t.Errorf("%s declares a langcopy.Phrase table and no test there calls langcopytest.Census, "+
				"so nothing asserts the table is written in every shipped language. Go fills an omitted "+
				"field of a keyed literal with \"\", so an untranslated sentence goes MISSING from a card "+
				"rather than arriving in the wrong language", dir)
		}
	}
}

func TestNoPhraseTableOwnerWalksItsOwnTable(t *testing.T) {
	t.Parallel()
	owners := phraseOwners(t)
	for _, dir := range slices.Sorted(maps.Keys(owners)) {
		for _, path := range owners[dir].privateWalk {
			t.Errorf("%s reflects over textlang.Shipped, which is a second census of a table "+
				"langcopytest.Census already reads. Two censuses over one table are free to check "+
				"different subsets of it, and a private one is free to read less than the table holds. "+
				"Call langcopytest.Census(t, table) instead", path)
		}
	}
}

// TestTheCensusGateRecognisesAPrivateShippedWalk is the vacuity check.
//
// Both arms above pass by finding nothing, which is also what they do if
// References stops resolving a qualifier or the walk reads the wrong tree. So
// the predicates are shown the shape they are written for, a package's own
// reflect walk over textlang.Shipped, rather than only today's tree.
func TestTheCensusGateRecognisesAPrivateShippedWalk(t *testing.T) {
	t.Parallel()
	privateCensus := `package contactbrief

import (
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

var floor = struct{ Greeting langcopy.Phrase }{}

func TestEveryShippedLanguageWritesTheContactFloor(t *testing.T) {
	shape := reflect.TypeOf(floor)
	for _, lang := range textlang.Shipped {
		_ = shape.NumField()
		_ = lang
	}
}
`
	file, err := parser.ParseFile(token.NewFileSet(), "copy_test.go", privateCensus, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parsing the walk this gate was written to catch: %v", err)
	}
	if !declaresPhraseTable(file) {
		t.Error("the owner predicate no longer sees a file declaring a langcopy.Phrase table, " +
			"so this gate has no corpus and passes over every table in the tree")
	}
	if !walksShippedLanguages(file) {
		t.Error("the private-walk predicate no longer sees a reflect walk over textlang.Shipped, " +
			"which is the exact shape of the three censuses this one replaced")
	}
}

// declaresPhraseTable reports whether a file names langcopy.Phrase, which is
// what a copy table reads like after it has been migrated onto the shared type.
func declaresPhraseTable(file *ast.File) bool {
	return gatekit.References(file, langcopyImport, "Phrase")
}

// walksShippedLanguages reports whether a file reflects over the shipped
// languages: the shape every private census had, and the one thing an owner
// package has no reason to do once it calls the shared one.
func walksShippedLanguages(file *ast.File) bool {
	if !gatekit.References(file, textlangImport, "Shipped") {
		return false
	}
	return gatekit.References(file, "reflect", "TypeOf") ||
		gatekit.References(file, "reflect", "ValueOf")
}

// phraseOwners sweeps the module for packages declaring a langcopy.Phrase
// table and answers, per package, both questions the two arms ask.
//
// Keyed by DIRECTORY rather than by file, because the table and the test that
// certifies it are different files: copy.go declares the phrases and copy_test.go
// calls the census, and neither names what the other does.
func phraseOwners(t *testing.T) map[string]*phraseOwner {
	t.Helper()
	owners, err := sweptPhraseOwners()
	if err != nil {
		t.Fatalf("sweeping the module for langcopy.Phrase tables: %v", err)
	}
	return owners
}

// sweptPhraseOwners parses the module once for every test of this file, which
// only read what it answers.
var sweptPhraseOwners = sync.OnceValues(func() (map[string]*phraseOwner, error) {
	owners := map[string]*phraseOwner{}
	files := map[string][]*ast.File{}
	census := map[string]string{}
	walks := map[string][]string{}
	pkgs := map[string]*languagePackage{}

	err := gatekit.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		path = filepath.ToSlash(path)
		if entry.IsDir() {
			if unauthoredDir(entry.Name()) || gatekit.Under(path, langcopyTree) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := gatekit.ParseFile(path, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(path))
		files[dir] = append(files[dir], file)
		if pkgs[dir] == nil {
			pkgs[dir] = newLanguagePackage()
		}
		pkgs[dir].add(path, file)
		if gatekit.References(file, langcopytestImport, "Census") {
			census[dir] = path
		}
		if walksShippedLanguages(file) {
			walks[dir] = append(walks[dir], path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for dir, parsed := range files {
		if !slices.ContainsFunc(parsed, declaresPhraseTable) {
			continue
		}
		owners[dir] = &phraseOwner{certifiedBy: census[dir], privateWalk: walks[dir], pkg: pkgs[dir]}
	}
	return owners, nil
})

// A package certified by one table's census still ships every other table it
// declares, so each table must be passed to the census itself.
func TestEveryPhraseTableIsReadByTheCensus(t *testing.T) {
	t.Parallel()
	owners, tables := phraseOwners(t), 0
	for _, dir := range slices.Sorted(maps.Keys(owners)) {
		pkg := owners[dir].pkg
		scan := phraseTables(pkg)
		if scan.foundNothing() && slices.ContainsFunc(pkg.files, declaresPhraseTable) {
			t.Errorf("%s names langcopy.Phrase outside its tests, and the table scan finds no phrase literal or table "+
				"there: the scan passed over a table", dir)
		}
		tables += len(scan.tables)
		for _, name := range unreadPhraseTables(pkg, scan) {
			t.Errorf("%s is a langcopy.Phrase table that no test passes to langcopytest.Census, so nothing holds it "+
				"to every shipped language or to the style pages", scan.tables[name])
		}
	}
	if tables < len(owners) {
		t.Errorf("found %d phrase tables in %d packages that declare one", tables, len(owners))
	}
}

// unreadPhraseTables names the tables no test passes to the census. A relay is
// read once each table it passes on is; a name built from calls is no table.
func unreadPhraseTables(pkg *languagePackage, scan phraseScan) []string {
	held := pkg.heldFrom(scan.tables, wholeRoots(phraseCensusRoots(pkg), scan))
	unread := func(root string) bool { _, table := scan.tables[root]; return table && !held[root] }
	for grew := true; grew; {
		grew = false
		for name, roots := range scan.relays {
			if !held[name] && !slices.ContainsFunc(roots, unread) {
				held[name], grew = true, true
			}
		}
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(scan.tables)), func(name string) bool { return held[name] })
}

// phraseScan is what phraseTables finds. relays maps a name whose phrases all
// come from package tables to them. members and keys list a table's phrase members
// and string keys. A table init writes to lists no keys, since init may add some.
type phraseScan struct {
	tables   map[string]string
	relays   map[string][]string
	members  map[string][]string
	keys     map[string][]string
	literals int
}

// foundNothing reports a scan that read no phrase literal and no table. A package
// naming langcopy.Phrase shows that only when the scan passed over its table.
func (s phraseScan) foundNothing() bool {
	return s.literals == 0 && len(s.tables) == 0
}

// phraseTables maps each top-level name that spells a phrase literal to where it
// stands. A variable init assigns is built there, and a method by its name.
// A variable a call builds counts as well (callBuiltPhraseTables).
func phraseTables(pkg *languagePackage) phraseScan {
	reader := newPhraseReader(pkg.files)
	scan := phraseScan{
		tables: map[string]string{}, relays: map[string][]string{}, members: map[string][]string{}, keys: map[string][]string{},
	}
	spelled, grown := map[string]bool{}, map[string]bool{}
	for i, file := range pkg.files {
		qualifier, _ := gatekit.ImportedAs(file, langcopyImport)
		for _, decl := range file.Decls {
			for name, parts := range phraseParts(decl) {
				grown[name] = grown[name] || isInit(decl)
				reader.roots = map[string]bool{}
				for _, part := range parts {
					reader.local, reader.sources = declaredIn(part), localSources(part)
					if literal, isLiteral := part.(*ast.CompositeLit); isLiteral && len(parts) == 1 {
						scan.members[name] = reader.phraseMembers(literal.Type)
						if keys, known := stringKeys(literal); known {
							scan.keys[name] = keys
						}
					}
					ast.Inspect(part, func(node ast.Node) bool {
						literal, ok := node.(*ast.CompositeLit)
						if ok && literal.Type != nil && holdsPhrase(literal.Type, qualifier, reader.held) {
							scan.literals++
							spelled[name] = reader.literal(literal, nil) || spelled[name]
						}
						return true
					})
				}
				if spelled[name] || len(reader.roots) > 0 {
					scan.tables[name] = pkg.paths[i] + ": " + name
				}
				scan.relays[name] = append(scan.relays[name], slices.Sorted(maps.Keys(reader.roots))...)
			}
		}
	}
	maps.DeleteFunc(scan.relays, func(name string, roots []string) bool { return spelled[name] || len(roots) == 0 })
	maps.DeleteFunc(scan.keys, func(name string, _ []string) bool { return grown[name] })
	maps.Copy(scan.tables, callBuiltPhraseTables(pkg, scan))
	return scan
}

// stringKeys answers the keys of a literal whose every key is a string literal.
func stringKeys(literal *ast.CompositeLit) ([]string, bool) {
	var keys []string
	for _, element := range literal.Elts {
		pair, keyed := element.(*ast.KeyValueExpr)
		if !keyed {
			return nil, false
		}
		key, isString := pair.Key.(*ast.BasicLit)
		if !isString || key.Kind != token.STRING {
			return nil, false
		}
		unquoted, err := strconv.Unquote(key.Value)
		if err != nil {
			return nil, false
		}
		keys = append(keys, unquoted)
	}
	return keys, len(keys) > 0
}

// phraseParts is declParts, except that init builds each package variable it
// assigns, and a method is named Type.method.
func phraseParts(decl ast.Decl) map[string][]ast.Node {
	parts := map[string][]ast.Node{}
	if fn, ok := decl.(*ast.FuncDecl); ok && isInit(fn) && fn.Body != nil {
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if assign, isAssign := node.(*ast.AssignStmt); isAssign && assign.Tok == token.ASSIGN && len(assign.Lhs) == len(assign.Rhs) {
				for i, target := range assign.Lhs {
					if root := rootName(target); root != "" {
						parts[root] = append(parts[root], assign.Rhs[i])
					}
				}
			}
			return true
		})
		return parts
	}
	for name, part := range declParts(decl) {
		if fn, isFunc := decl.(*ast.FuncDecl); isFunc && fn.Recv != nil && len(fn.Recv.List) == 1 {
			name = namedTypeOf(fn.Recv.List[0].Type) + "." + name
		}
		parts[name] = append(parts[name], part.builds)
	}
	return parts
}

func isInit(decl ast.Decl) bool {
	fn, isFunc := decl.(*ast.FuncDecl)
	return isFunc && fn.Recv == nil && fn.Name.Name == "init"
}

func rootName(expr ast.Expr) string {
	for {
		switch e := ast.Unparen(expr).(type) {
		case *ast.IndexExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}

// phraseReader reads a literal by its type, so only a member holding a phrase is
// judged. A selector into a package table relays that table's phrase.
type phraseReader struct {
	held, qualifiers, packageNames, strings map[string]bool
	specs                                   map[string]*ast.TypeSpec
	local, roots                            map[string]bool
	sources                                 map[string][]ast.Expr
}

func newPhraseReader(files []*ast.File) *phraseReader {
	reader := &phraseReader{
		held: phraseTypes(files), qualifiers: map[string]bool{}, packageNames: map[string]bool{},
		strings: map[string]bool{}, specs: map[string]*ast.TypeSpec{},
	}
	for _, file := range files {
		if qualifier, _ := gatekit.ImportedAs(file, langcopyImport); qualifier != "" {
			reader.qualifiers[qualifier] = true
		}
		for _, spec := range topLevelTypeSpecs(file) {
			reader.specs[spec.Name.Name] = spec
		}
		for _, decl := range file.Decls {
			for name := range declParts(decl) {
				reader.packageNames[name] = true
			}
			reader.markStrings(decl)
		}
	}
	return reader
}

// markStrings notes each package constant, and each variable that is a string.
func (r *phraseReader) markStrings(decl ast.Decl) {
	gen, ok := decl.(*ast.GenDecl)
	if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
		return
	}
	for _, spec := range gen.Specs {
		value, isValue := spec.(*ast.ValueSpec)
		for i := 0; isValue && i < len(value.Names); i++ {
			text, isLiteral := ast.Expr(nil), false
			if i < len(value.Values) {
				text = value.Values[i]
			}
			if literal, ok := text.(*ast.BasicLit); ok {
				isLiteral = literal.Kind == token.STRING
			}
			typed, _ := value.Type.(*ast.Ident)
			if gen.Tok == token.CONST || isLiteral || (typed != nil && typed.Name == "string") {
				r.strings[value.Names[i].Name] = true
			}
		}
	}
}

// phraseMembers names the members of a struct type that hold a phrase.
func (r *phraseReader) phraseMembers(typ ast.Expr) []string {
	structType, ok := r.underlying(typ).(*ast.StructType)
	if !ok {
		return nil
	}
	var members []string
	for _, field := range structType.Fields.List {
		for _, name := range field.Names {
			if r.holds(field.Type) {
				members = append(members, name.Name)
			}
		}
	}
	return members
}

func (r *phraseReader) holds(typ ast.Expr) bool {
	for qualifier := range r.qualifiers {
		if holdsPhrase(typ, qualifier, r.held) {
			return true
		}
	}
	return holdsPhrase(typ, "", r.held)
}

// literal reports whether literal spells a phrase of its own. A literal with no
// elements is a zero value, and a struct entry that leaves out a phrase is unwritten.
func (r *phraseReader) literal(literal *ast.CompositeLit, typ ast.Expr) bool {
	if literal.Type != nil {
		typ = literal.Type
	}
	if len(literal.Elts) == 0 {
		return false
	}
	switch resolved := r.underlying(typ).(type) {
	case *ast.SelectorExpr:
		if x, ok := resolved.X.(*ast.Ident); ok && r.qualifiers[x.Name] && resolved.Sel.Name == "Phrase" {
			return r.entries(literal, nil)
		}
	case *ast.StructType:
		return r.structLiteral(literal, resolved)
	case *ast.MapType:
		return r.entries(literal, resolved.Value)
	case *ast.ArrayType:
		return r.entries(literal, resolved.Elt)
	}
	return !r.derivedPhrase(literal)
}

// entries reads the elements of literal as values of typ.
func (r *phraseReader) entries(literal *ast.CompositeLit, typ ast.Expr) bool {
	spells := false
	for _, element := range literal.Elts {
		if pair, keyed := element.(*ast.KeyValueExpr); keyed {
			element = pair.Value
		}
		spells = r.value(element, typ) || spells
	}
	return spells
}

func (r *phraseReader) structLiteral(literal *ast.CompositeLit, typ *ast.StructType) bool {
	var names []string
	types := map[string]ast.Expr{}
	for _, field := range typ.Fields.List {
		fieldNames := []string{embeddedFieldName(field.Type)}
		if len(field.Names) > 0 {
			fieldNames = nil
			for _, name := range field.Names {
				fieldNames = append(fieldNames, name.Name)
			}
		}
		for _, name := range fieldNames {
			names, types[name] = append(names, name), field.Type
		}
	}
	spells, given, givenPhrase := false, map[string]bool{}, false
	for i, element := range literal.Elts {
		name := ""
		if i < len(names) {
			name = names[i]
		}
		if pair, keyed := element.(*ast.KeyValueExpr); keyed {
			key, _ := pair.Key.(*ast.Ident)
			name, element = key.String(), pair.Value
		}
		given[name], givenPhrase = true, givenPhrase || r.holds(types[name])
		spells = r.value(element, types[name]) || spells
	}
	for _, name := range names {
		spells = spells || (givenPhrase && !given[name] && r.holds(types[name]))
	}
	return spells
}

// value reports whether expr, of type typ, spells a phrase. A constant or a local
// set from a string spells one; an empty literal there is written empty.
func (r *phraseReader) value(expr, typ ast.Expr) bool {
	if typ != nil && !r.holds(typ) {
		return false
	}
	root := expr
	for {
		switch e := ast.Unparen(root).(type) {
		case *ast.CompositeLit:
			if len(e.Elts) == 0 {
				return r.holds(cmp.Or(e.Type, typ))
			}
			return r.literal(e, typ)
		case *ast.CallExpr:
			return r.spellsString(e)
		case *ast.UnaryExpr:
			root = e.X
			continue
		case *ast.SelectorExpr:
			root = e.X
			continue
		case *ast.IndexExpr:
			root = e.X
			continue
		case *ast.Ident:
			if r.local[e.Name] {
				return slices.ContainsFunc(r.sources[e.Name], r.spellsIn)
			}
			if r.packageNames[e.Name] && !r.strings[e.Name] {
				r.roots[e.Name] = true
			}
			return r.strings[e.Name]
		}
		return true
	}
}

// spellsIn reports a string literal inside expr, a package string it names, or a
// local set from either. A selected name is a member, never a string of the package.
func (r *phraseReader) spellsIn(expr ast.Expr) bool { return r.spells(expr, map[string]bool{}) }

func (r *phraseReader) spells(expr ast.Node, seen map[string]bool) bool {
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.BasicLit:
			found = found || n.Kind == token.STRING
		case *ast.SelectorExpr:
			found = found || r.spells(n.X, seen)
			return false
		case *ast.Ident:
			switch {
			case !r.local[n.Name]:
				found = found || r.strings[n.Name]
			case !seen[n.Name]:
				seen[n.Name] = true
				found = found || slices.ContainsFunc(r.sources[n.Name], func(source ast.Expr) bool { return r.spells(source, seen) })
			}
		}
		return !found
	})
	return found
}

// underlying follows the package's named types to a type literal or a type of
// another package.
func (r *phraseReader) underlying(typ ast.Expr) ast.Expr {
	for range len(r.specs) + 1 {
		switch t := ast.Unparen(typ).(type) {
		case *ast.StarExpr:
			typ = t.X
		case *ast.Ident:
			if r.specs[t.Name] == nil {
				return t
			}
			typ = r.specs[t.Name].Type
		default:
			return t
		}
	}
	return nil
}

// derivedPhrase reports a literal whose every element is a call with no string
// argument. Its words are spelled where those calls read them.
func (r *phraseReader) derivedPhrase(literal *ast.CompositeLit) bool {
	for _, element := range literal.Elts {
		if pair, keyed := element.(*ast.KeyValueExpr); keyed {
			element = pair.Value
		}
		call, called := ast.Unparen(element).(*ast.CallExpr)
		if !called || r.spellsString(call) {
			return false
		}
	}
	return len(literal.Elts) > 0
}

// spellsString reports a string among a call's arguments, as spellsIn reads one,
// or in the body of a function literal it calls.
func (r *phraseReader) spellsString(call *ast.CallExpr) bool {
	if _, literal := call.Fun.(*ast.FuncLit); literal && r.spellsIn(call.Fun) {
		return true
	}
	return slices.ContainsFunc(call.Args, r.spellsIn)
}

// phraseTypes are the package's named types that hold a langcopy.Phrase, at any depth.
func phraseTypes(files []*ast.File) map[string]bool {
	held := map[string]bool{}
	for grew := true; grew; {
		grew = false
		for _, file := range files {
			qualifier, _ := gatekit.ImportedAs(file, langcopyImport)
			for _, spec := range topLevelTypeSpecs(file) {
				if !held[spec.Name.Name] && holdsPhrase(spec.Type, qualifier, held) {
					held[spec.Name.Name], grew = true, true
				}
			}
		}
	}
	return held
}

func holdsPhrase(typ ast.Expr, qualifier string, held map[string]bool) bool {
	found := false
	ast.Inspect(typ, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.SelectorExpr:
			x, ok := n.X.(*ast.Ident)
			found = found || (ok && qualifier != "" && x.Name == qualifier && n.Sel.Name == "Phrase")
			return false
		case *ast.Ident:
			found = found || held[n.Name]
		}
		return !found
	})
	return found
}

// TestThePhraseTableArmSeesEveryShapeOfTable is the vacuity check: each shape of
// table, relay, call-built phrase and zero value, read or unread.
func TestThePhraseTableArmSeesEveryShapeOfTable(t *testing.T) {
	t.Parallel()
	pkg := parsedLanguagePackage(t, phraseArmPlant())
	scan := phraseTables(pkg)
	want := []string{
		"Carried", "Narrow", "Outside", "Shelved", "Unrun", "Wide", "assigned", "box.said", "checked", "constArgs",
		"constructed", "covered", "duo.said", "emptied", "empty", "fromConst", "funcLit", "grown", "halves", "helped",
		"indexKey", "indexed", "keyed", "label", "late", "listed", "litArg", "localWord", "mentioned", "named", "optioned",
		"orphan", "others", "paired", "partly", "ranged", "read", "realArg", "relay", "relayUnread", "shadowArg", "shadowed",
		"shelfCopy.words", "spare", "splitBoth", "sprinted",
		"ta.said", "tableOf", "tb.said", "tc.said", "td.said", "tg.said", "unchecked", "unread", "untranslated", "valid",
		"viaBuilt", "voiced.words", "wholes",
	}
	if got := slices.Sorted(maps.Keys(scan.tables)); !slices.Equal(got, want) {
		t.Errorf("the arm read the phrase tables %v, want %v", got, want)
	}
	if got, want := scan.relays["relay"], []string{"named", "read"}; !slices.Equal(got, want) {
		t.Errorf("the arm reads relay as passing on %v, want %v", got, want)
	}
	want = []string{
		"Unrun", "Wide", "checked", "constArgs", "constructed", "emptied", "empty", "fromConst", "funcLit", "grown",
		"halves", "indexKey", "keyed", "label", "listed", "litArg", "localWord", "mentioned", "optioned", "orphan", "others",
		"paired", "partly", "ranged", "relayUnread", "shadowArg", "shadowed", "spare", "sprinted", "tb.said", "tc.said", "unchecked",
		"unread", "untranslated", "voiced.words",
	}
	if got := unreadPhraseTables(pkg, scan); !slices.Equal(got, want) {
		t.Errorf("the arm reports %v unread, want %v", got, want)
	}
	derived := parsedLanguagePackage(t, map[string]string{"copy.go": `package copy
import lc "github.com/margince/margince/backend/internal/shared/kernel/langcopy"
var built = lc.Phrase{En: copyOf(key), Vi: copyOf(key)}
`})
	if scan := phraseTables(derived); scan.literals != 1 || len(scan.tables) != 0 {
		t.Errorf("a package whose phrases are built from calls read %d literals and tables %v, want 1 and none",
			scan.literals, scan.tables)
	}
}

// phraseArmSource is the package the arm plant holds: every shape of phrase table the arm reads.
const phraseArmSource = `package copy
import (
	"fmt"
	lc "github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/contracts"
)
type labels struct{ Saved lc.Phrase }
type shelf map[string]labels
type reason struct {
	code  string
	kind  contracts.Kind
	said  lc.Phrase
}
type shelfCopy struct{}
type voiced struct{}
type ta struct{}
type tb struct{}
type pair struct{ A, B lc.Phrase }
type wrap struct {
	Code string
	Said lc.Phrase
}
const savedKey = "saved"
const savedEn = "Saved"
var optioned = map[string]lc.Phrase{"o": {En: "Optioned"}}
var keyed = map[string]lc.Phrase{"k": {En: "Keyed"}}
var indexKey = map[string]lc.Phrase{"x": {En: "Index key"}}
var halves = pair{A: lc.Phrase{En: "A"}, B: lc.Phrase{En: "B"}}
var wholes = pair{A: lc.Phrase{En: "A"}, B: lc.Phrase{En: "B"}}
var fromConst = map[string]lc.Phrase{"c": {En: savedEn}}
var orphan = map[string]lc.Phrase{"o": {En: "Orphan"}}
var Outside = map[string]lc.Phrase{"o": {En: "Outside"}}
var Unrun = map[string]lc.Phrase{"u": {En: "Unrun"}}
const savedVi = "Đã lưu"
var constArgs = labels{Saved: makePhrase(savedEn, savedVi)}
func makePhrase(english, vietnamese string) lc.Phrase { return lc.Phrase{En: english, Vi: vietnamese} }
var partly = map[string]lc.Phrase{"saved": {En: "Saved"}, "gone": {En: "Gone"}}
var covered = map[string]lc.Phrase{"a": {En: "A"}, "b": {En: "B"}}
var unchecked = map[string]lc.Phrase{"u": {En: "Unchecked"}}
var checked = map[string]lc.Phrase{"c": {En: "Checked"}}
type tc struct{}
type td struct{}
func (tc) said() lc.Phrase { return lc.Phrase{En: "Tc"} }
func (td) said() lc.Phrase { return lc.Phrase{En: "Td"} }
func newTD() td { return td{} }
type tg struct{}
func (tg) said[T any]() lc.Phrase { return lc.Phrase{En: "Tg"} }
type box[T any] struct{}
func (box[T]) said() lc.Phrase { return lc.Phrase{En: "Box"} }
func newBox[T any]() box[T] { return box[T]{} }
type duo[K, V any] struct{}
func (duo[K, V]) said() lc.Phrase { return lc.Phrase{En: "Duo"} }
func newDuo[K, V any]() duo[K, V] { return duo[K, V]{} }
func tableOf[T any]() lc.Phrase { return lc.Phrase{En: "Table of"} }
var ranged = map[string]lc.Phrase{"r": {En: "Ranged"}}
var splitBoth = map[string]lc.Phrase{"s": {En: "Split"}}
var shadowed = map[string]lc.Phrase{"a": {En: "Shadowed"}}
var grown = map[string]lc.Phrase{"saved": {En: "Saved"}}
func init() { grown["gone"] = lc.Phrase{En: "Gone"} }
var Wide = map[string]lc.Phrase{"a": {En: "A"}, "b": {En: "B"}}
var Narrow = map[string]lc.Phrase{"a": {En: "Narrow"}}
var Carried = map[string]lc.Phrase{"c": {En: "Carried"}}
var valid = map[string]lc.Phrase{"v": {En: "Valid"}}
var untranslated = map[string]lc.Phrase{"u": {En: "Untranslated"}}
var shadowArg = map[string]lc.Phrase{"s": {En: "Shadow"}}
var litArg = map[string]lc.Phrase{"l": {En: "Literal"}}
var realArg = map[string]lc.Phrase{"r": {En: "Real"}}
var others = []map[string]lc.Phrase{{"o": {En: "Other"}}}
var paired = map[string]lc.Phrase{"p": {En: "Paired"}}
var spare = map[string]lc.Phrase{"s": {En: "Spare"}}
var funcLit = lc.Phrase{En: func() string { return "Saved" }()}
var emptied = labels{Saved: lc.Phrase{}}
func (voiced) words() lc.Phrase { return lc.Phrase{En: "Voiced"} }
func (ta) said() lc.Phrase { return lc.Phrase{En: "Ta"} }
func (tb) said() lc.Phrase { return lc.Phrase{En: "Tb"} }
func localWord() lc.Phrase { s := "Saved"; return lc.Phrase{En: s} }
func wrapped() wrap { return wrap{Code: "c"} }
var read = map[string]lc.Phrase{"saved": {En: "Saved"}}
var unread = map[string]lc.Phrase{"low": {En: "Modelled range, low"}}
var named = labels{Saved: lc.Phrase{En: "Saved"}}
var Shelved = shelf{"a": {Saved: lc.Phrase{En: "Saved"}}}
var listed = []lc.Phrase{{En: "Saved"}}
var mentioned = map[string]lc.Phrase{"m": {En: "Mentioned"}}
var helped = map[string]lc.Phrase{"h": {En: "Helped"}}
var assigned = map[string]lc.Phrase{"a": {En: "Assigned"}}
var indexed = map[string]lc.Phrase{"i": {En: "Indexed"}}
var sprinted = labels{Saved: lc.Phrase{En: fmt.Sprint("Saved")}}
var constructed = labels{Saved: en("Saved", "Đã lưu")}
var empty = map[string]lc.Phrase{"e": {}}
var late map[string]lc.Phrase
func init() { late = map[string]lc.Phrase{"l": {En: "Late"}} }
func (shelfCopy) words() lc.Phrase { return lc.Phrase{En: "Saved"} }
func en(english, vietnamese string) lc.Phrase { return lc.Phrase{En: english, Vi: vietnamese} }
func label() lc.Phrase { return lc.Phrase{En: "Saved"} }
func relayed(code string) lc.Phrase { return lc.Phrase{En: copyOf(code), Vi: copyOf(code)} }
func relay(code string) []reason { return []reason{{code, contracts.KindA, named.Saved}, {"b", contracts.KindB, read["saved"]}} }
func relayUnread() labels { return labels{Saved: unread["low"]} }
func zero() (labels, error) { return labels{}, nil }
var built = labels{Saved: lc.Phrase{En: copyOf(keyFor(1))}}
func viaBuilt() labels { return labels{Saved: built.Saved} }
var count = map[string]int{"a": 1}
`

// phraseArmPlant is phraseArmSource with the tests that census its tables.
func phraseArmPlant() map[string]string {
	return map[string]string{
		"copy.go": phraseArmSource,
		"copy_test.go": `package copy
import "github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
func TestCopy(t *testing.T) { langcopytest.Census(t, read); check(t) }
func check(t *testing.T) { langcopytest.Census(t, named) }
func TestOther(t *testing.T) { langcopytest.EnglishText(t, "x", listed[0].En) }
func TestMention(t *testing.T) { langcopytest.Census(t, read); _ = len(mentioned) }
func censusOf(t *testing.T, words map[string]lc.Phrase) { langcopytest.Census(t, words) }
func TestHelped(t *testing.T) { censusOf(t, helped) }
func TestAssigned(t *testing.T) { words := assigned; langcopytest.Census(t, words) }
func TestIndexed(t *testing.T) { words := map[string]lc.Phrase{}; words["i"] = indexed["i"]; langcopytest.Census(t, words) }
func TestLate(t *testing.T) { langcopytest.Census(t, late) }
func TestMethod(t *testing.T) { langcopytest.Census(t, map[string]lc.Phrase{"w": shelfCopy{}.words()}) }
func TestOptions(t *testing.T) {
	langcopytest.Census(t, read, langcopytest.Limit(len(optioned)), langcopytest.OwnVoice(voiced{}.words().En))
}
func TestKeys(t *testing.T) {
	for k := range keyed {
		langcopytest.Census(t, map[string]lc.Phrase{k: read[k]})
		langcopytest.Census(t, entryOf(k))
	}
	langcopytest.Census(t, map[string]lc.Phrase{"x": read[keyOf(indexKey)]})
}
func TestMembers(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"a": halves.A})
	langcopytest.Census(t, map[string]lc.Phrase{"a": wholes.A, "b": wholes.B})
}
func unused(t *testing.T) { langcopytest.Census(t, orphan) }
func TestPair(t *testing.T) {
	words, _ := splitOf(paired)
	langcopytest.Census(t, words)
	kept, also := splitOf(splitBoth)
	langcopytest.Census(t, kept)
	langcopytest.Census(t, also)
	left, right := read, spare, read
	langcopytest.Census(t, left)
	_ = right
}
func TestReceiver(t *testing.T) { langcopytest.Census(t, map[string]lc.Phrase{"a": ta{}.said()}) }
func TestResultReceiver(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"d": newTD().said(), "c": unknownReceiver().said()})
}
func TestIndexCover(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"saved": partly["saved"]})
	langcopytest.Census(t, map[string]lc.Phrase{"a": covered["a"], "b": covered["b"]})
}
func TestReassigned(t *testing.T) {
	words := unchecked
	words = checked
	langcopytest.Census(t, words)
}
func TestGeneric(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"g": tg{}.said[int](), "b": newBox[int]().said()})
	langcopytest.Census(t, map[string]lc.Phrase{"d": newDuo[int, int]().said(), "t": tableOf[int]()})
}
func split(a, _ map[string]lc.Phrase) (map[string]lc.Phrase, map[string]lc.Phrase) { return a, a }
func pass(a map[string]lc.Phrase) map[string]lc.Phrase { { a := other; _ = a }; return other }
func passLit(a map[string]lc.Phrase) map[string]lc.Phrase { f := func(a T) T { return a }; return f(other) }
func passOn(a map[string]lc.Phrase) map[string]lc.Phrase { return a }
func TestPassed(t *testing.T) {
	langcopytest.Census(t, pass(shadowArg))
	langcopytest.Census(t, passLit(litArg))
	langcopytest.Census(t, passOn(realArg))
}
func TestSplitIgnored(t *testing.T) {
	first, second := split(valid, untranslated)
	langcopytest.Census(t, first)
	langcopytest.Census(t, second)
}
func TestShadow(t *testing.T) {
	shadowed := map[string]lc.Phrase{"a": {En: "Local"}}
	langcopytest.Census(t, map[string]lc.Phrase{"a": shadowed["a"]})
}
func TestGrown(t *testing.T) { langcopytest.Census(t, map[string]lc.Phrase{"saved": grown["saved"]}) }
func TestRangeReassigned(t *testing.T) {
	words := ranged
	for _, words = range others {
	}
	langcopytest.Census(t, words)
}
`,
		"external_test.go": `package copy_test
import (
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
	copy "github.com/margince/margince/backend/copy"
)
func TestShelf(t *testing.T) { langcopytest.Census(t, copy.Shelved) }
func TestAssignedOutside(t *testing.T) { words := copy.Outside; langcopytest.Census(t, words) }
func unrunOutside(t *testing.T) { langcopytest.Census(t, copy.Unrun) }
func checkOutside(t *testing.T, words map[string]lc.Phrase) { langcopytest.Census(t, words) }
func TestCarriedOutside(t *testing.T) { checkOutside(t, copy.Carried) }
func TestOutsideIndex(t *testing.T) {
	langcopytest.Census(t, map[string]lc.Phrase{"a": copy.Wide["a"], "n": copy.Narrow["a"]})
}
`,
	}
}

// A variable set from a call shows the scan no literal, so it is a table of its
// own. A call passed only tables relays them, and a call to a table is read there.
func TestAPhraseTableACallBuildsIsATable(t *testing.T) {
	t.Parallel()
	pkg := parsedLanguagePackage(t, map[string]string{"copy.go": `package copy
import (
	lc "github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"example.com/other"
)
type labels struct{ Saved lc.Phrase }
var read = map[string]lc.Phrase{"a": {En: "A"}}
var Built = build()
var Method = labels{}.built()
var late map[string]lc.Phrase
func init() { late = build() }
var Merged = merge(read, read)
var Spelled = spelled()
var Counted = count()
var Generic = buildOf[string]()
func buildOf[T any]() map[string]lc.Phrase { return other.Make() }
var Elsewhere = other.Make()
func build() map[string]lc.Phrase { return other.Make() }
func (labels) built() map[string]lc.Phrase { return other.Make() }
func merge(tables ...map[string]lc.Phrase) map[string]lc.Phrase { return other.Merge(tables) }
func spelled() lc.Phrase { return lc.Phrase{En: "Saved"} }
func count() int { return 1 }
`, "copy_test.go": `package copy
import "github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
func TestCopy(t *testing.T) { langcopytest.Census(t, read); langcopytest.Census(t, Built) }
`})
	scan := phraseTables(pkg)
	if got, want := slices.Sorted(maps.Keys(scan.tables)), []string{"Built", "Generic", "Method", "late", "read", "spelled"}; !slices.Equal(got, want) {
		t.Errorf("the arm read the phrase tables %v, want %v", got, want)
	}
	if got, want := unreadPhraseTables(pkg, scan), []string{"Generic", "Method", "late", "spelled"}; !slices.Equal(got, want) {
		t.Errorf("the arm reports %v unread, want %v", got, want)
	}
}

// A package whose one table a call builds shows the scan no literal, and the scan
// still finds it. A package naming the type and holding no table finds nothing.
func TestAScanThatFindsOnlyACallBuiltTableFoundATable(t *testing.T) {
	t.Parallel()
	const header = `package copy
import (
	lc "github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"example.com/other"
)
`
	built := parsedLanguagePackage(t, map[string]string{
		"copy.go": header + "var Built = build()\nfunc build() map[string]lc.Phrase { return other.Make() }\n",
		"copy_test.go": `package copy
import "github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
func TestCopy(t *testing.T) { langcopytest.Census(t, Built) }
`,
	})
	if scan := phraseTables(built); scan.foundNothing() || len(unreadPhraseTables(built, scan)) > 0 {
		t.Errorf("a censused table a call builds read %d literals and tables %v, want it found and read", scan.literals, scan.tables)
	}
	bare := parsedLanguagePackage(t, map[string]string{"copy.go": header + "var zero lc.Phrase\nvar _ = other.Make\n"})
	if scan := phraseTables(bare); !scan.foundNothing() {
		t.Errorf("a package holding no phrase table read %d literals and tables %v, want neither", scan.literals, scan.tables)
	}
}
