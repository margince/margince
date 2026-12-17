// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// plantedTree writes files into a fresh repository root.
func plantedTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// hunk is the diff of one file that changed `length` lines from `start` on;
// length 0 is lines deleted after `start`.
func hunk(file string, start, length int) string {
	return fmt.Sprintf("diff --git a/%[1]s b/%[1]s\n--- a/%[1]s\n+++ b/%[1]s\n@@ -1,1 +%[2]d,%[3]d @@\n", file, start, length)
}

const unitFile = `package thing

import "testing"

func TestUsesTheHelper(t *testing.T) {
	viaWrapper(t)
}

func TestStandsAlone(t *testing.T) {
	t.Log("alone")
}

// viaWrapper calls the helper, so a change to the helper reaches its callers.
func viaWrapper(t *testing.T) {
	helper(t)
}

func helper(t *testing.T) {
	t.Log("help")
}

type fake struct{ calls int }

func (f *fake) Complete() { f.calls++ }

func TestNamesTheFake(t *testing.T) {
	f := &fake{}
	f.Complete()
}

func Testlowercase(t *testing.T) {}
`

const integrationFile = `//go:build integration

package thing

import "testing"

func TestNeedsTheDatabase(t *testing.T) {
	helper(t)
}
`

const optInFile = `//go:build integration && e2e_llm

package thing

import "testing"

func TestCallsAModel(t *testing.T) {
	helper(t)
}
`

func plannedTests(t *testing.T, root, diff string) []goTest {
	t.Helper()
	changes, _, err := parseDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	tests, err := changedGoTests(root, changes)
	if err != nil {
		t.Fatal(err)
	}
	return tests
}

func thingTree(t *testing.T) string {
	t.Helper()
	return plantedTree(t, map[string]string{
		"backend/thing/unit_test.go":        unitFile,
		"backend/thing/integration_test.go": integrationFile,
		"backend/thing/model_test.go":       optInFile,
	})
}

func names(tests []goTest) []string {
	var out []string
	for _, test := range tests {
		out = append(out, fmt.Sprintf("%s:%s:%t", test.lane, test.name, test.direct))
	}
	return out
}

func TestAChangedTestFunctionIsChosenByName(t *testing.T) {
	got := names(plannedTests(t, thingTree(t), hunk("backend/thing/unit_test.go", 10, 1)))
	if want := []string{"go-unit:TestStandsAlone:true"}; !slices.Equal(got, want) {
		t.Errorf("a change inside TestStandsAlone chose %v, want %v", got, want)
	}
}

func TestAChangedHelperReachesEveryTestThatCallsItAtAnyDepth(t *testing.T) {
	got := names(plannedTests(t, thingTree(t), hunk("backend/thing/unit_test.go", 19, 1)))
	want := []string{"go-integration:TestNeedsTheDatabase:false", "go-unit:TestUsesTheHelper:false"}
	if !slices.Equal(got, want) {
		t.Errorf("a change inside helper chose %v, want %v: the opt-in lane's test is in neither lane", got, want)
	}
}

func TestAChangedMethodReachesTheTestsThatNameItsType(t *testing.T) {
	got := names(plannedTests(t, thingTree(t), hunk("backend/thing/unit_test.go", 24, 1)))
	if want := []string{"go-unit:TestNamesTheFake:false"}; !slices.Equal(got, want) {
		t.Errorf("a change to a method of fake chose %v, want %v", got, want)
	}
}

func TestADocCommentOrADeletionBetweenDeclarationsReachesNoTest(t *testing.T) {
	root := thingTree(t)
	for _, diff := range []string{
		hunk("backend/thing/unit_test.go", 13, 1),
		hunk("backend/thing/unit_test.go", 11, 0),
	} {
		if got := plannedTests(t, root, diff); len(got) != 0 {
			t.Errorf("%q chose %v, want no test", diff, names(got))
		}
	}
}

func TestLinesDeletedInsideATestChooseIt(t *testing.T) {
	got := names(plannedTests(t, thingTree(t), hunk("backend/thing/unit_test.go", 9, 0)))
	if want := []string{"go-unit:TestStandsAlone:true"}; !slices.Equal(got, want) {
		t.Errorf("lines deleted inside TestStandsAlone chose %v, want %v", got, want)
	}
}

func TestAChangedTestMainReachesEveryTestOfItsPackage(t *testing.T) {
	root := plantedTree(t, map[string]string{
		"backend/thing/main_test.go": "package thing\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {\n\tm.Run()\n}\n",
		"backend/thing/unit_test.go": unitFile,
	})
	got := plannedTests(t, root, hunk("backend/thing/main_test.go", 6, 1))
	if len(got) != 3 {
		t.Errorf("a change to TestMain chose %v, want the three tests of the package", names(got))
	}
}

