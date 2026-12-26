// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/tools/internal/testreach"
)

const storeFile = `package store

// Limit caps a page.
const Limit = 50

type Row struct{ ID int }

func init() { register() }

func register() {}

// Load reads one row.
func Load(id int) Row {
	return Row{ID: id}
}

func (r *Row) Valid() bool { return r.ID > 0 }
`

const composeTestFile = `//go:build integration

package compose

import "testing"

func TestLoads(t *testing.T) { fixture(t) }

func TestValidates(t *testing.T) {}

func fixture(t *testing.T) { t.Helper() }
`

// plantedRepo writes files into a fresh repository root.
func plantedRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func storeRepo(t *testing.T) string {
	t.Helper()
	return plantedRepo(t, map[string]string{
		"backend/internal/store/store.go":             storeFile,
		"backend/internal/compose/loads_test.go":      composeTestFile,
		"backend/internal/compose/testdata/seed.json": "{}",
		"backend/internal/compose/prompts/hello.txt":  "hello",
	})
}

// storeMap is a map in which loads_test.go ran Load, valid_test.go ran
// Row.Valid, and other_test.go, in a package that does not link the store,
// ran neither.
func storeMap() testMap {
	return testMap{
		Commit: "abc123",
		Funcs:  []string{"internal/store.Load", "internal/store.Row.Valid", "internal/compose.render"},
		Groups: []group{
			{Dir: "internal/compose", File: "loads_test.go", Tests: []string{"TestLoads", "TestValidates"}, Seconds: 30, Funcs: []int{0}, Complete: true},
			{Dir: "internal/compose", File: "valid_test.go", Tests: []string{"TestValid"}, Seconds: 10, Funcs: []int{1}, Complete: true},
			{Dir: "internal/other", File: "other_test.go", Tests: []string{"TestOther"}, Seconds: 60, Funcs: nil, Complete: true},
		},
		Refs:     map[string][]int{"internal/store.Row": {1}, "internal/compose.prompts": {2}},
		Embeds:   map[string]embed{"internal/compose/prompts/hello.txt": {Pkg: "internal/compose", Vars: []string{"internal/compose.prompts"}}},
		Links:    map[string][]string{"internal/compose": {"internal/compose", "internal/store"}, "internal/other": {"internal/other"}},
		Packages: []string{"internal/compose", "internal/other", "internal/store"},
	}
}

// hunk is the diff of one file that changed line `line`.
func hunk(file string, line int) string {
	return fmt.Sprintf("diff --git a/%[1]s b/%[1]s\n--- a/%[1]s\n+++ b/%[1]s\n@@ -1,1 +%[2]d,1 @@\n", file, line)
}

func deletion(file string) string {
	return fmt.Sprintf("diff --git a/%[1]s b/%[1]s\ndeleted file mode 100644\n--- a/%[1]s\n+++ /dev/null\n@@ -1,1 +0,0 @@\n", file)
}

