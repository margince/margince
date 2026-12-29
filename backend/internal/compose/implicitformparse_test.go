// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// A form reader of net/http parses a form nobody parsed yet, under a threshold
// of its own, and then nothing removes the temporary files.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	formFileReader   = "FormFile"
	streamedFormRead = "ReadForm"
	formCleanup      = "RemoveAll"
	// plainFormParse keeps a value reader from parsing, and not formFileReader.
	plainFormParse = "ParseForm"
)

var formValueReaders = []string{"FormValue", "PostFormValue"}

// implicitFormParseWaivers excuses a reader this gate cannot follow to its parse
// or its cleanup, as "<directory from the module root>:<function>".
var implicitFormParseWaivers = gatekit.Waive(map[string]string{})

type formReads struct {
	files   []*ast.File
	parsers []string
	visits  map[*ast.FuncDecl]bool
}

type formProblem struct{ function, detail string }

// problems reports each function whose form reader may leave temporary files,
// and how many functions read a form at all.
func (p formReads) problems() (problems []formProblem, readers int) {
	p.visits = map[*ast.FuncDecl]bool{}
	for _, file := range p.files {
		for _, decl := range file.Decls {
			name, holdsCode := codeName(decl)
			if !holdsCode {
				continue
			}
			part := firstNamed(decl, []string{formFileReader})
			value := firstNamed(decl, formValueReaders)
			streamed := firstNamed(decl, []string{streamedFormRead})
			if part.IsValid() || value.IsValid() || streamed.IsValid() {
				readers++
			}
			if part.IsValid() && !p.parsedBefore(decl, part, p.parsers) ||
				value.IsValid() && !p.parsedBefore(decl, value, append([]string{plainFormParse}, p.parsers...)) {
				problems = append(problems, formProblem{name, "reads a form that no upload parser read before it, so net/http parses it " +
					"and nothing removes the temporary files — call httperr.ParseUpload first"})
			}
			if streamed.IsValid() && !removesForm(decl) {
				problems = append(problems, formProblem{name, "calls " + streamedFormRead + " and never the form's " + formCleanup +
					", so its temporary files stay"})
			}
		}
	}
	return problems, readers
}

// codeName names a declaration that can hold a handler: a function, or a
// variable that is given one.
func codeName(decl ast.Decl) (string, bool) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Name.Name, true
	case *ast.GenDecl:
		if len(d.Specs) == 0 {
			return "", false
		}
		if spec, ok := d.Specs[0].(*ast.ValueSpec); ok && d.Tok == token.VAR {
			return spec.Names[0].Name, true
		}
	}
	return "", false
}

// parsedBefore reports whether one of parsers runs ahead of at: in decl itself,
// or ahead of each use of that function in its package.
func (p formReads) parsedBefore(decl ast.Decl, at token.Pos, parsers []string) bool {
	if parse := firstNamed(decl, parsers); parse.IsValid() && parse < at {
		return true
	}
	fn, isFunc := decl.(*ast.FuncDecl)
	if !isFunc || fn.Name.IsExported() || p.visits[fn] {
		return false
	}
	p.visits[fn] = true
	defer delete(p.visits, fn)
	used := false
	for _, file := range p.files {
		for _, user := range file.Decls {
			if user == decl {
				continue
			}
			for _, use := range usesOf(fn, file, user) {
				used = true
				if !p.parsedBefore(user, use, parsers) {
					return false
				}
			}
		}
	}
	return used
}

// usesOf finds the calls and function values of fn in one declaration of file. A
// method is matched by its name alone, because the tree carries no types.
func usesOf(fn *ast.FuncDecl, file *ast.File, user ast.Decl) []token.Pos {
	var uses []token.Pos
	var visit func(ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.KeyValueExpr:
			// The key names a field, never a function.
			ast.Inspect(n.Value, visit)
			return false
		case *ast.SelectorExpr:
			if fn.Recv != nil && n.Sel.Name == fn.Name.Name {
				uses = append(uses, n.Sel.Pos())
			}
		case *ast.Ident:
			named := fn.Recv == nil && n.Name == fn.Name.Name
			if named && (n.Obj != nil && n.Obj.Decl == fn || slices.Contains(file.Unresolved, n)) {
				uses = append(uses, n.Pos())
			}
		}
		return true
	}
	ast.Inspect(user, visit)
	return uses
}

