// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// span is one top-level declaration of a production file and the lines it
// covers. kind says what a change to it reaches.
type span struct {
	kind        spanKind
	key         string
	first, last int
}

type spanKind int

const (
	// spanFunc is a function or method: a change reaches the tests that ran it.
	spanFunc spanKind = iota
	// spanName is a type, constant or variable: a change reaches the tests that
	// ran a function naming it.
	spanName
	// spanBoot runs when a binary starts, whoever calls it: an init function, a
	// blank variable, a blank import or the build constraint. A change reaches
	// every test whose binary links the package.
	spanBoot
	// spanImport is an import a function of the file may call through. A change
	// counts as a change to every function of the file.
	spanImport
)

// fileSpans parses one production file of the package in pkgDir.
func fileSpans(pkgDir, filename string, src []byte) ([]span, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	line := func(pos token.Pos) int { return fset.Position(pos).Line }
	var spans []span
	for _, group := range file.Comments {
		if group.Pos() < file.Package && isBuildLine(group) {
			spans = append(spans, span{kind: spanBoot, first: line(group.Pos()), last: line(group.End())})
		}
	}
	for _, decl := range file.Decls {
		spans = append(spans, declSpans(pkgDir, decl, line)...)
	}
	return spans, nil
}

func declSpans(pkgDir string, decl ast.Decl, line func(token.Pos) int) []span {
	whole := func(kind spanKind, key string, node ast.Node) span {
		return span{kind: kind, key: key, first: line(node.Pos()), last: line(node.End())}
	}
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil && d.Name.Name == "init" {
			return []span{whole(spanBoot, "", d)}
		}
		return []span{whole(spanFunc, funcKey(pkgDir, d), d)}
	case *ast.GenDecl:
		var spans []span
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.ImportSpec:
				kind := spanImport
				if s.Name != nil && s.Name.Name == "_" {
					kind = spanBoot
				}
				spans = append(spans, whole(kind, "", s))
			case *ast.TypeSpec:
				spans = append(spans, whole(spanName, pkgDir+"."+s.Name.Name, s))
			case *ast.ValueSpec:
				spans = append(spans, valueSpans(pkgDir, d, s, line, whole)...)
			}
		}
		return spans
	}
	return nil
}

// valueSpans names each constant or variable of one spec. A constant counts as
// its whole block, because iota numbers it by its place there. A variable
// starts at its `//go:embed` line, which says what fills it.
func valueSpans(pkgDir string, d *ast.GenDecl, s *ast.ValueSpec, line func(token.Pos) int, whole func(spanKind, string, ast.Node) span) []span {
	var spans []span
	for _, ident := range s.Names {
		switch {
		case ident.Name == "_":
			spans = append(spans, whole(spanBoot, "", s))
		case d.Tok == token.CONST:
			spans = append(spans, whole(spanName, pkgDir+"."+ident.Name, d))
		default:
			v := whole(spanName, pkgDir+"."+ident.Name, s)
			if doc := specDoc(d, s); len(embedPatterns(doc)) > 0 {
				v.first = line(doc.Pos())
			}
			spans = append(spans, v)
		}
	}
	return spans
}

// specDoc is the comment above one spec: its own, or its declaration's when
// the declaration holds that spec alone.
func specDoc(d *ast.GenDecl, s *ast.ValueSpec) *ast.CommentGroup {
	if s.Doc != nil || len(d.Specs) != 1 {
		return s.Doc
	}
	return d.Doc
}

// isBuildLine reads the raw comments: CommentGroup.Text drops directives.
func isBuildLine(group *ast.CommentGroup) bool {
	for _, c := range group.List {
		if strings.HasPrefix(c.Text, "//go:build") {
			return true
		}
	}
	return false
}

// removesBoot says whether a removed line held start-up code: an init
// function, a blank variable or import, or a build line. Its span is gone from
// the new side, so only the removed text shows it.
func removesBoot(removed string) bool {
	text := strings.TrimSpace(removed)
	return strings.HasPrefix(text, "func init(") || strings.HasPrefix(text, "var _ ") ||
		strings.HasPrefix(text, "_ \"") || strings.HasPrefix(text, "import _ ") ||
		strings.HasPrefix(text, "//go:build")
}

// funcKey names a function the way the map does. A method takes its
// receiver's type name, whatever its pointer or type parameters.
func funcKey(pkgDir string, fn *ast.FuncDecl) string {
	if fn.Recv != nil && len(fn.Recv.List) == 1 {
		return pkgDir + "." + receiverName(fn.Recv.List[0].Type) + "." + fn.Name.Name
	}
	return pkgDir + "." + fn.Name.Name
}

func receiverName(expr ast.Expr) string {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return "?"
		}
	}
}
