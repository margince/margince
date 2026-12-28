// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

package gates

// The public contract cites no decision record, and the rest of the tree cites fewer over time.
//
// A record's number sends the reader to a file that is not in this repository.
// The contract and what is generated from it for clients hold none. Every other
// file holds at most the count in its ledger line, and a file with no line holds none.
// Shipped migrations can never be edited, so their lines stay as they are.
// followablecitations_test.go judges how a changed line cites a record; this counts every citation.
//
// A count below its line passes here with a notice. Two branches that lower one
// count alike merge to such a gap, and that must not turn main red.
// decisioncitationsbase_test.go fails the branch that opens one, and one that raises the total.
//
// What this cannot see:
//   - a file that grows back up to the count a merge left above it;
//   - the records' second numbering, `A139`, outside the contract, where other
//     things carry that shape;
//   - a number split from its prefix by a line break;
//   - the end of a range such as `ADR-0054–0058`;
//   - a later number of a list without its leading zero, as in `ADR-0054, 55`;
//   - a record named by its title, or by a section sign alone;
//   - a citation swapped for a different one in the same file.

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var updateDecisionCitations = flag.Bool("update-decision-citations", false,
	"lower the counts in gates/testdata/decisioncitations.txt to the tree's; it never adds a line or raises a count")

const (
	decisionLedger = "gates/testdata/decisioncitations.txt"
	// Near 85% of the checkout, so a listing that stops early fails and never lowers the ledger.
	decisionCensusFloor = 29700
	decisionAdvice      = "State the rule itself; the record is not in this tree."
	decisionUpdate      = "go test ./gates -run TheDecisionCitationPopulation -update-decision-citations"
)

