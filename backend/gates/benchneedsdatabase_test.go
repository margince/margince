// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind shape H2

package gates

// The `bench` tag means "needs a seeded database". The per-PR integration lane
// always leaves out `integration && bench` files, so a pure test there never
// runs on a PR.
// So a bench-tagged Test must reach a function that reads MARGINCE_TEST_DSN.
// The walk matches calls by bare function name across the module. It can
// over-reach when a pure test shares a name with a database helper. It does not
// miss a real path.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const testDSNEnv = "MARGINCE_TEST_DSN"

func TestEveryBenchTaggedTestReachesTheDatabase(t *testing.T) {
	t.Parallel()
	files := map[string]*ast.File{}
	err := gatekit.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return walkErr
		}
		file, err := gatekit.ParseFile(path, parser.ParseComments)
		if err != nil {
			return err
		}
		files[path] = file
		return nil
	})
	if err != nil {
		t.Fatalf("walking the module for Go files: %v", err)
	}

	pure, judged, err := benchTestsWithoutDatabase(files)
	if err != nil {
		t.Fatal(err)
	}
	if judged == 0 {
		t.Fatalf("no bench-tagged Test found in %d files; the scan no longer reads the tree (or the tag moved), "+
			"so it proves nothing", len(files))
	}
	for _, name := range pure {
		t.Errorf("%s is in a `integration && bench` file but never reaches the database, so no PR runs it. "+
			"Move it to a file with only the `integration` tag.", name)
	}
}

func TestABenchTestThatNeverReachesTheDatabaseIsFound(t *testing.T) {
	t.Parallel()
	sources := map[string]string{
		// The variable name is joined in, so the lane scan does not read this
		// fixture as a unit test that opens the database.
		"db.go": `package p
import "os"
func openDB() string { return os.Getenv("` + testDSNEnv + `") }
func seed() { openDB() }
const dsnName = "` + testDSNEnv + `"
func openByName() string { return os.Getenv(dsnName) }`,
		"a_bench_test.go": `//go:build integration && bench

package p
import "testing"
func TestSeeded(t *testing.T) { seed() }
func TestViaClosure(t *testing.T) { t.Run("x", func(t *testing.T) { openDB() }) }
func TestJudgeOnly(t *testing.T) { judge() }
func TestByName(t *testing.T) { openByName() }`,
		"b_test.go": `//go:build integration

package p
import "testing"
func TestOrdinary(t *testing.T) {}`,
		"judge.go": `package p
func judge() {}`,
	}
	files := map[string]*ast.File{}
	for name, src := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = file
	}
	pure, judged, err := benchTestsWithoutDatabase(files)
	if err != nil {
		t.Fatal(err)
	}
	if judged != 4 || len(pure) != 1 || !strings.Contains(pure[0], "TestJudgeOnly") {
		t.Errorf("judged %d bench tests, pure = %q; want 4 judged and only TestJudgeOnly pure", judged, pure)
	}
}

// benchTestsWithoutDatabase names every top-level Test in a bench-tagged file
// that reaches no function reading the test DSN, and counts the bench tests it
// judged.
func benchTestsWithoutDatabase(files map[string]*ast.File) (pure []string, judged int, err error) {
	calls := map[string]map[string]bool{}
	reaches := map[string]bool{}
	for _, file := range files {
		markDSNNames(file, reaches)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if calls[fn.Name.Name] == nil {
				calls[fn.Name.Name] = map[string]bool{}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.Ident:
					calls[fn.Name.Name][x.Name] = true
				case *ast.BasicLit:
					if s, err := strconv.Unquote(x.Value); err == nil && strings.Contains(s, testDSNEnv) {
						reaches[fn.Name.Name] = true
					}
				}
				return true
			})
		}
	}
	for changed := true; changed; {
		changed = false
		for name, callees := range calls {
			if reaches[name] {
				continue
			}
			for callee := range callees {
				if reaches[callee] {
					reaches[name], changed = true, true
					break
				}
			}
		}
	}
	for path, file := range files {
		bench, err := requiresBuildTag(file, benchTag)
		if err != nil {
			return nil, 0, err
		}
		if !bench || !strings.HasSuffix(path, "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			judged++
			if !reaches[fn.Name.Name] {
				pure = append(pure, path+": "+fn.Name.Name)
			}
		}
	}
	return pure, judged, nil
}

// markDSNNames marks each package-level constant or variable whose value names
// the test DSN, so a function that reads the DSN through it reaches the database.
func markDSNNames(file *ast.File, reaches map[string]bool) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range value.Names {
				if i < len(value.Values) && namesTestDSN(value.Values[i]) {
					reaches[name.Name] = true
				}
			}
		}
	}
}

func namesTestDSN(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok {
			if s, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(s, testDSNEnv) {
				found = true
			}
		}
		return !found
	})
	return found
}
