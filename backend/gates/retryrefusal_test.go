// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// A refusal that asks for the same request again is one a client can tell is
// temporary.
//
// An apperrors sentinel answers a settled code, such as 409 conflict. The MCP
// door wraps a settled code in "repeating it unchanged will be refused the same
// way". So a sentinel in text that asks for a retry tells an agent two things,
// and it trusts the first. Such a refusal is an httperr.WriteContention, or
// another fault whose code httperr.TransientCode counts. It also carries the
// Retry-After a sentinel cannot.
//
// Text that asks for a change or a decision first is a settled refusal. The gate
// leaves it alone, as in "reload and try again" or "wait for a human and retry".

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const apperrorsImport = "github.com/margince/margince/backend/internal/shared/apperrors"

var (
	asksForARetry = regexp.MustCompile(`(?i)\b(retry|try (it )?again|send it again|send the same|same (call|request) again|identical call)\b`)
	// A retry after a step that changes the request, or after someone decides, is
	// a settled refusal's advice.
	retryAfterAChange = regexp.MustCompile(`(?i)\b(reload|re-read|refresh|reopen|configure|wait for)\b[^;:]*\b(retry|try (it )?again)\b`)
)

// retrySentinelFloor is below the count of sentinel-wrapping fmt.Errorf calls
// the tree holds, so a scan that stops reading the tree fails instead of passing.
const retrySentinelFloor = 500

func TestNoRefusalWrapsASettledSentinelInARequestToRetry(t *testing.T) {
	t.Parallel()
	var findings []string
	wrapping := 0
	for _, root := range []string{filepath.Join(repoRoot, "backend", "internal"), filepath.Join(repoRoot, "backend", "pkg")} {
		err := gatekit.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := gatekit.ReadFile(path)
			if err != nil {
				return err
			}
			found, count, err := retryAskingSentinels(path, src)
			findings, wrapping = append(findings, found...), wrapping+count
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if wrapping < retrySentinelFloor {
		t.Fatalf("read %d fmt.Errorf calls wrapping an apperrors sentinel, under the floor of %d: "+
			"the scan has stopped reading the tree", wrapping, retrySentinelFloor)
	}
	for _, finding := range findings {
		t.Errorf("%s asks for the same request again but wraps a settled apperrors sentinel, so an agent "+
			"is told the retry will be refused. Return httperr.WriteContention, or another fault whose code "+
			"httperr.TransientCode counts.", finding)
	}
}

// retryAskingSentinels returns each fmt.Errorf in src that wraps an apperrors
// sentinel in a plain request to retry. It also counts every sentinel it wraps.
func retryAskingSentinels(path string, src []byte) (findings []string, wrapping int, err error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, 0, err
	}
	sentinels := importName(file, apperrorsImport)
	if sentinels == "" {
		return nil, 0, nil
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || !isPackageCall(call, "fmt", "Errorf") || len(call.Args) < 2 || !wrapsSentinel(call.Args[1:], sentinels) {
			return true
		}
		wrapping++
		if text, _ := gatekit.StringExpr(call.Args[0], nil, gatekit.FoldTotal); asksForARetry.MatchString(text) && !retryAfterAChange.MatchString(text) {
			findings = append(findings, fset.Position(call.Pos()).String())
		}
		return true
	})
	return findings, wrapping, nil
}

// importName is the name file refers to the package at path by, or "".
func importName(file *ast.File, path string) string {
	for _, spec := range file.Imports {
		if unquoted, err := strconv.Unquote(spec.Path.Value); err != nil || unquoted != path {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return filepath.Base(path)
	}
	return ""
}

func isPackageCall(call *ast.CallExpr, pkg, name string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	ident, ok := selector.X.(*ast.Ident)
	return ok && ident.Name == pkg && selector.Sel.Name == name
}

func wrapsSentinel(args []ast.Expr, sentinels string) bool {
	for _, arg := range args {
		selector, ok := arg.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		if ident, ok := selector.X.(*ast.Ident); ok && ident.Name == sentinels && strings.HasPrefix(selector.Sel.Name, "Err") {
			return true
		}
	}
	return false
}

func TestTheRetryScanFindsASentinelWrappedInARequestToRetry(t *testing.T) {
	t.Parallel()
	const head = "package p\n\nimport (\n\t\"fmt\"\n\tsettled \"" + apperrorsImport + "\"\n)\n\n"
	for source, want := range map[string]int{
		`var a = fmt.Errorf("the table is busy; retry: %w", settled.ErrConflict)`:                         1,
		`var a = fmt.Errorf("busy; " + "send the same request again: %w", settled.ErrConflict)`:           1,
		`var a = fmt.Errorf("the link changed meanwhile; reload and try again: %w", settled.ErrConflict)`: 0,
		`var a = fmt.Errorf("a field with this label exists: %w", settled.ErrConflict)`:                   0,
		`var a = fmt.Errorf("wait for a human and retry this exact call: %w", settled.ErrConflict)`:       0,
	} {
		found, wrapping, err := retryAskingSentinels("p.go", []byte(head+source+"\n"))
		if err != nil || wrapping != 1 || len(found) != want {
			t.Errorf("%s: found %v of %d wrapping calls (%v), want %d", source, found, wrapping, err, want)
		}
	}
}