var (
	// The tail counts each number of a list. Four digits need the leading zero, so a year is none.
	decisionCitation = regexp.MustCompile(`(?:(?:\b|_)(?:ADR|Adr|adr)s?(?:[-_ \x{2013}]| ?#)?|[a-z]ADR)\d{2,}` +
		`(?:(?:/(?:\d{2,3}|0\d{3})|(?:, (?:and |or )?| (?:and|or|&) )0\d{3})\b)*`)
	decisionCitationWords = []string{"ADR", "Adr", "adr"}
	decisionNumber        = regexp.MustCompile(`\d{2,}`)
	// Two digits at least, so a paper size such as `A4` passes.
	contractCitation      = regexp.MustCompile(`\bA\d{2,3}\b`)
	contractCitationWords = []string{"A0", "A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "A9"}
)

// contractSurface is what a client of the API reads: the sources and what is
// generated from them. An entry that ends in a slash is a folder.
var contractSurface = []string{
	"backend/api/",
	"backend/internal/compose/agentbundle/",
	"backend/internal/contracts/",
	"backend/pkg/extension/crm/crm_gen.go",
	"docs/reference/mcp-info.json",
	"docs/reference/webhook-events.md",
	"frontend/src/api/public-events.ts",
	"frontend/src/api/schema.d.ts",
}

// decisionExamples quote the spelling to state the rule about it.
var decisionExamples = gatekit.Waive(map[string]string{
	"AGENTS.md": "the rulebook shows what a label looks like",
	"docs/principles/nothing-here-is-private.md":  "the principle page shows what a label looks like",
	"docs/reference/docs-prose-style.md":          "the writing rules show what a label looks like",
	"backend/gates/decisioncitations_test.go":     "this gate plants the spellings it counts",
	"backend/gates/decisioncitationsbase_test.go": "this gate plants citations in a fixture repository",
})

var checkoutDecisionCitations = onceForTheRun(func(t testing.TB) map[string]int {
	census, err := decisionCitationCensus(sourceFilesEndingIn(t, ""), repoRoot, contractSurface, decisionCensusFloor)
	if err != nil {
		t.Fatal(err)
	}
	return census
})

func TestTheDecisionCitationPopulationOnlyFalls(t *testing.T) {
	t.Parallel()

	census := maps.Clone(checkoutDecisionCitations(t))
	ledger, err := gatekit.ReadText(decisionLedger)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := parseCountLedger(decisionLedger, ledger)
	if err != nil {
		t.Fatal(err)
	}
	if *updateDecisionCitations {
		ledger, frozen = lowerCountLedger(ledger, frozen, census)
		if err := os.WriteFile(decisionLedger, []byte(ledger), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, count := range census {
		if count > 0 && decisionExamples.Waived(t, path) {
			delete(census, path)
		}
	}
	decisionExamples.AssertAllMatched(t)
	findings, notices := decisionCitationFindings(frozen, census, contractSurface)
	for _, notice := range notices {
		t.Log(notice)
	}
	for _, finding := range findings {
		t.Error(finding)
	}
}

// A file that holds no citation is in the answer with a zero.
func decisionCitationCensus(files []string, root string, contract []string, floor int) (map[string]int, error) {
	census := map[string]int{}
	for _, file := range files {
		text, err := gatekit.ReadText(file)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return nil, err
		}
		path := filepath.ToSlash(rel)
		census[path] = decisionCitations(text)
		if inContract(path, contract) {
			census[path] += len(matchesOnLinesWith(text, contractCitation, contractCitationWords))
		}
	}
	if len(census) < floor {
		return nil, fmt.Errorf("read %d files, under the floor of %d: the census has gone short. "+
			"Lower decisionCensusFloor only when that much of the tree is gone", len(census), floor)
	}
	return census, nil
}

func decisionCitations(text string) int {
	found := 0
	for _, citation := range matchesOnLinesWith(text, decisionCitation, decisionCitationWords) {
		found += len(decisionNumber.FindAllString(citation, -1))
	}
	return found
}

// Every match of pattern holds one of words and no line break. A substring
// search costs far less than the pattern, and nearly every line holds no word.
func matchesOnLinesWith(text string, pattern *regexp.Regexp, words []string) []string {
	var found []string
	for i, word := range words {
		for from := 0; ; {
			hit := strings.Index(text[from:], word)
			if hit < 0 {
				break
			}
			hit += from
			start := from + strings.LastIndexByte(text[from:hit], '\n') + 1
			end := len(text)
			if width := strings.IndexByte(text[hit:], '\n'); width >= 0 {
				end = hit + width
			}
			line := text[start:end]
			// The search for an earlier word already read this line.
			if !slices.ContainsFunc(words[:i], func(earlier string) bool { return strings.Contains(line, earlier) }) {
				found = append(found, pattern.FindAllString(line, -1)...)
			}
			from = end
		}
	}
	return found
}

func decisionCitationFindings(frozen, census map[string]int, contract []string) (findings, notices []string) {
	for _, path := range slices.Sorted(maps.Keys(census)) {
		count, was := census[path], frozen[path]
		switch {
		case count == 0:
		case inContract(path, contract):
			findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s) in the public contract, "+
				"which holds none. %s", path, count, decisionAdvice))
		case was == 0:
			findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s) in a file that had none. %s "+
				"A citation that moved here from another file moves its number too: change both lines in %s.", path, count, decisionAdvice, decisionLedger))
		case count > was:
			findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s), up from the frozen %d. %s",
				path, count, was, decisionAdvice))
		}
	}
	for _, path := range slices.Sorted(maps.Keys(frozen)) {
		count, exists := census[path]
		switch {
		case !exists:
			findings = append(findings, fmt.Sprintf("%s: the line for %s names no file this ledger holds. "+
				"Remove the line:\n  %s", decisionLedger, path, decisionUpdate))
		case count < frozen[path]:
			notices = append(notices, fmt.Sprintf("%s: %d decision record citation(s), below the %d in %s. "+
				"Lower the ledger so the file cannot grow back:\n  %s", path, count, frozen[path], decisionLedger, decisionUpdate))
		}
	}
	for _, entry := range contract {
		if !holdsPathIn(census, entry) {
			findings = append(findings, fmt.Sprintf("contractSurface names %s, and the census read no such file. "+
				"Name where it went", entry))
		}
	}
	return findings, notices
}

func holdsPathIn(census map[string]int, entry string) bool {
	for path := range census {
		if inContract(path, []string{entry}) {
			return true
		}
	}
	return false
}

func inContract(path string, contract []string) bool {
	return slices.ContainsFunc(contract, func(entry string) bool {
		return path == entry || strings.HasSuffix(entry, "/") && strings.HasPrefix(path, entry)
	})
}

