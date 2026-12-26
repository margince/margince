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
		if group.Pos() < file.Package && strings.Contains(group.Text(), "go:build") {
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
				if s.Name != nil && s.Name.Name == "_" {
					spans = append(spans, whole(spanBoot, "", s))
				}
			case *ast.TypeSpec:
				spans = append(spans, whole(spanName, pkgDir+"."+s.Name.Name, s))
			case *ast.ValueSpec:
				spans = append(spans, valueSpans(pkgDir, d, s, whole)...)
			}
		}
		return spans
	}
	return nil
}

// valueSpans names each constant or variable of one spec. A constant counts as
// its whole block, because iota numbers it by its place there.
func valueSpans(pkgDir string, d *ast.GenDecl, s *ast.ValueSpec, whole func(spanKind, string, ast.Node) span) []span {
	var spans []span
	for _, ident := range s.Names {
		switch {
		case ident.Name == "_":
			spans = append(spans, whole(spanBoot, "", s))
		case d.Tok == token.CONST:
			spans = append(spans, whole(spanName, pkgDir+"."+ident.Name, d))
		default:
			spans = append(spans, whole(spanName, pkgDir+"."+ident.Name, s))
		}
	}
	return spans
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
