// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// A lane whose seam is written must be wired to it.
//
// The attention feed takes each optional lane as an interface, and nil is a
// legitimate value: it renders the lane ABSENT, which is the honest answer for
// an installation that genuinely cannot fill it. That makes an unwired lane
// indistinguishable from a deliberate one — the commitments lane sat nil for
// months after its writer landed, so every rep's own promises were missing from
// their queue and nothing failed.
//
// This reads the wiring itself rather than keeping a list beside it, so a lane
// that grows a seam and is never bound fails here instead of going quiet.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryLaneWithASeamIsWiredToIt fails when newAttentionServiceCapped passes nil
// for a lane whose seam type exists in this package.
//
// The corpus is derived from the seam types themselves — every `attention<Name>`
// struct in this package that satisfies a lane interface — so a new lane joins
// the check by being written, not by being remembered.
func TestEveryLaneWithASeamIsWiredToIt(t *testing.T) {
	files := composeSourceFiles(t)
	seams := seamTypeNames(files)
	if len(seams) == 0 {
		t.Fatal("found no attention seam types at all — the scan is looking in the wrong place, " +
			"which would report PASS on a tree where every lane was unwired")
	}
	wired := wiredSeamNames(t, files)

	for _, seam := range seams {
		if !wired[seam] {
			t.Errorf("%s is written but newAttentionServiceCapped does not pass it. A lane left nil "+
				"renders ABSENT, so the rows it would serve are silently missing rather than "+
				"reported as withheld. Wire it, or say in newAttentionServiceCapped why this "+
				"installation cannot fill it.", seam)
		}
	}
}

// TestEveryAttentionOptionIsCalled fails when the feed declares a With… option
// that newAttentionServiceCapped never calls.
//
// The test above derives its corpus from `attention<Name>` STRUCTS in this
// package — the right corpus for a lane whose seam is a struct literal, and
// blind to a dependency bound any other way. WithDealMoves takes a service built
// by a function call, so it has no struct to be counted, and deleting that one
// line would leave every test in the tree green while the deal rows on the queue
// silently lost their next step again.
//
// This corpus is the OPTIONS instead: every exported With… method on
// attention.Service. A new one joins by being written. The two overlap on most
// lanes, which is not waste — they fail on different mistakes, and this one sees
// exactly the shape the other cannot.
func TestEveryAttentionOptionIsCalled(t *testing.T) {
	options := attentionOptionNames(t)
	if len(options) == 0 {
		t.Fatal("found no With… options on attention.Service at all — the scan is looking in " +
			"the wrong place, which would report PASS on a tree where every option was dropped")
	}
	called := calledOptionNames(t, composeSourceFiles(t))

	for _, option := range options {
		if !called[option] {
			t.Errorf("attention.Service.%s is declared and newAttentionServiceCapped never calls it. "+
				"An unbound dependency renders its contribution ABSENT rather than failing, so "+
				"whatever it would add is silently missing. Call it, or say in newAttentionServiceCapped "+
				"why this installation cannot fill it.", option)
		}
	}
}

// attentionOptionNames collects the exported With… methods declared on
// attention.Service, read from that package's own source.
func attentionOptionNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("attention")
	if err != nil {
		t.Fatalf("reading the attention package directory: %v", err)
	}
	fset := token.NewFileSet()
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, parseErr := parser.ParseFile(fset, filepath.Join("attention", name), nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatalf("parsing %s: %v", name, parseErr)
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !strings.HasPrefix(fn.Name.Name, "With") {
				continue
			}
			if !fn.Name.IsExported() || !receiverIsService(fn.Recv) {
				continue
			}
			out = append(out, fn.Name.Name)
		}
	}
	return out
}

// receiverIsService reports whether a method hangs off *Service.
func receiverIsService(recv *ast.FieldList) bool {
	if len(recv.List) != 1 {
		return false
	}
	star, ok := recv.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	name, ok := star.X.(*ast.Ident)
	return ok && name.Name == "Service"
}

// calledOptionNames collects the With… methods newAttentionServiceCapped calls.
// It reads them by NAME rather than by argument shape: what matters here is that
// the option runs, not what it was handed.
func calledOptionNames(t *testing.T, files map[string]*ast.File) map[string]bool {
	t.Helper()
	called := map[string]bool{}
	found := false
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "newAttentionServiceCapped" || fn.Body == nil {
				return true
			}
			found = true
			ast.Inspect(fn.Body, func(inner ast.Node) bool {
				call, ok := inner.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok &&
					strings.HasPrefix(sel.Sel.Name, "With") {
					called[sel.Sel.Name] = true
				}
				return true
			})
			return false
		})
	}
	if !found {
		t.Fatal("newAttentionServiceCapped was not found; the scan would report every option uncalled")
	}
	return called
}

