// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// Every summary and description in api/crm.yaml is written in the English of ui-copy-style.md.
//
// A summary is a route verb's MCP title and its action's does line; a
// description reaches the agent bundle and the generated docs.

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

var dumpContractCopy = flag.String("dump-crm-copy", "",
	"write each api/crm.yaml summary and description that breaks the English copy style to this JSON file")

const copyContract = "api/crm.yaml"

var copyFields = []string{"summary", "description"}

type contractCopy struct {
	Path  string   `json:"path"`
	Field string   `json:"field"`
	Line  int      `json:"line"`
	Rules []string `json:"rules"`
	Text  string   `json:"text"`
	node  *yaml.Node
}

var operationSummary = regexp.MustCompile(`^paths\..+\.(?:` + strings.Join(slices.Sorted(maps.Keys(httpMethods)), "|") + `)\.summary$`)

var styleRuleID = regexp.MustCompile(`\((en\.[a-z-]+), `)

func readCopyContract(t *testing.T) *yaml.Node {
	t.Helper()
	raw, err := gatekit.ReadFile(copyContract)
	if err != nil {
		t.Fatalf("reading %s: %v", copyContract, err)
	}
	var root yaml.Node
	if err := unmarshalYAML(raw, &root); err != nil {
		t.Fatalf("parsing %s: %v", copyContract, err)
	}
	return &root
}

// contractCopyCensus is read from the decoded contract, without the walk's code.
type contractCopyCensus struct {
	copies     int
	operations []map[string]any
}

func readContractCopyCensus(t *testing.T) contractCopyCensus {
	t.Helper()
	return contractCopyCensus{copies: censusContractCopy(loadContractDocument(t)), operations: contractOperations(t)}
}

// walkContractCopy reads an alias where it is used, so its path names the place an agent meets it.
func walkContractCopy(node *yaml.Node, where string, found []contractCopy) []contractCopy {
	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			found = walkContractCopy(child, where, found)
		}
	case yaml.AliasNode:
		found = walkContractCopy(node.Alias, where, found)
	case yaml.SequenceNode:
		for i, child := range node.Content {
			found = walkContractCopy(child, fmt.Sprintf("%s[%s]", where, contractLabel(child, i)), found)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i].Value, aliased(node.Content[i+1])
			at := key
			if where != "" {
				at = where + "." + key
			}
			if slices.Contains(copyFields, key) && value.Kind == yaml.ScalarNode && value.Tag == "!!str" {
				found = append(found, contractCopy{Path: at, Field: key, Line: value.Line, Text: value.Value, node: value})
				continue
			}
			found = walkContractCopy(value, at, found)
		}
	}
	return found
}

func aliased(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

// contractLabel names a list element by its name member, which a reader can
// grep, and by its index otherwise.
func contractLabel(element *yaml.Node, index int) string {
	element = aliased(element)
	if element.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(element.Content); i += 2 {
			if element.Content[i].Value == "name" && element.Content[i+1].Kind == yaml.ScalarNode {
				return element.Content[i+1].Value
			}
		}
	}
	return fmt.Sprint(index)
}

//craft:ignore naked-any the node is any part of the decoded contract
func censusContractCopy(node any) int {
	count := 0
	member := func(key, child any) {
		name, named := key.(string)
		if _, prose := child.(string); prose && named && slices.Contains(copyFields, name) {
			count++
			return
		}
		count += censusContractCopy(child)
	}
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			member(key, child)
		}
	case map[any]any:
		for key, child := range value {
			member(key, child)
		}
	case []any:
		for _, child := range value {
			count += censusContractCopy(child)
		}
	}
	return count
}