// parseCountLedger reads `<path> <count>` lines. It refuses a line it cannot
// read and a path listed twice, because either one hides what a file may hold.
func parseCountLedger(name, text string) (map[string]int, error) {
	frozen := map[string]int{}
	line := 0
	for entry := range strings.Lines(text) {
		line++
		entry = strings.TrimSpace(entry)
		if entry == "" || strings.HasPrefix(entry, "#") {
			continue
		}
		path, number, _ := strings.Cut(entry, " ")
		count, err := strconv.Atoi(strings.TrimSpace(number))
		if err != nil || count <= 0 {
			return nil, fmt.Errorf("%s:%d: %q is not `<path> <count>` with a positive count", name, line, entry)
		}
		if frozen[path] != 0 {
			return nil, fmt.Errorf("%s:%d: %s is listed twice. Keep one line for each file", name, line, path)
		}
		frozen[path] = count
	}
	return frozen, nil
}

// A count that rose stays as it was, so a new citation still fails.
func lowerCountLedger(text string, frozen, census map[string]int) (string, map[string]int) {
	lowered := map[string]int{}
	var kept strings.Builder
	for entry := range strings.Lines(text) {
		path, _, _ := strings.Cut(strings.TrimSpace(entry), " ")
		was, listed := frozen[path]
		if !listed {
			kept.WriteString(entry)
			continue
		}
		if count := min(was, census[path]); count > 0 {
			lowered[path] = count
			fmt.Fprintf(&kept, "%s %d\n", path, count)
		}
	}
	return kept.String(), lowered
}

const (
	// Its version stands apart from the folder, because migrationcitations_test.go reads the two together as a citation.
	newMigrationVersion = "1999999999"
	newMigration        = "migrations/core/" + newMigrationVersion + "_new.up.sql"
)

func TestTheDecisionCitationCensusCountsEverySpelling(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"held by ADR-0054.":                        1,
		"ADR 0054, ADR0054 and ADR-54":             3,
		"adr-0054 and Adr_0054":                    2,
		"func TestADR0054Holds(t *testing.T) {":    1,
		"the ADR-0067/0068 unit rule":              2,
		"the ADR-0067/68 unit rule":                2,
		"1788792143_the_tier_is_adr_0120.up.sql":   1,
		"ADRs 0054, 0055 and 0056":                 3,
		"ADRs 0054, 0055, and 0056":                3,
		"ADR-0054 or 0055, or 0056":                3,
		"ADR-0054 & 0055":                          2,
		"ADR #0054 and ADR#0055":                   2,
		"ADR\u20130054":                            1,
		"ADR-0054/2026, and ADR-0055, 2026":        2,
		"ADR-0085 §7 in 2026, and ADR-0085 again":  2,
		"an ADR with no number, QUADR-0054, ADR-x": 0,
		"the A139 rule":                            0,
		"ADR-0054\nadr-0055, Adr-0056\n\nADR-0057": 4,
	} {
		if got := decisionCitations(text); got != want {
			t.Errorf("%q: counted %d citation(s), want %d", text, got, want)
		}
	}
}

// Every kind of file is read, a new migration included.
func TestTheDecisionCitationCensusReadsEveryFileAndRefusesAShortTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	want := map[string]int{
		"clean.go":                0,
		"backend/" + newMigration: 1,
		"Makefile":                1,
		"page.md":                 1,
		"ci.yml":                  1,
		"screen.tsx":              1,
		"scripts/go.sh":           1,
	}
	var files []string
	for path, count := range want {
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(strings.Repeat("cites ADR-0054\n", count)), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	census, err := decisionCitationCensus(files, root, nil, len(files))
	if err != nil || !maps.Equal(census, want) {
		t.Errorf("counted %v (%v), want %v", census, err, want)
	}
	if _, err := decisionCitationCensus(files, root, nil, len(files)+1); err == nil {
		t.Error("a census one file under its floor was accepted")
	}
}