func firstNamed(node ast.Node, names []string) token.Pos {
	at := token.NoPos
	ast.Inspect(node, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok && !at.IsValid() && slices.Contains(names, ident.Name) {
			at = ident.Pos()
		}
		return !at.IsValid()
	})
	return at
}

// removesForm looks for the method with no argument, which os.RemoveAll is not.
func removesForm(decl ast.Decl) bool {
	found := false
	ast.Inspect(decl, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 0 {
			if method, ok := call.Fun.(*ast.SelectorExpr); ok && method.Sel.Name == formCleanup {
				found = true
			}
		}
		return !found
	})
	return found
}

// packagesNaming parses each package of the module whose source holds one of the names.
func packagesNaming(t *testing.T, names []string) map[string][]*ast.File {
	t.Helper()
	packages := map[string][]*ast.File{}
	naming := map[string]bool{}
	err := gatekit.WalkDir(gatekit.ModuleRoot(t), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
			return nil
		}
		file, err := gatekit.ParseFile(path, 0)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		packages[dir] = append(packages[dir], file)
		naming[dir] = naming[dir] || firstNamed(file, names).IsValid()
		return nil
	})
	if err != nil {
		t.Fatalf("walking the backend tree: %v", err)
	}
	for dir := range packages {
		if !naming[dir] {
			delete(packages, dir)
		}
	}
	return packages
}

func TestNoHandlerLeavesAFormParseToNetHTTP(t *testing.T) {
	readers := map[string]int{}
	for dir, files := range packagesNaming(t, append([]string{formFileReader, streamedFormRead}, formValueReaders...)) {
		fromRoot, err := filepath.Rel(gatekit.ModuleRoot(t), dir)
		if err != nil {
			t.Fatal(err)
		}
		problems, found := formReads{files: files, parsers: gatekit.UploadParsers(t)}.problems()
		readers[dir] = found
		for _, problem := range problems {
			if key := filepath.ToSlash(fromRoot) + ":" + problem.function; !implicitFormParseWaivers.Waived(t, key) {
				t.Errorf("%s %s. A reader this gate cannot follow goes in implicitFormParseWaivers with its reason.", key, problem.detail)
			}
		}
	}
	sites, _ := parseSitesAndMarkers(t)
	for file := range sites {
		if readers[filepath.Dir(file)] == 0 {
			t.Errorf("%s parses an upload and no function beside it was seen to read a form, so this gate misses the readers", file)
		}
	}
	implicitFormParseWaivers.AssertAllMatched(t)
}