func contractCopyShort(census contractCopyCensus, copies []contractCopy) []string {
	var short []string
	if len(copies) != census.copies {
		short = append(short, fmt.Sprintf("the walk read %d summaries and descriptions, and %s holds %d; "+
			"it passed over part of the contract", len(copies), copyContract, census.copies))
	}
	for _, operation := range census.operations {
		if summary, _ := operation["summary"].(string); summary == "" {
			short = append(short, fmt.Sprintf("%s operation %v has no summary, which is the title of its MCP verb",
				copyContract, operation["operationId"]))
		}
	}
	read := len(slices.DeleteFunc(slices.Clone(copies), func(said contractCopy) bool {
		return !operationSummary.MatchString(said.Path)
	}))
	if read < max(1, len(census.operations)) {
		short = append(short, fmt.Sprintf("the walk read %d operation summaries, and %s has %d operations",
			read, copyContract, len(census.operations)))
	}
	return short
}

func judgeContractCopy(t testing.TB, copies []contractCopy) []contractCopy {
	t.Helper()
	var failing []contractCopy
	for _, said := range copies {
		findings := &parityFindings{TB: t}
		langcopytest.EnglishMarkdown(findings, fmt.Sprintf("%s:%d %s", copyContract, said.Line, said.Path), said.Text)
		for _, message := range findings.messages {
			t.Errorf("%s", message)
			if rule := styleRuleID.FindStringSubmatch(message); rule != nil {
				said.Rules = append(said.Rules, rule[1])
			}
		}
		if len(findings.messages) > 0 {
			failing = append(failing, said)
		}
	}
	return failing
}

func checkContractCopy(t testing.TB, root *yaml.Node, census contractCopyCensus) []contractCopy {
	t.Helper()
	copies := walkContractCopy(root, "", nil)
	for _, short := range contractCopyShort(census, copies) {
		t.Errorf("%s", short)
	}
	return judgeContractCopy(t, copies)
}

func TestEverySummaryAndDescriptionOfTheContractIsWrittenInTheEnglishOfTheStylePage(t *testing.T) {
	t.Parallel()
	failing := checkContractCopy(t, readCopyContract(t), readContractCopyCensus(t))
	if *dumpContractCopy == "" {
		return
	}
	out, err := json.MarshalIndent(failing, "", "  ")
	if err != nil {
		t.Fatalf("encoding the failing copy: %v", err)
	}
	if err := os.WriteFile(*dumpContractCopy, append(out, '\n'), 0o644); err != nil {
		t.Fatalf("writing %s: %v", *dumpContractCopy, err)
	}
}

// A walk that passes over one summary or description, or over the operations,
// is short; so is an operation with no summary.
func TestAWalkThatPassesOverContractCopyIsShort(t *testing.T) {
	t.Parallel()
	census := readContractCopyCensus(t)
	copies := walkContractCopy(readCopyContract(t), "", nil)
	if short := contractCopyShort(census, copies); len(short) != 0 {
		t.Fatalf("the whole walk is already short: %v", short)
	}
	notOperation := func(said contractCopy) bool { return !operationSummary.MatchString(said.Path) }
	for _, tc := range []struct {
		name  string
		drop  func(said contractCopy) bool
		wants []string
	}{
		{"one description", func(said contractCopy) bool { return said.Path == firstDescription(copies) }, []string{"passed over part"}},
		{"every operation summary", func(said contractCopy) bool { return !notOperation(said) }, []string{"passed over part", "operation summaries"}},
		{"all but one operation summary", func(said contractCopy) bool { return !notOperation(said) && said.Path != firstOperation(copies) },
			[]string{"operation summaries"}},
	} {
		short := strings.Join(contractCopyShort(census, slices.DeleteFunc(slices.Clone(copies), tc.drop)), "\n")
		for _, want := range tc.wants {
			if !strings.Contains(short, want) {
				t.Errorf("a walk that skipped %s was not reported %q: %s", tc.name, want, short)
			}
		}
	}
	unsummarised := contractCopyCensus{copies: census.copies, operations: slices.Clone(census.operations)}
	unsummarised.operations[0] = map[string]any{"operationId": "plantedOperation"}
	if short := strings.Join(contractCopyShort(unsummarised, copies), "\n"); !strings.Contains(short, "plantedOperation has no summary") {
		t.Errorf("an operation with no summary was not named: %s", short)
	}
}

