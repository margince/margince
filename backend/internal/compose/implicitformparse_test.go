// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// A form reader of net/http parses a form nobody parsed yet, under a threshold
// of its own, and then nothing removes the temporary files.

import (
	"fmt"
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

var implicitFormReaders = []string{"FormFile", "FormValue", "PostFormValue"}

const (
	streamedFormRead = "ReadForm"
	formCleanup      = "RemoveAll"
)

type formReads struct {
	files   []*ast.File
	parsers []string
	visits  map[*ast.FuncDecl]bool
}

// problems reports each function whose form reader may parse, and how many
// functions read a form at all. A variable that holds a function counts as one.
func (p formReads) problems() (problems []string, readers int) {
	p.visits = map[*ast.FuncDecl]bool{}
	for _, file := range p.files {
		for _, decl := range file.Decls {
			var name string
			switch d := decl.(type) {
			case *ast.FuncDecl:
				name = d.Name.Name
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				name = "a package variable"
			}
			if reader := firstNamed(decl, implicitFormReaders); reader != token.NoPos {
				readers++
				if !p.parsedBefore(decl, reader) {
					problems = append(problems, name+" reads a form that no upload parser read before it, so net/http parses it "+
						"and nothing removes the temporary files — call httperr.ParseUpload first")
				}
			}
			if firstNamed(decl, []string{streamedFormRead}) != token.NoPos {
				readers++
				if !removesForm(decl) {
					problems = append(problems, fmt.Sprintf("%s calls %s and never the form's %s, so its temporary files stay",
						name, streamedFormRead, formCleanup))
				}
			}
		}
	}
	return problems, readers
}

// parsedBefore reports whether a form is parsed ahead of at in decl: by decl
// itself, or ahead of each use of that function in its package.
func (p formReads) parsedBefore(decl ast.Decl, at token.Pos) bool {
	if parse := firstNamed(decl, p.parsers); parse != token.NoPos && parse < at {
		return true
	}
	fn, isFunc := decl.(*ast.FuncDecl)
	if !isFunc || fn.Name.IsExported() || p.visits[fn] {
		return false
	}
	p.visits[fn] = true
	defer delete(p.visits, fn)
	uses := 0
	for _, file := range p.files {
		for _, user := range file.Decls {
			for _, use := range usesOf(user, fn.Name) {
				uses++
				if !p.parsedBefore(user, use) {
					return false
				}
			}
		}
	}
	return uses > 0
}

func usesOf(node ast.Node, name *ast.Ident) []token.Pos {
	var uses []token.Pos
	ast.Inspect(node, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok && ident != name && ident.Name == name.Name {
			uses = append(uses, ident.Pos())
		}
		return true
	})
	return uses
}

func firstNamed(node ast.Node, names []string) token.Pos {
	at := token.NoPos
	ast.Inspect(node, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok && at == token.NoPos && slices.Contains(names, ident.Name) {
			at = ident.Pos()
		}
		return at == token.NoPos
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

func TestNoHandlerLeavesAFormParseToNetHTTP(t *testing.T) {
	names := append([]string{streamedFormRead}, implicitFormReaders...)
	reading := map[string]bool{}
	sources := map[string][]string{}
	err := gatekit.WalkDir(gatekit.ModuleRoot(t), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
			return nil
		}
		dir := filepath.Dir(path)
		sources[dir] = append(sources[dir], path)
		if !reading[dir] {
			file, err := gatekit.ParseFile(path, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			reading[dir] = firstNamed(file, names) != token.NoPos
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the backend tree: %v", err)
	}
	total := 0
	for dir := range reading {
		if !reading[dir] {
			continue
		}
		judged := formReads{parsers: gatekit.UploadParsers(t)}
		for _, path := range sources[dir] {
			file, err := gatekit.ParseFile(path, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			judged.files = append(judged.files, file)
		}
		problems, readers := judged.problems()
		total += readers
		for _, problem := range problems {
			t.Errorf("%s: %s", dir, problem)
		}
	}
	sites, _ := parseSitesAndMarkers(t)
	if total < len(sites) {
		t.Errorf("found %d functions that read a form and %d files that parse one: the walk no longer sees the readers", total, len(sites))
	}
}

func TestAPlantedImplicitFormParseIsFound(t *testing.T) {
	const helper = "remove, err := httperr.ParseUpload(w, r, 1, 1)\n"
	for name, tc := range map[string]struct {
		source string
		fine   bool
	}{
		"FormFile alone":            {source: `func H(w W, r *R) { r.FormFile("file") }`},
		"FormValue alone":           {source: `func H(w W, r *R) { r.FormValue("kind") }`},
		"PostFormValue alone":       {source: `func H(w W, r *R) { r.PostFormValue("kind") }`},
		"a reader as a value":       {source: `func H(w W, r *R) { read := r.FormValue; read("kind") }`},
		"a reader on a copy":        {source: `func H(w W, r *R) { r.WithContext(ctx).FormFile("file") }`},
		"a reader ahead of parsing": {source: "func H(w W, r *R) { r.FormValue(\"kind\")\n" + helper + "}"},
		"a reader after parsing":    {source: "func H(w W, r *R) { " + helper + "r.FormFile(\"file\") }", fine: true},
		"a streamed form kept":      {source: `func H(w W, r *R) { reader, _ := r.MultipartReader(); form, _ := reader.ReadForm(1); os.RemoveAll(dir) }`},
		"a streamed form removed":   {source: `func H(w W, r *R) { form, _ := reader.ReadForm(1); defer func() { form.RemoveAll() }() }`, fine: true},
		"a reader whose caller parsed": {
			source: "func H(w W, r *R) { " + helper + "flag(r) }\nfunc flag(r *R) { r.FormValue(\"flag\") }", fine: true,
		},
		"a reader two calls below the parse": {
			source: "func H(w W, r *R) { " + helper + "flags(r) }\nfunc flags(r *R) { flag(r) }\nfunc flag(r *R) { r.FormValue(\"flag\") }", fine: true,
		},
		"a reader with one caller that did not parse": {
			source: "func H(w W, r *R) { " + helper + "flag(r) }\nfunc G(w W, r *R) { flag(r) }\nfunc flag(r *R) { r.FormValue(\"flag\") }",
		},
		"a reader called ahead of the parse": {
			source: "func H(w W, r *R) { flag(r)\n" + helper + "}\nfunc flag(r *R) { r.FormValue(\"flag\") }",
		},
		"a reader registered as a handler": {source: "var routes = []any{serve}\nfunc serve(w W, r *R) { r.FormValue(\"kind\") }"},
		"a reader in a variable":           {source: `var serve = func(w W, r *R) { r.FormValue("kind") }`},
		"a reader nothing calls":           {source: `func serve(w W, r *R) { r.FormValue("kind") }`},
		"a reader that calls itself":       {source: `func serve(w W, r *R) { r.FormValue("kind"); serve(w, r) }`},
	} {
		t.Run(name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "probe.go", "package p\n"+tc.source, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			judged := formReads{files: []*ast.File{file}, parsers: gatekit.UploadParsers(t)}
			problems, readers := judged.problems()
			if readers != 1 {
				t.Errorf("found %d functions that read a form, want 1", readers)
			}
			if (len(problems) == 0) != tc.fine {
				t.Errorf("problems %v, want none: %t", problems, tc.fine)
			}
		})
	}
}
