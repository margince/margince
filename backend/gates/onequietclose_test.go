// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// In the backend module, a function that takes only an io.Closer and returns nothing is
// declared once, in shared/kernel/closing. It cannot see an inline discard, a function
// literal, or a copy that takes a wider type.

import (
	"go/ast"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var quietCloseScope = gatekit.Scope{
	Roots:   []string{"internal/shared/kernel/closing"},
	Subject: func(_ string, file *ast.File) bool { return quietCloses(file) > 0 },
	Exempt:  gatekit.Waive(map[string]string{}),
}

func TestTheQuietCloseIsWrittenOnce(t *testing.T) {
	t.Parallel()
	declared := 0
	for _, inside := range quietCloseScope.Files(t) {
		declared += quietCloses(inside.File)
	}
	if declared != 1 {
		t.Errorf("shared/kernel/closing declares %d quiet closes, want 1", declared)
	}
}

func quietCloses(file *ast.File) int {
	qualifier, dotImported := gatekit.ImportedAs(file, "io")
	declared := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Type.Results.NumFields() != 0 || fn.Type.Params.NumFields() != 1 {
			continue
		}
		switch param := fn.Type.Params.List[0].Type.(type) {
		case *ast.SelectorExpr:
			if pkg, named := param.X.(*ast.Ident); named && qualifier != "" && pkg.Name == qualifier && param.Sel.Name == "Closer" {
				declared++
			}
		case *ast.Ident:
			if dotImported && param.Name == "Closer" {
				declared++
			}
		}
	}
	return declared
}

func TestTheQuietCloseCensusCountsEachDeclaration(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]int{
		`import "io"; func closeQuietly(c io.Closer) { _ = c.Close() }`:            1,
		`import stream "io"; func closeQuietly(c stream.Closer) { _ = c.Close() }`: 1,
		`import . "io"; func closeQuietly(c Closer) { _ = c.Close() }`:             1,
		`import "io"; func one(c io.Closer) {}; func two(c io.Closer) {}`:          2,
		`import "io"; func closeStream(c io.Closer) error { return c.Close() }`:    0,
		`import "io"; func keep(c io.Closer, name string) {}`:                      0,
		`import io "example.test/door"; func shut(d io.Closer) {}`:                 0,
	} {
		if got := quietCloses(parseGateFixture(t, "package p; "+src)); got != want {
			t.Errorf("quietCloses = %d, want %d for:\n%s", got, want, src)
		}
	}
}