func TestTheDecisionCitationCensusCountsTheSecondNumberingInTheContract(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for text, want := range map[string]int{
		"Agent-readable (A139)":               1,
		"(webhooks, A51; HTTPS-only)":         1,
		"held by A74, A107 and ADR-0054":      3,
		"HMAC-SHA256 on A4 paper, 0xA139, AA": 0,
	} {
		file := filepath.Join(root, "crm.yaml")
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		census, err := decisionCitationCensus([]string{file}, root, []string{"crm.yaml"}, 1)
		if err != nil || census["crm.yaml"] != want {
			t.Errorf("%q: counted %v (%v), want %d", text, census, err, want)
		}
	}
}

func TestTheDecisionCitationLedgerAnswersEveryPlantedShape(t *testing.T) {
	t.Parallel()
	contract := []string{"api/", "client.ts"}
	for _, planted := range []struct {
		name              string
		frozen, census    map[string]int
		findings, notices []string
	}{
		{"a file at its count", map[string]int{"a.go": 2}, map[string]int{"a.go": 2, "b.go": 0}, nil, nil},
		{"a new citation", nil, map[string]int{"a.go": 1}, []string{"State the rule itself; the record is not in this tree"}, nil},
		{"a count that rose", map[string]int{"a.go": 2}, map[string]int{"a.go": 3}, []string{"up from the frozen 2. State the rule itself"}, nil},
		{"two equal reductions, merged", map[string]int{"a.go": 4}, map[string]int{"a.go": 3}, nil, []string{"a.go: 3 decision record citation(s), below the 4"}},
		{"a file down to zero", map[string]int{"a.go": 1}, map[string]int{"a.go": 0}, nil, []string{"a.go: 0 decision record citation(s), below the 1"}},
		{"a deleted file", map[string]int{"a.go": 1}, nil, []string{"the line for a.go names no file"}, nil},
		{"a new migration", nil, map[string]int{newMigration: 1}, []string{"in a file that had none"}, nil},
		{"a contract source", nil, map[string]int{"api/crm.yaml": 1}, []string{"in the public contract, which holds none. State the rule itself"}, nil},
		{"a contract file with a ledger line", map[string]int{"client.ts": 1}, map[string]int{"client.ts": 1}, []string{"in the public contract"}, nil},
	} {
		census := map[string]int{"api/clean.yaml": 0, "client.ts": 0}
		maps.Copy(census, planted.census)
		findings, notices := decisionCitationFindings(planted.frozen, census, contract)
		if !slices.EqualFunc(findings, planted.findings, strings.Contains) {
			t.Errorf("%s: got findings %q, want one for each of %q", planted.name, findings, planted.findings)
		}
		if !slices.EqualFunc(notices, planted.notices, strings.Contains) {
			t.Errorf("%s: got notices %q, want one for each of %q", planted.name, notices, planted.notices)
		}
	}
	moved, _ := decisionCitationFindings(nil, map[string]int{"client.ts": 0}, contract)
	if want := []string{"contractSurface names api/"}; !slices.EqualFunc(moved, want, strings.Contains) {
		t.Errorf("a contract folder the census did not read: got findings %q, want one for each of %q", moved, want)
	}
}

func TestTheCountLedgerIsLoweredAndNeverRaised(t *testing.T) {
	t.Parallel()
	const before = "# header\n\nfell.go 5\ngone.go 1\nrose.go 2\nsame.go 3\n"
	frozen, err := parseCountLedger("ledger", before)
	if err != nil {
		t.Fatal(err)
	}
	census := map[string]int{"fell.go": 2, "rose.go": 4, "same.go": 3, "new.go": 1}
	after, lowered := lowerCountLedger(before, frozen, census)
	if want := "# header\n\nfell.go 2\nrose.go 2\nsame.go 3\n"; after != want {
		t.Errorf("the lowered ledger is %q, want %q", after, want)
	}
	if want := map[string]int{"fell.go": 2, "rose.go": 2, "same.go": 3}; !maps.Equal(lowered, want) {
		t.Errorf("the lowered counts are %v, want %v", lowered, want)
	}
	for _, malformed := range []string{"a.go", "a.go x", "a.go 0", "a.go 1 2", "a.go 1\na.go 2"} {
		if _, err := parseCountLedger("ledger", malformed); err == nil {
			t.Errorf("the ledger %q was accepted", malformed)
		}
	}
}
