// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// Every summary, description and prose x- member of api/crm.yaml is written in the English of ui-copy-style.md.
//
// A summary is a route verb's MCP title and its action's does line; a
// description reaches the agent bundle and the generated docs. An x- note is
// read by whoever changes the contract.

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

const copyContract = "api/crm.yaml"

// copyFields are the members that hold a sentence. A sentence anywhere under an
// x- member and missing here makes the census short.
var copyFields = []string{
	"summary", "description",
	"x-deprecated-reason", "x-extension-note", "x-email-presentation-reason", "x-constraint", "x-consent-note",
	"confirmation_required_when",
}

type contractCopy struct {
	Path, Field, Text string
	Line              int
	node              *yaml.Node
}

func readCopyContract(t *testing.T) *yaml.Node {
	t.Helper()
	root, err := decodedCopyContract()
	if err != nil {
		t.Fatal(err)
	}
	return copyYAMLNode(root, map[*yaml.Node]*yaml.Node{})
}

// decodedCopyContract is the contract decoded once. readCopyContract hands out
// copies, because a plant case writes into the tree it is given.
var decodedCopyContract = sync.OnceValues(func() (*yaml.Node, error) {
	raw, err := gatekit.ReadFile(copyContract)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", copyContract, err)
	}
	var root yaml.Node
	if err := unmarshalYAML(raw, &root); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", copyContract, err)
	}
	return &root, nil
})

// copyYAMLNode copies a tree. An alias in the copy points at the copy of its
// anchor, so the copy shares nothing with the original.
func copyYAMLNode(node *yaml.Node, copies map[*yaml.Node]*yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	if done, ok := copies[node]; ok {
		return done
	}
	out := *node
	copies[node] = &out
	out.Alias = copyYAMLNode(node.Alias, copies)
	out.Content = make([]*yaml.Node, len(node.Content))
	for i, child := range node.Content {
		out.Content[i] = copyYAMLNode(child, copies)
	}
	return &out
}

// judgedCopy is one member as the style judge reads it: where it is and what it says.
type judgedCopy struct{ where, text string }

// copyJudgments holds what the judge said of each member. Every plant case
// judges the whole contract again, and only the planted member differs.
var copyJudgments sync.Map // judgedCopy -> []string

// judgeContractCopy reports what langcopytest.EnglishMarkdown says of text.
func judgeContractCopy(t testing.TB, where, text string) {
	t.Helper()
	for _, message := range contractCopyFindings(t, where, text) {
		t.Errorf("%s", message)
	}
}

func contractCopyFindings(t testing.TB, where, text string) []string {
	t.Helper()
	key := judgedCopy{where: where, text: text}
	if held, ok := copyJudgments.Load(key); ok {
		if messages, isMessages := held.([]string); isMessages {
			return messages
		}
	}
	findings := &parityFindings{TB: t}
	langcopytest.EnglishMarkdown(findings, where, text)
	copyJudgments.Store(key, findings.messages)
	return findings.messages
}

// contractCopyCensus is read from the decoded contract, without the walk's code.
// summaries holds the walk path of each operation's summary, and whether it has one.
// unwalked names each x- member that holds a sentence the walk does not read.
type contractCopyCensus struct {
	copies    int
	summaries map[string]bool
	unwalked  []string
}

