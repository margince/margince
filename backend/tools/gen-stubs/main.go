// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command gen-stubs regenerates internal/compose/stubs_gen.go from the
// ServerInterface in internal/contracts/api_gen.go: one explicit 501 stub
// per contract operation. The path defaults suit `make gen` (run from
// backend/); the go:generate directive in internal/compose passes them
// relative to that package dir.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"sort"
	"strconv"
	"strings"
)

var (
	srcPath = flag.String("src", "internal/contracts/api_gen.go", "generated contract source holding ServerInterface")
	outPath = flag.String("out", "internal/compose/stubs_gen.go", "stub file to write")
)

// contractsImport is the root contract package; its tag packages sit below it.
const contractsImport = "github.com/margince/margince/backend/internal/contracts"

// header is the fixed preamble of the generated file; everything below it
// is one stub per ServerInterface method, in interface declaration order.
const header = `// Code generated from internal/contracts/api_gen.go ServerInterface; DO NOT EDIT.
// Regenerate: make gen (tools/gen-stubs).

package compose

import (
	nethttp "net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
%s	"github.com/margince/margince/backend/internal/platform/httperr"
)

// stubs answers every crmcontracts.ServerInterface operation with an explicit
// 501: one stub per operation the contract declares.
//
// NOTHING EMBEDS IT. Server (server.go) implements the interface itself across
// its module handler embeds and carries its own compile-time assertion, so an
// operation with no real handler fails that assertion at build time — no
// request ever reaches a stub below.
type stubs struct{}

var _ crmcontracts.ServerInterface = stubs{}
`

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gen-stubs:", err)
		os.Exit(1)
	}
}

func run() error {
	iface, imports, err := serverInterface(*srcPath)
	if err != nil {
		return err
	}

	var body []string
	used := map[string]bool{}
	count := 0
	for _, m := range iface.Methods.List {
		ft, ok := m.Type.(*ast.FuncType)
		if !ok || len(m.Names) != 1 {
			continue
		}
		name := m.Names[0].Name
		var params []string
		for _, field := range ft.Params.List {
			typ := rewriteType(types.ExprString(field.Type))
			if qualifier, _, found := strings.Cut(strings.TrimLeft(typ, "*[]"), "."); found && imports[qualifier] != "" {
				used[qualifier] = true
			}
			for _, n := range field.Names {
				params = append(params, n.Name+" "+typ)
			}
		}
		body = append(body,
			fmt.Sprintf("func (stubs) %s(%s) {\n\thttperr.NotImplemented(w, r, %q)\n}\n", name, strings.Join(params, ", "), name))
		count++
	}

	lines := append([]string{fmt.Sprintf(header, tagImports(imports, used))}, body...)
	if err := os.WriteFile(*outPath, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return err
	}
	fmt.Printf("%d stubs generated\n", count)
	return nil
}

// tagImports spells the imports of the tag packages the stubs' parameters
// name, in the path order gofmt keeps.
func tagImports(imports map[string]string, used map[string]bool) string {
	names := make([]string, 0, len(used))
	for name := range used {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return imports[names[i]] < imports[names[j]] })
	var out strings.Builder
	for _, name := range names {
		fmt.Fprintf(&out, "\t%s %q\n", name, imports[name])
	}
	return out.String()
}

// serverInterface parses the generated contract package and returns the
// ServerInterface declaration — the authoritative list of operations — and
// the contract packages that file imports, by the name it gives each.
func serverInterface(path string) (*ast.InterfaceType, map[string]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, err
	}
	imports := map[string]string{}
	for _, spec := range file.Imports {
		importPath, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr == nil && spec.Name != nil && strings.HasPrefix(importPath, contractsImport+"/") {
			imports[spec.Name.Name] = importPath
		}
	}
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name.Name != "ServerInterface" {
				continue
			}
			if iface, ok := ts.Type.(*ast.InterfaceType); ok {
				return iface, imports, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%s: no ServerInterface declaration", path)
}

// rewriteType maps a type as spelled inside package contracts to how the
// generated compose file must spell it: net/http gets the nethttp alias
// (compose's own http import would shadow it) and every unqualified
// exported type is a contract type, qualified crmcontracts.
func rewriteType(t string) string {
	switch t {
	case "http.ResponseWriter":
		return "nethttp.ResponseWriter"
	case "*http.Request":
		return "*nethttp.Request"
	}
	if t != "" && t[0] >= 'A' && t[0] <= 'Z' && !strings.Contains(t, ".") {
		return "crmcontracts." + t
	}
	return t
}