func picked(t *testing.T, root string, m testMap, diff string) selection {
	t.Helper()
	parsed, err := testreach.ParseDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	s, err := pick(root, m, parsed)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// chosen lists the selection as `dir:Test`, sorted.
func chosen(s selection) []string {
	var out []string
	for dir, tests := range s.Tests {
		for _, test := range tests {
			out = append(out, dir+":"+test)
		}
	}
	slices.Sort(out)
	return out
}

func TestAChangedFunctionTakesTheTestFilesThatRanIt(t *testing.T) {
	s := picked(t, storeRepo(t), storeMap(), hunk("backend/internal/store/store.go", 15))
	want := []string{"internal/compose:TestLoads", "internal/compose:TestValidates"}
	if got := chosen(s); s.All || !slices.Equal(got, want) {
		t.Errorf("a change inside Load chose %v (all %t), want %v", got, s.All, want)
	}
	if s.Seconds != 30 || s.TotalSeconds != 100 || s.TotalTests != 4 {
		t.Errorf("seconds %v of %v over %d tests, want 30 of 100 over 4", s.Seconds, s.TotalSeconds, s.TotalTests)
	}
}

func TestAChangedTypeTakesTheTestFilesThatRanAFunctionNamingIt(t *testing.T) {
	s := picked(t, storeRepo(t), storeMap(), hunk("backend/internal/store/store.go", 6))
	if got, want := chosen(s), []string{"internal/compose:TestValid"}; !slices.Equal(got, want) {
		t.Errorf("a change to Row chose %v, want %v", got, want)
	}
}

func TestADocCommentOrAFunctionNoTestRanTakesNothing(t *testing.T) {
	for _, diff := range []string{
		hunk("backend/internal/store/store.go", 12),
		hunk("backend/internal/store/store.go", 10),
	} {
		if s := picked(t, storeRepo(t), storeMap(), diff); s.All || len(s.Tests) != 0 {
			t.Errorf("%q chose %v (all %t), want nothing", diff, chosen(s), s.All)
		}
	}
}

func TestStartUpCodeTakesEveryTestFileWhoseBinaryLinksThePackage(t *testing.T) {
	for _, diff := range []string{
		hunk("backend/internal/store/store.go", 8),
		deletion("backend/internal/store/gone.go"),
	} {
		s := picked(t, storeRepo(t), storeMap(), diff)
		want := []string{"internal/compose:TestLoads", "internal/compose:TestValid", "internal/compose:TestValidates"}
		if got := chosen(s); !slices.Equal(got, want) || len(s.Reasons) != 1 {
			t.Errorf("%q chose %v for %v, want %v for one reason", diff, got, s.Reasons, want)
		}
	}
}

func TestSetupMigrationsModulesAndGoOutsideBackendRunTheWholeLane(t *testing.T) {
	for _, file := range []string{
		"backend/migrations/core/1_add.up.sql", "Makefile", "docker-compose.dev.yml",
		".github/workflows/_lane-integration.yml", "backend/go.mod", "extensions/eu/unit.go",
		"backend/api/crm.yaml", "backend/.golangci.yml",
	} {
		if s := picked(t, storeRepo(t), storeMap(), hunk(file, 1)); !s.All || len(s.Reasons) != 1 || len(s.Tests) != 0 {
			t.Errorf("a change to %s: all %t for %v, want the whole lane for one reason", file, s.All, s.Reasons)
		}
	}
	if s := picked(t, storeRepo(t), storeMap(), deletion("scripts/lib-testdb.sh")); !s.All {
		t.Error("deleting the lane's database library did not run the whole lane")
	}
}

func TestFilesNoTestReadsTakeNothing(t *testing.T) {
	for _, file := range []string{"frontend/src/app.tsx", "docs/explanation/ci-pipeline.md", "extensions/eu/policy/rules.yaml"} {
		if s := picked(t, storeRepo(t), storeMap(), hunk(file, 1)); s.All || len(s.Tests) != 0 {
			t.Errorf("a change to %s chose %v (all %t), want nothing", file, chosen(s), s.All)
		}
	}
}

func TestAFileOfAPackageTakesThatPackagesTestFiles(t *testing.T) {
	for _, file := range []string{"backend/internal/compose/testdata/seed.json", "backend/internal/compose/notes.md"} {
		s := picked(t, storeRepo(t), storeMap(), hunk(file, 1))
		want := []string{"internal/compose:TestLoads", "internal/compose:TestValid", "internal/compose:TestValidates"}
		if got := chosen(s); s.All || !slices.Equal(got, want) {
			t.Errorf("a change to %s chose %v, want %v", file, got, want)
		}
	}
}

func TestAnEmbeddedFileTakesTheTestFilesThatRanAFunctionNamingItsVariable(t *testing.T) {
	m := storeMap()
	m.Groups[1].Funcs = []int{2}
	s := picked(t, storeRepo(t), m, hunk("backend/internal/compose/prompts/hello.txt", 1))
	if got, want := chosen(s), []string{"internal/compose:TestValid"}; !slices.Equal(got, want) {
		t.Errorf("a change to an embedded prompt chose %v, want %v", got, want)
	}
}

func TestAChangedTestHelperTakesOnlyTheTestsThatReachIt(t *testing.T) {
	s := picked(t, storeRepo(t), storeMap(), hunk("backend/internal/compose/loads_test.go", 11))
	if got, want := chosen(s), []string{"internal/compose:TestLoads"}; !slices.Equal(got, want) || s.Seconds != 15 {
		t.Errorf("a change to fixture chose %v at %vs, want %v at 15s", got, s.Seconds, want)
	}
}

func TestATestFileWhoseCoverageRunFailedIsAlwaysTaken(t *testing.T) {
	m := storeMap()
	m.Groups[2].Complete = false
	s := picked(t, storeRepo(t), m, hunk("backend/internal/store/store.go", 15))
	if got := chosen(s); !slices.Contains(got, "internal/other:TestOther") {
		t.Errorf("chose %v, want the test file whose coverage run failed among them", got)
	}
}

func TestCheckNamesEachFailedTestTheSelectionWouldHaveSkipped(t *testing.T) {
	s := selection{Commit: "abc123", Tests: map[string][]string{"internal/compose": {"TestLoads"}}, TotalTests: 4, Seconds: 30, TotalSeconds: 100}
	failed := "backend|./internal/compose|TestLoads\nbackend|./internal/other|TestOther\nextensions/eu|./policy|TestRule\n"
	v, err := check(s, strings.NewReader(failed))
	if err != nil {
		t.Fatal(err)
	}
	if v.failed != 3 || v.selected != 1 || !slices.Equal(v.missed, []string{"internal/other TestOther"}) {
		t.Errorf("verdict %+v, want 3 failed, 1 selected and internal/other TestOther missed", v)
	}
	var out bytes.Buffer
	if err := report(&out, s, v); err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(out.String(), "\n")
	if want := "test-select: map abc123, selected 1 of 4 tests (30% of mapped time), 3 failed, 1 missed"; first != want {
		t.Errorf("summary line %q, want %q", first, want)
	}
	if _, err := check(s, strings.NewReader("TestLoads\n")); err == nil {
		t.Error("a failed-test line without its package was read without an error")
	}
}

func TestTheWholeLaneMissesNothing(t *testing.T) {
	v, err := check(selection{All: true, TotalTests: 4}, strings.NewReader("backend|./internal/other|TestOther\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.missed) != 0 || v.selected != 4 {
		t.Errorf("the whole lane: verdict %+v, want all 4 selected and nothing missed", v)
	}
}

func TestCoverageBlocksNameTheFunctionsThatHoldThem(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write([]byte("m/internal/store/store.go:15.2,15.20 1 1\nm/internal/store/store.go:3.1,3.9 1 1\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	byFile := map[string][]funcLines{"m/internal/store/store.go": {{key: "internal/store.Load", first: 14, last: 16}}}
	var interned []string
	funcs, err := coveredFuncs(gz.Bytes(), byFile, func(key string) int { interned = append(interned, key); return len(interned) - 1 })
	if err != nil {
		t.Fatal(err)
	}
	if len(funcs) != 1 || interned[funcs[0]] != "internal/store.Load" {
		t.Errorf("blocks named %v, want only internal/store.Load", interned)
	}
}

func TestACollectorResultWithAnEmptyTestNameIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"good.res":  "internal/compose|a_test.go|0|5|TestA,TestB\n",
		"empty.res": "internal/compose|b_test.go|0|5|,TestC\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if g, err := readGroup(filepath.Join(dir, "good.res")); err != nil || !slices.Equal(g.Tests, []string{"TestA", "TestB"}) || !g.Complete {
		t.Errorf("a good result read as %+v, %v", g, err)
	}
	if _, err := readGroup(filepath.Join(dir, "empty.res")); err == nil {
		t.Error("a result whose test list holds an empty name was read without an error")
	}
}

const taggedFile = `//go:build integration

package store

import codec "encoding/json"

func Encode(r Row) ([]byte, error) { return codec.Marshal(r) }
`

const promptsFile = `package compose

import _ "embed"

//go:embed prompts/hello.txt
var prompts string
`

func TestABuildLineCountsAsStartUpAndAnImportAsEveryFunctionOfItsFile(t *testing.T) {
	root := storeRepo(t)
	if err := os.WriteFile(filepath.Join(root, "backend/internal/store/tagged.go"), []byte(taggedFile), 0o600); err != nil {
		t.Fatal(err)
	}
	m := storeMap()
	m.Funcs = append(m.Funcs, "internal/store.Encode")
	m.Groups[1].Funcs = []int{3}
	everyLinked := []string{"internal/compose:TestLoads", "internal/compose:TestValid", "internal/compose:TestValidates"}
	if got := chosen(picked(t, root, m, hunk("backend/internal/store/tagged.go", 1))); !slices.Equal(got, everyLinked) {
		t.Errorf("a changed build line chose %v, want %v", got, everyLinked)
	}
	if got, want := chosen(picked(t, root, m, hunk("backend/internal/store/tagged.go", 5))), []string{"internal/compose:TestValid"}; !slices.Equal(got, want) {
		t.Errorf("a changed import chose %v, want the tests that ran Encode, %v", got, want)
	}
}

func TestARemovedInitCountsAsStartUp(t *testing.T) {
	diff := "diff --git a/backend/internal/store/store.go b/backend/internal/store/store.go\n" +
		"--- a/backend/internal/store/store.go\n+++ b/backend/internal/store/store.go\n" +
		"@@ -8,1 +7,0 @@\n-func init() { register() }\n"
	want := []string{"internal/compose:TestLoads", "internal/compose:TestValid", "internal/compose:TestValidates"}
	if got := chosen(picked(t, storeRepo(t), storeMap(), diff)); !slices.Equal(got, want) {
		t.Errorf("removing init chose %v, want %v", got, want)
	}
}

func TestAChangedEmbedLineTakesTheTestsThatReadItsVariable(t *testing.T) {
	root := storeRepo(t)
	if err := os.WriteFile(filepath.Join(root, "backend/internal/compose/prompts.go"), []byte(promptsFile), 0o600); err != nil {
		t.Fatal(err)
	}
	m := storeMap()
	m.Groups[1].Funcs = []int{2}
	if got, want := chosen(picked(t, root, m, hunk("backend/internal/compose/prompts.go", 5))), []string{"internal/compose:TestValid"}; !slices.Equal(got, want) {
		t.Errorf("a changed go:embed line chose %v, want %v", got, want)
	}
}

func TestAChangeReachesTheFunctionsThatReadAVariableItInitializes(t *testing.T) {
	m := storeMap()
	m.Funcs = append(m.Funcs, "internal/store.Lookup")
	m.Refs["internal/store.table"] = []int{3}
	m.VarRefs = map[string][]string{"internal/store.Limit": {"internal/store.table"}}
	m.Groups[1].Funcs = []int{3}
	if got, want := chosen(picked(t, storeRepo(t), m, hunk("backend/internal/store/store.go", 4))), []string{"internal/compose:TestValid"}; !slices.Equal(got, want) {
		t.Errorf("a change to Limit, which fills table, chose %v, want %v", got, want)
	}
}

func TestABinaryChangeToAnEmbeddedFileTakesItsReaders(t *testing.T) {
	m := storeMap()
	m.Groups[1].Funcs = []int{2}
	file := "backend/internal/compose/prompts/hello.txt"
	diff := fmt.Sprintf("diff --git a/%[1]s b/%[1]s\nindex 1111111..2222222 100644\nBinary files a/%[1]s and b/%[1]s differ\n", file)
	if got, want := chosen(picked(t, storeRepo(t), m, diff)), []string{"internal/compose:TestValid"}; !slices.Equal(got, want) {
		t.Errorf("a binary change to an embedded file chose %v, want %v", got, want)
	}
}

func TestAPackageThatFailedWithNoTestNamedIsAMissUnlessTheWholeLaneRan(t *testing.T) {
	s := selection{Tests: map[string][]string{"internal/compose": {"TestLoads"}}, TotalTests: 4}
	v, err := check(s, strings.NewReader("backend|./internal/compose|*\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(v.missed, []string{"internal/compose (failed with no test named)"}) {
		t.Errorf("missed %v, want the package named as failing with no test", v.missed)
	}
	s.All = true
	if v, _ := check(s, strings.NewReader("backend|./internal/compose|*\n")); len(v.missed) != 0 {
		t.Errorf("with the whole lane selected, missed %v, want none", v.missed)
	}
}
