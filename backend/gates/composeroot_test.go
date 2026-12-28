// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H3

package gates

// The root compose package holds only the files its ledger names.
// A change in any module rebuilds that package and its tests, so feature code goes in subpackages.
//
// Lines are bounded per file: 500 in product code and 1,000 in a test.
// So this gate cannot see a listed file that grows up to its cap.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var updateComposeRootFiles = flag.Bool("update-compose-root-files", false,
	"rewrite gates/testdata/composerootfiles.txt from the files in internal/compose")

const (
	composeRootDir    = "internal/compose"
	composeRootLedger = "gates/testdata/composerootfiles.txt"
	// Well under the real count, so a listing that stops early fails and is never written to the ledger.
	composeRootFloor = 2960
)

// composeRootGenerated grows with the contract, so the ledger leaves these files out.
var composeRootGenerated = []string{
	"agentpolicy_gen.go",
	"jobkinds_gen.go",
	"queryenums_gen.go",
	"stubs_gen.go",
}

func TestTheRootComposePackageDoesNotGrow(t *testing.T) {
	t.Parallel()
	handWritten, generated, err := composeRootFiles(composeRootDir, composeRootFloor)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(generated, composeRootGenerated) {
		t.Errorf("%s holds the generated files %v, and this gate leaves out %v. Update composeRootGenerated",
			composeRootDir, generated, composeRootGenerated)
	}
	if *updateComposeRootFiles {
		if err := os.WriteFile(composeRootLedger, []byte(strings.Join(handWritten, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ledger, err := gatekit.ReadText(composeRootLedger)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range composeRootFindings(ledger, handWritten) {
		t.Error(finding)
	}
}

// composeRootFiles names the Go files directly in dir that the Go tool builds, sorted.
func composeRootFiles(dir string, floor int) (handWritten, generated []string, err error) {
	entries, err := gatekit.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("list %s: %w", dir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if strings.HasSuffix(name, "_gen.go") {
			generated = append(generated, name)
			continue
		}
		handWritten = append(handWritten, name)
	}
	if len(handWritten) < floor {
		return nil, nil, fmt.Errorf("found %d hand-written Go files in %s, under the floor of %d: the census "+
			"has gone short. Lower composeRootFloor only when that much code moved out", len(handWritten), dir, floor)
	}
	slices.Sort(handWritten)
	slices.Sort(generated)
	return handWritten, generated, nil
}

// composeRootFindings names each way the ledger and the package disagree.
func composeRootFindings(ledger string, held []string) []string {
	var findings []string
	named := strings.Split(strings.TrimSuffix(ledger, "\n"), "\n")
	for i := 1; i < len(named); i++ {
		switch strings.Compare(named[i-1], named[i]) {
		case 0:
			findings = append(findings, fmt.Sprintf("%s names %q twice. Remove one line", composeRootLedger, named[i]))
		case 1:
			findings = append(findings, fmt.Sprintf("%s:%d: %q sorts before the line above it. "+
				"Keep the lines in byte order, so a merge of two branches cannot hide a repeated name",
				composeRootLedger, i+1, named[i]))
		}
	}
	for _, name := range missingFrom(named, held) {
		findings = append(findings, fmt.Sprintf("%s/%s is new in the root compose package. Put new compose code in a "+
			"subpackage under internal/compose (docs/explanation/architecture.md). If it must bind private state of "+
			"the root package, add its line to %s and say why in the pull request:\n"+
			"  go test ./gates -run TheRootComposePackage -update-compose-root-files",
			composeRootDir, name, composeRootLedger))
	}
	for _, name := range missingFrom(held, named) {
		findings = append(findings, fmt.Sprintf("%s names %q, which is not a hand-written Go file in %s. Remove its line",
			composeRootLedger, name, composeRootDir))
	}
	return findings
}

func TestTheComposeRootCensusReadsOnlyTheRootPackage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "feature"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"wiring.go", "wiring_test.go", "lane_integration_test.go", "stubs_gen.go",
		"notes.txt", "feature/inner.go", ".hidden.go", "_ignored.go",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package compose\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The Go tool builds a linked file, so a link must not get past the ledger.
	if err := os.Symlink(filepath.Join(dir, "wiring.go"), filepath.Join(dir, "linked.go")); err != nil {
		t.Fatal(err)
	}
	want := []string{"lane_integration_test.go", "linked.go", "wiring.go", "wiring_test.go"}
	handWritten, generated, err := composeRootFiles(dir, len(want))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(handWritten, want) || !slices.Equal(generated, []string{"stubs_gen.go"}) {
		t.Fatalf("found %v and generated %v, want %v and [stubs_gen.go]", handWritten, generated, want)
	}
	if _, _, err := composeRootFiles(dir, len(want)+1); err == nil {
		t.Error("a census one file under its floor was accepted")
	}
}

func TestTheComposeRootLedgerAnswersEveryPlantedShape(t *testing.T) {
	t.Parallel()
	held := []string{"a.go", "a_test.go", "b.go"}
	for _, planted := range []struct {
		name, ledger string
		want         []string
	}{
		{"a ledger that matches", "a.go\na_test.go\nb.go\n", nil},
		{"a new product file", "a.go\na_test.go\n", []string{"internal/compose/b.go is new"}},
		{"a new test file", "a.go\nb.go\n", []string{"internal/compose/a_test.go is new"}},
		{"a file that is gone", "a.go\na_test.go\nb.go\nc.go\n", []string{`names "c.go", which is not`}},
		{"a renamed file", "a.go\na_test.go\nc.go\n", []string{"internal/compose/b.go is new", `names "c.go", which is not`}},
		{"a repeated line", "a.go\na.go\na_test.go\nb.go\n", []string{`names "a.go" twice`}},
		{"lines out of order", "a_test.go\na.go\nb.go\n", []string{`:2: "a.go" sorts before`}},
		{"a blank line", "a.go\na_test.go\nb.go\n\n", []string{`:4: "" sorts before`, `names "", which is not`}},
		{"an empty ledger", "", []string{"a.go is new", "a_test.go is new", "b.go is new", `names "", which is not`}},
	} {
		findings := composeRootFindings(planted.ledger, held)
		if !slices.EqualFunc(findings, planted.want, strings.Contains) {
			t.Errorf("%s: got findings %q, want one for each of %q", planted.name, findings, planted.want)
		}
	}
}
