// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// A UUIDv7 begins with its millisecond timestamp. Its first eight hex digits
// change only every 65 s, so ids.NewV7().String()[:8] is the same text for a
// whole minute. A test that names a record with it collides with its own
// repeat, or with a parallel test, on any unique column. The random part is
// the tail: ids.NewV7().String()[24:].

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// uuidPrefixFileFloor and uuidV7StringFloor are below what the walk reads
// today. A walk that stopped reading, or a matcher that stopped seeing the
// call, fails here instead of reporting no prefix.
const uuidPrefixFileFloor, uuidV7StringFloor = 5000, 500

func TestNoCodeTakesTheTimestampPrefixOfAUUIDv7AsAUniqueName(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	files, calls := 0, 0
	for _, root := range []string{"internal", "cmd", "pkg"} {
		err := gatekit.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_gen.go") {
				return err
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			files++
			found, prefixes := uuidV7Prefixes(file)
			calls += found
			for _, at := range prefixes {
				t.Errorf("%s takes the first characters of a UUIDv7, which repeat for 65 s; "+
					"use the random tail, ids.NewV7().String()[24:]", fset.Position(at))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	if files < uuidPrefixFileFloor || calls < uuidV7StringFloor {
		t.Fatalf("read %d Go files and %d NewV7().String() calls, want at least %d and %d: "+
			"the walk or the matcher is broken, not the tree", files, calls, uuidPrefixFileFloor, uuidV7StringFloor)
	}
}

func TestTheUUIDv7PrefixMatcherSeesEveryPrefixAndNoTail(t *testing.T) {
	t.Parallel()
	src := `package p
var (
	a = ids.NewV7().String()[:8]
	b = NewV7().String()[0:12]
	c = ids.NewV7().String()[24:]
	d = ids.NewV7().String()
	e = other().String()[:8]
)`
	file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	calls, prefixes := uuidV7Prefixes(file)
	if calls != 4 || len(prefixes) != 2 {
		t.Fatalf("saw %d NewV7().String() calls and %d prefixes, want 4 and 2", calls, len(prefixes))
	}
}

// uuidV7Prefixes counts file's NewV7().String() calls and returns each slice
// of one that keeps its start, where the timestamp is.
func uuidV7Prefixes(file *ast.File) (calls int, prefixes []token.Pos) {
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isUUIDv7String(call) {
			calls++
		}
		slice, ok := n.(*ast.SliceExpr)
		if !ok || slice.High == nil {
			return true
		}
		call, ok := slice.X.(*ast.CallExpr)
		if !ok || !isUUIDv7String(call) {
			return true
		}
		if low, ok := slice.Low.(*ast.BasicLit); slice.Low == nil || ok && low.Value == "0" {
			prefixes = append(prefixes, slice.Pos())
		}
		return true
	})
	return calls, prefixes
}

// isUUIDv7String reports whether call is NewV7().String(), qualified or not.
func isUUIDv7String(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "String" {
		return false
	}
	inner, ok := sel.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	switch fun := inner.Fun.(type) {
	case *ast.Ident:
		return fun.Name == "NewV7"
	case *ast.SelectorExpr:
		return fun.Sel.Name == "NewV7"
	}
	return false
}