func TestOnlyBackendTestFilesAreRead(t *testing.T) {
	root := plantedTree(t, map[string]string{
		"extensions/unit/thing_test.go": unitFile,
		"backend/thing/thing.go":        "package thing\n",
	})
	diff := hunk("extensions/unit/thing_test.go", 10, 1) + hunk("backend/thing/thing.go", 1, 1)
	if got := plannedTests(t, root, diff); len(got) != 0 {
		t.Errorf("a diff of no backend test file chose %v", names(got))
	}
}

func TestVitestTakesChangedTestFilesOfTheDefaultLaneOnly(t *testing.T) {
	root := plantedTree(t, map[string]string{
		"frontend/src/a.test.tsx":             "",
		"frontend/scripts/b.spec.ts":          "",
		"frontend/census/c.test.ts":           "",
		"frontend/e2e/d.test.ts":              "",
		"frontend/src/component.tsx":          "",
		"extensions/unit/frontend/e.test.tsx": "",
	})
	diff := hunk("frontend/src/a.test.tsx", 1, 1) + hunk("frontend/scripts/b.spec.ts", 1, 1) +
		hunk("frontend/census/c.test.ts", 1, 1) + hunk("frontend/e2e/d.test.ts", 1, 1) +
		hunk("frontend/src/component.tsx", 1, 1) + hunk("frontend/src/gone.test.tsx", 1, 1) +
		hunk("extensions/unit/frontend/e.test.tsx", 1, 1)
	changes, _, err := parseDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, item := range changedVitestFiles(root, changes) {
		got = append(got, item.name)
	}
	if want := []string{"scripts/b.spec.ts", "src/a.test.tsx"}; !slices.Equal(got, want) {
		t.Errorf("vitest chose %v, want %v", got, want)
	}
}

func TestTheCountFallsAsTheSelectionGrowsAndStopsAtTheFloor(t *testing.T) {
	b := budget{most: 20, fewest: 3, spend: 100}
	tests := func(n int) []selected {
		out := make([]selected, n)
		for i := range out {
			out[i] = selected{name: fmt.Sprintf("Test%03d", i), cost: 1, direct: i%2 == 1}
		}
		return out
	}
	for _, c := range []struct{ tests, count, kept int }{{1, 20, 1}, {10, 10, 10}, {33, 3, 33}, {40, 3, 33}} {
		count, kept, left := fit(tests(c.tests), b)
		if count != c.count || len(kept) != c.kept || len(kept)+len(left) != c.tests {
			t.Errorf("%d tests: count %d, kept %d, left %d; want count %d, kept %d", c.tests, count, len(kept), len(left), c.count, c.kept)
		}
	}
	_, kept, _ := fit(tests(40), b)
	for _, item := range kept[:20] {
		if !item.direct {
			t.Fatalf("over the budget, %s (reached through a helper) was kept before a changed test", item.name)
		}
	}
}

func TestOneTestOverTheWholeBudgetStillRunsAtTheFloor(t *testing.T) {
	count, kept, left := fit([]selected{{name: "TestSlow", cost: 500}}, budget{most: 10, fewest: 3, spend: 100})
	if count != 3 || len(kept) != 1 || len(left) != 0 {
		t.Errorf("one slow test: count %d, kept %d, left %d; want it kept, 3 times", count, len(kept), len(left))
	}
}

func TestAnIntegrationTestCostsItsTimeThenItsPackageMeanThenAGuess(t *testing.T) {
	timing := filepath.Join(t.TempDir(), "timing.txt")
	body := "# dir|package|Test|seconds\nbackend|./internal/thing|TestSlow|40.5\nbackend|./internal/thing|*|0.2\n"
	if err := os.WriteFile(timing, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	times, err := testTimes(timing)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		dir, name string
		want      float64
	}{
		{"backend/internal/thing", "TestSlow", 40.5},
		{"backend/internal/thing", "TestQuick", 0.2},
		{"backend/internal/other", "TestNew", unknownTestSeconds},
	} {
		if got := integrationCost(times, c.dir, c.name); got != c.want {
			t.Errorf("%s %s costs %v, want %v", c.dir, c.name, got, c.want)
		}
	}
}

func TestThePlanHasOneLinePerPackageAndLaneWithAnAnchoredPattern(t *testing.T) {
	root := thingTree(t)
	diff := hunk("backend/thing/unit_test.go", 19, 1) + hunk("backend/thing/unit_test.go", 10, 1)
	var out, notes bytes.Buffer
	if err := run(strings.NewReader(diff), &out, &notes, root, ""); err != nil {
		t.Fatal(err)
	}
	want := "go-unit\t20\tbackend/thing\t^(TestStandsAlone|TestUsesTheHelper)$\n" +
		"go-integration\t10\tbackend/thing\t^(TestNeedsTheDatabase)$\t3\n"
	if out.String() != want {
		t.Errorf("plan:\n%s\nwant:\n%s", out.String(), want)
	}
	if !strings.Contains(notes.String(), "go-unit: 2 selected, each run 20 times") {
		t.Errorf("notes %q do not say what each lane runs", notes.String())
	}
}

