// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gatekit

import (
	"go/ast"
	"go/parser"
	"path/filepath"
	"slices"
	"testing"
)

// UploadParserFile holds the functions a handler parses an upload through, as a
// path from the module root.
const UploadParserFile = "internal/platform/httperr/multipart.go"

// uploadParserFloor is one bounded parser and one for a body the chassis bounds.
const uploadParserFloor = 2

// UploadParsers names the exported functions of UploadParserFile that parse a
// multipart form, themselves or through one another.
func UploadParsers(t testing.TB) []string {
	t.Helper()
	file, err := ParseFile(filepath.Join(ModuleRoot(t), filepath.FromSlash(UploadParserFile)), parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("reading the upload parsers: %v", err)
	}
	parsers := uploadParsersIn(file)
	if len(parsers) < uploadParserFloor {
		t.Fatalf("%s holds the upload parsers %v, under the %d a gate over uploads needs", UploadParserFile, parsers, uploadParserFloor)
	}
	return parsers
}

func uploadParsersIn(file *ast.File) []string {
	reach := []string{"ParseMultipartForm"}
	var exported []string
	for grown := true; grown; {
		grown = false
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || slices.Contains(reach, fn.Name.Name) || !namesAny(fn.Body, reach) {
				continue
			}
			reach, grown = append(reach, fn.Name.Name), true
			if fn.Name.IsExported() {
				exported = append(exported, fn.Name.Name)
			}
		}
	}
	slices.Sort(exported)
	return exported
}

func namesAny(node ast.Node, names []string) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok && slices.Contains(names, ident.Name) {
			found = true
		}
		return !found
	})
	return found
}