func readContractCopyCensus(t *testing.T) contractCopyCensus {
	t.Helper()
	doc := loadContractDocument(t)
	census := contractCopyCensus{
		copies: censusContractCopy(doc), summaries: map[string]bool{}, unwalked: unwalkedContractProse(doc, ""),
	}
	paths, _ := doc["paths"].(map[string]any)
	for path, item := range paths {
		methods, _ := item.(map[string]any)
		for method, operation := range methods {
			if fields, isOperation := operation.(map[string]any); isOperation && httpMethods[method] {
				summary, _ := fields["summary"].(string)
				census.summaries["paths."+path+"."+method+".summary"] = summary != ""
			}
		}
	}
	return census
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
	if node != nil && node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

// contractLabel names a list element by its name member, which a reader can
// grep, and by its index otherwise. A parameter's name is unique only with its in.
func contractLabel(element *yaml.Node, index int) string {
	element = aliased(element)
	members := map[string]string{}
	if element.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(element.Content); i += 2 {
			if value := aliased(element.Content[i+1]); value.Kind == yaml.ScalarNode {
				members[element.Content[i].Value] = value.Value
			}
		}
	}
	switch name, in := members["name"], members["in"]; {
	case name != "" && in != "":
		return in + ":" + name
	case name != "":
		return name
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

// unwalkedContractProse names each x- member, nested ones by their outer
// member, that holds a string with a space and is not a string copyFields names.
//
//craft:ignore naked-any the node is any part of the decoded contract
func unwalkedContractProse(node any, extension string) []string {
	var found []string
	member := func(key, child any) {
		name, _ := key.(string)
		if _, said := child.(string); said && slices.Contains(copyFields, name) {
			return
		}
		within := extension
		if strings.HasPrefix(name, "x-") && within == "" {
			within = name
		}
		found = append(found, unwalkedContractProse(child, within)...)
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
			found = append(found, unwalkedContractProse(child, extension)...)
		}
	case string:
		if extension != "" && strings.Contains(strings.TrimSpace(value), " ") {
			found = append(found, extension)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func contractCopyShort(census contractCopyCensus, copies []contractCopy) []string {
	var short []string
	if len(copies) != census.copies {
		short = append(short, fmt.Sprintf("the walk read %d prose members, and %s holds %d; "+
			"it passed over part of the contract", len(copies), copyContract, census.copies))
	}
	for _, member := range census.unwalked {
		short = append(short, fmt.Sprintf("%s holds a sentence under %s, which is not in copyFields", copyContract, member))
	}
	for _, summary := range slices.Sorted(maps.Keys(census.summaries)) {
		if !census.summaries[summary] {
			short = append(short, fmt.Sprintf("%s has no %s, which is the title of its MCP verb", copyContract, summary))
		}
	}
	read := len(slices.DeleteFunc(slices.Clone(copies), func(said contractCopy) bool { return !census.summaries[said.Path] }))
	if read < max(1, len(census.summaries)) {
		short = append(short, fmt.Sprintf("the walk read %d operation summaries, and %s has %d operations",
			read, copyContract, len(census.summaries)))
	}
	return short
}

func checkContractCopy(t testing.TB, root *yaml.Node, census contractCopyCensus) {
	t.Helper()
	copies := walkContractCopy(root, "", nil)
	for _, short := range contractCopyShort(census, copies) {
		t.Errorf("%s", short)
	}
	for _, said := range copies {
		judgeContractCopy(t, fmt.Sprintf("%s:%d %s", copyContract, said.Line, said.Path), said.Text)
	}
}

func TestEveryProseMemberOfTheContractIsWrittenInTheEnglishOfTheStylePage(t *testing.T) {
	t.Parallel()
	checkContractCopy(t, readCopyContract(t), readContractCopyCensus(t))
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
	notOperation := func(said contractCopy) bool { return !census.summaries[said.Path] }
	for _, tc := range []struct {
		name  string
		drop  func(said contractCopy) bool
		wants []string
	}{
		{"one description", func(said contractCopy) bool { return said.Path == firstDescription(copies) }, []string{"passed over part"}},
		{"every operation summary", func(said contractCopy) bool { return !notOperation(said) }, []string{"passed over part", "operation summaries"}},
		{
			"all but one operation summary", func(said contractCopy) bool {
				return !notOperation(said) && said.Path != firstOperation(census, copies)
			},
			[]string{"operation summaries"},
		},
	} {
		short := strings.Join(contractCopyShort(census, slices.DeleteFunc(slices.Clone(copies), tc.drop)), "\n")
		for _, want := range tc.wants {
			if !strings.Contains(short, want) {
				t.Errorf("a walk that skipped %s was not reported %q: %s", tc.name, want, short)
			}
		}
	}
	unsummarised := contractCopyCensus{copies: census.copies, summaries: maps.Clone(census.summaries)}
	unsummarised.summaries[firstOperation(census, copies)] = false
	if short := strings.Join(contractCopyShort(unsummarised, copies), "\n"); !strings.Contains(short, "has no "+firstOperation(census, copies)) {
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

func firstOperation(census contractCopyCensus, copies []contractCopy) string {
	for _, said := range copies {
		if census.summaries[said.Path] {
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
		{"operation summary", " It can't.", "en.contraction", func(path string) bool { return census.summaries[path] }},
		{"response named default", " The plant — a dash.", "en.dash", pathMatches(`\.responses\.default\.description$`)},
		{"property named description", " The plant — a dash.", "en.dash", pathMatches(`\.properties\.description\.description$`)},
		{"composed schema", " The plant — a dash.", "en.dash", pathMatches(`\.(?:allOf|oneOf|anyOf)\[\d+\]\..*description$`)},
		{"tag", " The plant — a dash.", "en.dash", pathMatches(`^tags\[[^\]]+\]\.description$`)},
		{"code span left open", " The `status — a dash.", "en.dash", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"code span", " Set `cancelled` or `--we`.", "", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"list item", "\n- One item.\n  * Another.", "", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"spaced hyphen", " It stops - then goes.", "en.dash", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"table", "\n\n| Lane | Means |\n|---|:---:|\n| due | Today |", "", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{
			"table row with a dash", "\n\n| Lane | Means |\n|---|:---:|\n| due -- now | Today |", "en.dash",
			pathMatches(`^components\.schemas\.[^.]+\.description$`),
		},
		{"list item with a spaced hyphen", "\n- It stops - then goes.", "en.dash", pathMatches(`^components\.schemas\.[^.]+\.description$`)},
		{"deprecation reason", " The plant — a dash.", "en.dash", pathMatches(`\.x-deprecated-reason$`)},
		{"extension note", " The plant — a dash.", "en.dash", pathMatches(`\.x-extension-note$`)},
		{"email presentation reason", " Then we retry.", "en.we", pathMatches(`\.x-email-presentation-reason$`)},
		{
			"confirmation rule of an MCP verb", " The plant — a dash.", "en.dash",
			pathMatches(`\.x-mcp-tool\.confirmation_required_when$`),
		},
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

// A sentence under an x- member that copyFields does not name is reported by
// that member, nested or not. A word, a walked member and a member that is no
// extension are not.
func TestTheCensusNamesAnExtensionSentenceTheWalkDoesNotRead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		doc  map[string]any
		want []string
	}{
		{
			"x- member",
			map[string]any{"paths": map[string]any{"/plant": map[string]any{"x-plant-note": "Some words here."}}},
			[]string{"x-plant-note"},
		},
		{
			"member nested in an x- mapping",
			map[string]any{"x-mcp-tool": map[string]any{"when": "the target is won"}},
			[]string{"x-mcp-tool"},
		},
		{"x- list", map[string]any{"x-plant-list": []any{"one", "two words"}}, []string{"x-plant-list"}},
		{"one word", map[string]any{"x-human-only-reason": "covered"}, nil},
		{"walked member", map[string]any{"x-deprecated-reason": "Retired with its behavior."}, nil},
		{
			"walked member holding a mapping",
			map[string]any{"x-review": map[string]any{"description": map[string]any{"reason": "Then we retry."}}},
			[]string{"x-review"},
		},
		{"no extension", map[string]any{"title": "Two words"}, nil},
	} {
		if got := unwalkedContractProse(tc.doc, ""); !slices.Equal(got, tc.want) {
			t.Errorf("%s: the census named %v, want %v", tc.name, got, tc.want)
		}
	}
	census := contractCopyCensus{unwalked: []string{"x-plant-note"}}
	if short := strings.Join(contractCopyShort(census, nil), "\n"); !strings.Contains(short, "under x-plant-note") {
		t.Errorf("an unread x- sentence was not reported: %s", short)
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
		if len(contractCopyFindings(t, said.Path, said.Text)) == 0 {
			said.node.Value += plant
			return said.Path, true
		}
	}
	return "", false
}

// operationWords answers, by catalog route, the prose members its api/crm.yaml
// operation reaches. They are its own, its path's parameters' and
// those of every component it refers to. Whitespace is collapsed as
// gen-agentpolicy writes a body field's description.
type operationWords struct {
	doc  *yaml.Node
	base string
}

func readOperationWords(t *testing.T) operationWords {
	t.Helper()
	doc := aliased(readCopyContract(t).Content[0])
	servers := aliased(yamlMember(doc, "servers"))
	if servers == nil || len(servers.Content) == 0 {
		t.Fatalf("%s names no server, so no route can be read against its paths", copyContract)
	}
	address, err := url.Parse(yamlMember(aliased(servers.Content[0]), "url").Value)
	if err != nil {
		t.Fatalf("%s names a server address that does not parse: %v", copyContract, err)
	}
	return operationWords{doc: doc, base: address.Path}
}

// operation answers the path item and the operation that serve route.
func (w operationWords) operation(route string) (item, operation *yaml.Node) {
	method, pattern, _ := strings.Cut(route, " ")
	path, based := strings.CutPrefix(pattern, w.base)
	if !based {
		return nil, nil
	}
	item = yamlMember(yamlMember(w.doc, "paths"), path)
	return item, yamlMember(item, strings.ToLower(method))
}

// summary answers the summary of route's operation, collapsed as the catalog prints it.
func (w operationWords) summary(route string) string {
	_, operation := w.operation(route)
	if said := yamlMember(operation, "summary"); said != nil {
		return strings.Join(strings.Fields(said.Value), " ")
	}
	return ""
}

// of answers the words of route, and false when no operation serves it.
func (w operationWords) of(route string) (map[string]bool, bool) {
	item, operation := w.operation(route)
	if operation == nil {
		return nil, false
	}
	words, seen := map[string]bool{}, map[*yaml.Node]bool{}
	var visit func(node *yaml.Node)
	visit = func(node *yaml.Node) {
		if node = aliased(node); node == nil || seen[node] {
			return
		}
		seen[node] = true
		for _, said := range walkContractCopy(node, "", nil) {
			words[strings.Join(strings.Fields(said.Text), " ")] = true
		}
		for _, ref := range yamlRefs(node) {
			kind, name, _ := strings.Cut(strings.TrimPrefix(ref, "#/components/"), "/")
			visit(yamlMember(yamlMember(yamlMember(w.doc, "components"), kind), name))
		}
	}
	visit(operation)
	visit(yamlMember(item, "parameters"))
	return words, true
}

func yamlMember(node *yaml.Node, key string) *yaml.Node {
	if node = aliased(node); node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return aliased(node.Content[i+1])
		}
	}
	return nil
}

func yamlRefs(node *yaml.Node) []string {
	var refs []string
	switch node = aliased(node); node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if value := aliased(node.Content[i+1]); node.Content[i].Value == "$ref" && value.Kind == yaml.ScalarNode {
				refs = append(refs, value.Value)
				continue
			}
			refs = append(refs, yamlRefs(node.Content[i+1])...)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			refs = append(refs, yamlRefs(child)...)
		}
	}
	return refs
}