func TestAHunkHeaderWithoutANewSideIsAnError(t *testing.T) {
	if _, _, err := parseDiff(strings.NewReader(hunk("backend/x_test.go", 1, 1) + "@@ -1 @@\n")); err == nil {
		t.Error("a hunk header with no new side was read without an error")
	}
}

// addedIntegrationFile is a new integration test file of dir holding the named
// tests, and the diff that adds it.
func addedIntegrationFile(dir string, tests ...string) (file, body, diff string) {
	file = dir + "/merged_test.go"
	var source strings.Builder
	source.WriteString("//go:build integration\n\npackage thing\n\nimport \"testing\"\n")
	for _, name := range tests {
		fmt.Fprintf(&source, "\nfunc %s(t *testing.T) {}\n", name)
	}
	body = source.String()
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	diff = fmt.Sprintf("diff --git a/%[1]s b/%[1]s\nnew file mode 100644\n--- /dev/null\n+++ b/%[1]s\n@@ -0,0 +1,%[2]d @@\n+%[3]s\n",
		file, len(lines), strings.Join(lines, "\n+"))
	return file, body, diff
}

// deletedTestFile is the diff that deletes a test file of dir holding the named
// tests.
func deletedTestFile(dir string, tests ...string) string {
	file := dir + "/old_test.go"
	var diff strings.Builder
	fmt.Fprintf(&diff, "diff --git a/%[1]s b/%[1]s\ndeleted file mode 100644\n--- a/%[1]s\n+++ /dev/null\n@@ -1,%[2]d +0,0 @@\n",
		file, 2*len(tests))
	for _, name := range tests {
		fmt.Fprintf(&diff, "-func %s(t *testing.T) {\n--- a SQL comment line, not a file header\n", name)
	}
	return diff.String()
}

func TestANewIntegrationTestCostsTheListedTestsItsDiffDeletesInItsPackage(t *testing.T) {
	timing := filepath.Join(t.TempDir(), "timing.txt")
	body := "backend|./thing|TestSeedOnce|221\nbackend|./thing|TestSeedTwice|264\nbackend|./thing|TestSeedThrice|150\n" +
		"backend|./other|TestElsewhere|300\n"
	if err := os.WriteFile(timing, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		why     string
		added   []string
		deleted string
		want    string
	}{
		{"a merge takes the deleted total", []string{"TestMerged"},
			deletedTestFile("backend/thing", "TestSeedOnce", "TestSeedTwice", "TestSeedThrice"), "^(TestMerged)$\t635"},
		{"a rename takes the old test's time", []string{"TestRenamed"},
			deletedTestFile("backend/thing", "TestSeedTwice"), "^(TestRenamed)$\t264"},
		{"a name past ASCII is a test name too", []string{"TestÜbernahme"},
			deletedTestFile("backend/thing", "TestSeedTwice"), "^(TestÜbernahme)$\t264"},
		{"a split shares the deleted total", []string{"TestHalf", "TestOtherHalf"},
			deletedTestFile("backend/thing", "TestSeedOnce"), "^(TestHalf|TestOtherHalf)$\t221"},
		{"a deletion in another package moves nothing", []string{"TestMerged"},
			deletedTestFile("backend/other", "TestElsewhere"), "^(TestMerged)$\t3"},
		{"no deletion leaves the guess", []string{"TestMerged"}, "", "^(TestMerged)$\t3"},
	} {
		file, body, added := addedIntegrationFile("backend/thing", c.added...)
		root := plantedTree(t, map[string]string{file: body})
		var out, notes bytes.Buffer
		if err := run(strings.NewReader(c.deleted+added), &out, &notes, root, timing); err != nil {
			t.Fatal(err)
		}
		if want := "\tbackend/thing\t" + c.want + "\n"; !strings.HasSuffix(out.String(), want) {
			t.Errorf("%s: plan %q, want a line ending %q", c.why, out.String(), want)
		}
	}
}

func TestUnitFilesIncludeCallersAndExcludeOtherLanes(t *testing.T) {
	const selected = "backend/thing/selected_test.go"
	const tagged = "backend/thing/integration_test.go"
	root := plantedTree(t, map[string]string{
		selected: `package thing
import "testing"
func helper(t *testing.T) { t.Helper() }
func TestDirect(t *testing.T) { t.Log("direct") }
`,
		"backend/thing/caller_test.go": `package thing
import "testing"
func wrap(t *testing.T) { helper(t) }
func TestCaller(t *testing.T) { wrap(t) }
func TestOther(t *testing.T) { t.Log("unrelated") }
`,
		tagged: integrationFile,
	})
	var out bytes.Buffer
	if err := listUnitTests(&out, root, []string{selected, tagged}); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(out.String()), `{"backend/thing":["TestCaller","TestDirect"]}`; got != want {
		t.Fatalf("unit tests = %s, want %s", got, want)
	}
}