// composeSourceFiles parses the Go files of this package, keyed by file name so
// a caller can tell a test file from production wiring.
func composeSourceFiles(t *testing.T) map[string]*ast.File {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading the compose package directory: %v", err)
	}
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		parsed, parseErr := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatalf("parsing %s: %v", name, parseErr)
		}
		files[name] = parsed
	}
	if len(files) == 0 {
		t.Fatal("the compose package parsed to nothing; this test reads its own wiring")
	}
	return files
}

// seamTypeNames collects the `attention<Name>` structs declared in this package,
// skipping test files so a fixture cannot pose as a seam.
func seamTypeNames(files map[string]*ast.File) []string {
	var out []string
	for path, file := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok || !strings.HasPrefix(spec.Name.Name, "attention") {
				return true
			}
			if _, isStruct := spec.Type.(*ast.StructType); isStruct {
				out = append(out, spec.Name.Name)
			}
			return true
		})
	}
	return out
}

// wiredSeamNames collects the struct types passed as ARGUMENTS to a binding
// call inside newAttentionServiceCapped.
//
// Two calls bind a lane: attention.NewService takes the required ones directly,
// and the optional ones arrive through a With<Lane> method chained off it.
// Arguments only, never any literal in the function body — a seam constructed
// into an unused variable is not a lane the service received, and counting it
// would let a lane be built beside the nil that was passed in its place, which
// is the exact defect this file exists to catch.
func wiredSeamNames(t *testing.T, files map[string]*ast.File) map[string]bool {
	t.Helper()
	wired := map[string]bool{}
	returns := constructorReturns(files)
	found := false
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "newAttentionServiceCapped" || fn.Body == nil {
				return true
			}
			found = true
			locals := localSeams(fn.Body, returns)
			ast.Inspect(fn.Body, func(inner ast.Node) bool {
				call, ok := inner.(*ast.CallExpr)
				if !ok || !bindsALane(call.Fun) {
					return true
				}
				for _, arg := range call.Args {
					if name, ok := seamNameOf(arg, returns); ok {
						wired[name] = true
					}
					if ident, ok := arg.(*ast.Ident); ok && locals[ident.Name] != "" {
						wired[locals[ident.Name]] = true
					}
				}
				return true
			})
			return false
		})
	}
	if !found {
		t.Fatal("newAttentionServiceCapped was not found; the scan would report every lane unwired")
	}
	if len(wired) == 0 {
		t.Fatal("no lane was read out of the binding calls — attention.NewService was renamed " +
			"or reshaped, and this scan would report every lane unwired")
	}
	return wired
}

// seamNameOf reads the seam type out of one argument of a binding call.
//
// Two spellings reach the feed, and the scan has to see both. A struct
// literal (`attentionNotices{…}`) names its type outright. A constructor
// (`newAttentionNames(db)`) names it in the function, and a seam assembled
// by one used to be invisible here — the scan read PASS while the lane was
// as unwired as any nil, which is the under-recognition this whole file
// exists to prevent.
func seamNameOf(arg ast.Expr, returns map[string]string) (string, bool) {
	switch a := arg.(type) {
	case *ast.CompositeLit:
		if name, ok := a.Type.(*ast.Ident); ok {
			return name.Name, true
		}
	case *ast.CallExpr:
		fn, ok := a.Fun.(*ast.Ident)
		if !ok {
			return "", false
		}
		// What the constructor RETURNS, read off its declaration — not what
		// its name suggests. A `newAttentionNames` retargeted to return some
		// other Names implementation would still be named for the seam it no
		// longer builds, and crediting it by name would report the lane wired
		// to a seam production had stopped using.
		seam, declared := returns[fn.Name]
		return seam, declared
	}
	return "", false
}

// constructorReturns maps each package-local constructor to the bare type
// name it returns, for the one-result functions a lane can be built by. A
// constructor returning anything else — a pointer, an interface, two values —
// is deliberately absent, so the scan credits nothing it cannot read plainly.
func constructorReturns(files map[string]*ast.File) map[string]string {
	out := map[string]string{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Type.Results == nil {
				continue
			}
			if len(fn.Type.Results.List) != 1 {
				continue
			}
			if name, ok := fn.Type.Results.List[0].Type.(*ast.Ident); ok {
				out[fn.Name.Name] = name.Name
			}
		}
	}
	return out
}

// bindsALane recognises the two calls that hand a seam to the feed:
// attention.NewService and any With<Lane> method chained off it.
func bindsALane(fun ast.Expr) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if strings.HasPrefix(sel.Sel.Name, "With") {
		return true
	}
	if sel.Sel.Name != "NewService" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "attention"
}

// localSeams maps each local the body assigns a seam to. A seam built once and
// passed by name to two bindings is then credited like an inline one.
func localSeams(body *ast.BlockStmt, returns map[string]string) map[string]string {
	locals := map[string]string{}
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != len(assign.Rhs) {
			return true
		}
		for i, lhs := range assign.Lhs {
			ident, ok := lhs.(*ast.Ident)
			if !ok {
				continue
			}
			if name, ok := seamNameOf(assign.Rhs[i], returns); ok {
				locals[ident.Name] = name
			}
		}
		return true
	})
	return locals
}