func TestAPlantedImplicitFormParseIsFound(t *testing.T) {
	const (
		helper = "remove, err := httperr.ParseUpload(w, r, 1, 1)\n"
		plain  = "err := r.ParseForm()\n"
		parsed = "func H(w W, r *R) { " + helper + "flag(r) }\n"
		flag   = "func flag(r *R) { r.FormValue(\"flag\") }\n"
	)
	for name, tc := range map[string]struct {
		source string
		fine   bool
	}{
		"FormFile alone":                       {source: `func H(w W, r *R) { r.FormFile("file") }`},
		"FormValue alone":                      {source: `func H(w W, r *R) { r.FormValue("kind") }`},
		"PostFormValue alone":                  {source: `func H(w W, r *R) { r.PostFormValue("kind") }`},
		"a reader as a value":                  {source: `func H(w W, r *R) { read := r.FormValue; read("kind") }`},
		"a reader on a copy":                   {source: `func H(w W, r *R) { r.WithContext(ctx).FormFile("file") }`},
		"a reader ahead of parsing":            {source: "func H(w W, r *R) { r.FormValue(\"kind\")\n" + helper + "}"},
		"a reader after parsing":               {source: "func H(w W, r *R) { " + helper + "r.FormFile(\"file\") }", fine: true},
		"FormValue after ParseForm":            {source: "func H(w W, r *R) { " + plain + "r.FormValue(\"kind\") }", fine: true},
		"PostFormValue after ParseForm":        {source: "func H(w W, r *R) { " + plain + "r.PostFormValue(\"kind\") }", fine: true},
		"FormFile after ParseForm":             {source: "func H(w W, r *R) { " + plain + "r.FormFile(\"file\") }"},
		"both readers after ParseForm":         {source: "func H(w W, r *R) { " + plain + "r.FormValue(\"kind\"); r.FormFile(\"file\") }"},
		"FormValue below a caller's ParseForm": {source: "func H(w W, r *R) { " + plain + "flag(r) }\n" + flag, fine: true},
		"a streamed form kept":                 {source: `func H(w W, r *R) { reader, _ := r.MultipartReader(); form, _ := reader.ReadForm(1); os.RemoveAll(dir) }`},
		"a streamed form removed":              {source: `func H(w W, r *R) { form, _ := reader.ReadForm(1); defer func() { form.RemoveAll() }() }`, fine: true},
		"a caller that parsed":                 {source: parsed + flag, fine: true},
		"two calls below the parse": {
			source: "func H(w W, r *R) { " + helper + "flags(r) }\nfunc flags(r *R) { flag(r) }\n" + flag, fine: true,
		},
		"a second caller that did not parse": {source: parsed + "func G(w W, r *R) { flag(r) }\n" + flag},
		"a caller ahead of its own parse":    {source: "func H(w W, r *R) { flag(r)\n" + helper + "}\n" + flag},
		"a method whose caller parsed": {
			source: "func (h T) H(w W, r *R) { " + helper + "h.flag(r) }\nfunc (h T) flag(r *R) { r.FormValue(\"flag\") }", fine: true,
		},
		"a method also handed on as a value": {
			source: "func (h T) H(w W, r *R) { " + helper + "h.flag(r) }\nfunc (h T) G() { route(h.flag) }\nfunc (h T) flag(r *R) { r.FormValue(\"flag\") }",
		},
		"a function also registered":          {source: "var routes = []any{flag}\n" + parsed + flag},
		"a function registered under its key": {source: "var routes = T{flag: flag}\n" + parsed + flag},
		"a variable, parameter or field of the same name": {
			source: "type T struct{ flag bool }\nvar t = T{flag: true}\nfunc G(flag bool) { use(flag, t.flag) }\n" +
				"func F() { flag := 1; use(flag) }\n" + parsed + flag, fine: true,
		},
		"a reader that also calls itself": {source: parsed + `func flag(r *R) { r.FormValue("flag"); flag(r) }`, fine: true},
		"a reader only itself calls":      {source: `func flag(r *R) { r.FormValue("flag"); flag(r) }`},
		"a reader nothing calls":          {source: flag},
		"a reader in a variable":          {source: `var serve = func(w W, r *R) { r.FormValue("kind") }`},
	} {
		t.Run(name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "probe.go", "package p\n"+tc.source, 0)
			if err != nil {
				t.Fatal(err)
			}
			problems, readers := formReads{files: []*ast.File{file}, parsers: gatekit.UploadParsers(t)}.problems()
			if readers != 1 {
				t.Errorf("found %d functions that read a form, want 1", readers)
			}
			if (len(problems) == 0) != tc.fine {
				t.Errorf("problems %v, want none: %t", problems, tc.fine)
			}
		})
	}
}

func TestAFormReaderAndItsCallerMayStandInTwoFiles(t *testing.T) {
	const caller = "package p\nfunc H(w W, r *R) { %sflag(r) }"
	reads := func(parse string) []formProblem {
		var files []*ast.File
		for _, source := range []string{strings.Replace(caller, "%s", parse, 1), `package p; func flag(r *R) { r.FormValue("flag") }`} {
			file, err := parser.ParseFile(token.NewFileSet(), "probe.go", source, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		problems, _ := formReads{files: files, parsers: gatekit.UploadParsers(t)}.problems()
		return problems
	}
	if problems := reads("httperr.ParseUpload(w, r, 1, 1); "); len(problems) != 0 {
		t.Errorf("a parse in the other file was not seen: %v", problems)
	}
	if problems := reads(""); len(problems) != 1 {
		t.Errorf("problems %v, want the reader whose caller did not parse", problems)
	}
}
