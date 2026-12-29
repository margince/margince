// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind reachability H2

package gates

// The integration build compiles compose's own test binary with the
// integration tag, and a tag only adds files: every untagged test file of the
// root package is compiled there too, though the lane never runs its tests.
// So an untagged test file there must declare something an integration-built
// file uses, directly or through another such file; the rest carry
// //go:build !integration and stay in the unit build.
//
// Use is matched by name. A name an integration test spells for something
// else keeps a file in, so the gate can pass a file it should fail, never the
// reverse. Only the compose root is held: its test binary is the compile the
// build waits on.

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// composeTestFileFloor sits well below the root's test files, so it catches a
// listing that stopped reading rather than tests moving out.
const composeTestFileFloor = 1000

// composeTestFile is what one test file declares and spells, by name.
type composeTestFile struct {
	path     string
	declares []string
	spells   map[string]bool
	// alwaysBuilt marks a file whose init or TestMain runs in any binary that
	// compiles it, so leaving it out would change what the build runs.
	alwaysBuilt bool
}

func TestComposeUnitTestsStayOutOfTheIntegrationBuild(t *testing.T) {
	t.Parallel()
	paths, err := gatekit.Glob(filepath.Join(composeRootDir, "*_test.go"))
	if err != nil {
		t.Fatalf("listing the compose root's test files: %v", err)
	}
	var integration, untagged []composeTestFile
	for _, path := range paths {
		file, expr, err := readComposeTestFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		switch {
		case expr == nil:
			untagged = append(untagged, file)
		case expr.Eval(func(tag string) bool { return tag == "integration" }):
			integration = append(integration, file)
		}
	}
	if read := len(integration) + len(untagged); read < composeTestFileFloor {
		t.Fatalf("read %d untagged or integration test files in %s; it carries at least %d, so the "+
			"listing reads a smaller tree than exists", read, composeRootDir, composeTestFileFloor)
	}
	for _, path := range unusedUnitTestFiles(integration, untagged) {
		t.Errorf("%s is compiled into the integration build, which never runs its tests and uses "+
			"nothing it declares: add //go:build !integration under its license header", path)
	}
}

// readComposeTestFile parses the file at path and returns its build
// constraint, nil when it has none.
func readComposeTestFile(path string) (composeTestFile, constraint.Expr, error) {
	body, err := gatekit.ReadFile(path)
	if err != nil {
		return composeTestFile{}, nil, err
	}
	expr, err := buildConstraint(string(body))
	if err != nil {
		return composeTestFile{}, nil, err
	}
	tree, err := gatekit.ParseFile(path, parser.ParseComments)
	if err != nil {
		return composeTestFile{}, nil, err
	}
	return testFileNames(filepath.ToSlash(path), tree), expr, nil
}

// testFileNames lists what tree declares at the top level and every name it spells.
// A method declares its receiver's type, so a file of methods stays in while
// the file declaring the type does.
func testFileNames(path string, tree *ast.File) composeTestFile {
	file := composeTestFile{path: path, spells: map[string]bool{}}
	for _, decl := range tree.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			name := decl.Name.Name
			if decl.Recv != nil {
				name = receiverTypeName(decl)
			}
			file.alwaysBuilt = file.alwaysBuilt || (decl.Recv == nil && (name == "init" || name == "TestMain"))
			file.declares = append(file.declares, name)
		case *ast.GenDecl:
			file.declares = append(file.declares, specNames(decl.Specs)...)
		}
	}
	ast.Inspect(tree, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok {
			file.spells[ident.Name] = true
		}
		return true
	})
	return file
}

func specNames(specs []ast.Spec) []string {
	var names []string
	for _, spec := range specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			names = append(names, spec.Name.Name)
		case *ast.ValueSpec:
			for _, ident := range spec.Names {
				if ident.Name != "_" {
					names = append(names, ident.Name)
				}
			}
		}
	}
	return names
}

// unusedUnitTestFiles returns the untagged files no integration-built file
// reaches: a file is reached when a reached file spells a name it declares.
func unusedUnitTestFiles(integration, untagged []composeTestFile) []string {
	spelled := map[string]bool{}
	for _, file := range integration {
		for name := range file.spells {
			spelled[name] = true
		}
	}
	reached := make([]bool, len(untagged))
	for grew := true; grew; {
		grew = false
		for i, file := range untagged {
			if reached[i] || !file.reachedBy(spelled) {
				continue
			}
			reached[i], grew = true, true
			for name := range file.spells {
				spelled[name] = true
			}
		}
	}
	var unused []string
	for i, file := range untagged {
		if !reached[i] {
			unused = append(unused, file.path)
		}
	}
	return unused
}

func (file composeTestFile) reachedBy(spelled map[string]bool) bool {
	if file.alwaysBuilt {
		return true
	}
	for _, name := range file.declares {
		if name != "" && spelled[name] {
			return true
		}
	}
	return false
}

func TestComposeUnitTestReachFailsOnlyTheFilesNothingUses(t *testing.T) {
	t.Parallel()
	planted := func(path, src string) composeTestFile {
		tree, err := parser.ParseFile(gatekit.SourceFileSet(), path, "package compose\n\n"+src, 0)
		if err != nil {
			t.Fatalf("parsing planted %s: %v", path, err)
		}
		return testFileNames(path, tree)
	}
	integration := []composeTestFile{planted("it_test.go", "func TestIt() { _ = helperA() }")}
	untagged := []composeTestFile{
		planted("a_test.go", "type fake struct{}\nfunc helperA() fake { return helperB() }"),
		planted("b_test.go", "func helperB() fake { return fake{} }"),
		planted("methods_test.go", "func (f *fake) Close() {}"),
		planted("main_test.go", "func TestMain() {}"),
		planted("unit_test.go", "func TestUnit() { _ = helperB() }"),
		planted("orphan_test.go", "var orphanValue = 1\nfunc orphanHelper() int { return orphanValue }"),
	}
	got := strings.Join(unusedUnitTestFiles(integration, untagged), " ")
	if want := "unit_test.go orphan_test.go"; got != want {
		t.Errorf("unused files = %q, want %q", got, want)
	}
}
