// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// Under internal/, a function that takes only an io.Closer and returns nothing is
// declared once, in shared/kernel/closing. It cannot see a copy that takes a wider type.

import (
	"go/ast"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var quietCloseScope = gatekit.Scope{
	Roots:   []string{"internal/shared/kernel/closing"},
	Subject: declaresAQuietClose,
	Exempt:  gatekit.Waive(map[string]string{}),
}

func TestTheQuietCloseIsWrittenOnce(t *testing.T) {
	t.Parallel()
	if inside := quietCloseScope.Files(t); len(inside) != 1 {
		t.Errorf("%d files in shared/kernel/closing declare a quiet close, want 1", len(inside))
	}
}

func declaresAQuietClose(_ string, file *ast.File) bool {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Type.Results.NumFields() != 0 || fn.Type.Params.NumFields() != 1 {
			continue
		}
		param, ok := fn.Type.Params.List[0].Type.(*ast.SelectorExpr)
		if !ok || param.Sel.Name != "Closer" {
			continue
		}
		if pkg, ok := param.X.(*ast.Ident); ok && pkg.Name == "io" {
			return true
		}
	}
	return false
}

func TestTheQuietCloseCensusSeesASecondCopy(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]bool{
		"package p\nfunc closeQuietly(c io.Closer) { _ = c.Close() }":         true,
		"package p\nfunc closeStream(c io.Closer) error { return c.Close() }": false,
		"package p\nfunc keep(c io.Closer, name string) {}":                   false,
	} {
		if got := declaresAQuietClose("x.go", parseGateFixture(t, src)); got != want {
			t.Errorf("declaresAQuietClose = %v, want %v for:\n%s", got, want, src)
		}
	}
}