func firstDescription(copies []contractCopy) string {
	for _, said := range copies {
		if said.Field == "description" {
			return said.Path
		}
	}
	return ""
}

func firstOperation(copies []contractCopy) string {
	for _, said := range copies {
		if operationSummary.MatchString(said.Path) {
			return said.Path
		}
	}
	return ""
}

// A sentence planted at each kind of place the contract holds copy fails under
// that place's path. A code span holds wire text, and no prose.
func TestTheContractCopyWalkReportsWhatItIsGiven(t *testing.T) {
	t.Parallel()
	census := readContractCopyCensus(t)
	for _, tc := range []struct {
		name, plant, want string
		at                func(path string) bool
	}{
		{"nested schema property", " The plant — a dash.", "en.dash", nestedProperty},
		{"response", " Then we retry.", "en.we", pathMatches(`^paths\..*\.responses\.[^.]+\.description$`)},
		{"parameter", " The plant is colour.", "en.spelling", pathMatches(`^paths\..*\.parameters\[[^\]]+\]\.description$`)},
		{"operation summary", " It can't.", "en.contraction", operationSummary.MatchString},
		{"response named default", " The plant — a dash.", "en.dash", pathMatches(`\.responses\.default\.description$`)},
		{"property named description", " The plant — a dash.", "en.dash", pathMatches(`\.properties\.description\.description$`)},
		{"composed schema", " The plant — a dash.", "en.dash", pathMatches(`\.(?:allOf|oneOf|anyOf)\[\d+\]\..*description$`)},
		{"tag", " The plant — a dash.", "en.dash", pathMatches(`^tags\[[^\]]+\]\.description$`)},
		{"code span left open", " The `status — a dash.", "en.dash", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"code span", " Set `cancelled` or `--we`.", "", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"list item", "\n- One item.\n  * Another.", "", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"spaced hyphen", " It stops - then goes.", "en.dash", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"table", "\n\n| Lane | Means |\n|---|:---:|\n| due | Today |", "", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"table row with a dash", "\n\n| Lane | Means |\n|---|:---:|\n| due -- now | Today |", "en.dash",
			pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"list item with a spaced hyphen", "\n- It stops - then goes.", "en.dash", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := readCopyContract(t)
			path, ok := plantContractCopy(t, root, tc.at, tc.plant)
			if !ok {
				t.Fatalf("the contract has no passing %s to plant in", tc.name)
			}
			findings := &parityFindings{TB: t}
			checkContractCopy(findings, root, census)
			var at []string
			for _, message := range findings.messages {
				if strings.Contains(message, " "+path+" ") {
					at = append(at, message)
				}
			}
			got := strings.Join(at, "\n")
			if tc.want == "" && got != "" {
				t.Errorf("planting at %s reported findings, want none:\n%s", path, got)
			}
			if tc.want != "" && !strings.Contains(got, "("+tc.want+",") {
				t.Errorf("planting at %s reported %q, want %s", path, got, tc.want)
			}
		})
	}
}

func pathMatches(pattern string) func(string) bool { return regexp.MustCompile(pattern).MatchString }

func nestedProperty(path string) bool {
	return strings.HasPrefix(path, "components.schemas.") && strings.Count(path, ".properties.") >= 2 &&
		strings.HasSuffix(path, ".description")
}

// plantContractCopy appends plant to the first copy at a matching path that
// passes the style page, so only the plant can fail it.
func plantContractCopy(t testing.TB, root *yaml.Node, at func(string) bool, plant string) (string, bool) {
	t.Helper()
	for _, said := range walkContractCopy(root, "", nil) {
		if !at(said.Path) {
			continue
		}
		findings := &parityFindings{TB: t}
		langcopytest.EnglishMarkdown(findings, said.Path, said.Text)
		if len(findings.messages) == 0 {
			said.node.Value += plant
			return said.Path, true
		}
	}
	return "", false
}
