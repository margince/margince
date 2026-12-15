// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

// The tool catalog a client is served is written in the English of ui-copy-style.md.
//
// The corpus is docs/reference/mcp-info.json, which
// TestPublishedMCPSurfaceMatchesWhatAClientIsServed holds to the wiring. The
// member holding a string decides whether it is copy or a wire name, and a
// member with no rule fails.

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

// catalogCopyParts are the parts of the catalog the walk must each read. Each
// census counts that part's copy from the JSON, without the walk.
// The census of each part is every sentence the walk must read there; a walk
// that reads fewer passed over some.
var catalogCopyParts = []struct {
	part   string
	holds  func(where string) bool
	census func(catalog map[string]any) int
}{
	{"tools", catalogUnder(".tools."), censusMember("tools")},
	{"input schemas", func(where string) bool { return strings.Contains(where, ".inputSchema.") }, censusInputSchemas},
	{"resources", catalogUnder(".resources."), censusMember("resources")},
	{"documents", catalogUnder(".documents."), censusDocuments},
	{"action catalog", catalogUnder(".action_catalog."), censusMember("action_catalog")},
}

func catalogUnder(prefix string) func(string) bool {
	return func(where string) bool { return strings.HasPrefix(where, prefix) }
}

func censusMember(member string) func(map[string]any) int {
	return func(catalog map[string]any) int {
		return censusCopy(catalog[member], member, contractSummaries(catalog), nil)
	}
}

// censusCopy counts the strings under a copy member. It leaves out the members a
// contract action copies from api/crm.yaml. It leaves out a text a tool only
// repeats from its contract summaries, which contract holds by tool.
//
//craft:ignore naked-any the node is any part of the decoded catalog
func censusCopy(node any, key string, contract map[string]map[string]string, summaries map[string]string) int {
	count := 0
	switch value := node.(type) {
	case map[string]any:
		route, routed := value["route"].(string)
		for member, child := range value {
			if !routed || !contractRoute.MatchString(route) || !slices.Contains(contractMembers, member) {
				count += censusCopy(child, member, contract, summaries)
			}
		}
	case []any:
		for _, child := range value {
			count += censusCopy(child, key, contract, toolSummaries(contract, key, child, summaries))
		}
	case string:
		if catalogMembers[key] == catalogProse && ownLines(value, summaries) != "" {
			count = 1
		}
	}
	return count
}

// toolSummaries are the contract summaries of the tool an element of the tool
// list is, or of the tool around any other node.
//
//craft:ignore naked-any the element is any part of the decoded catalog
func toolSummaries(contract map[string]map[string]string, key string, element any, around map[string]string) map[string]string {
	if key != "tools" {
		return around
	}
	if fields, ok := element.(map[string]any); ok {
		if name, named := fields["name"].(string); named {
			return contract[name]
		}
	}
	return nil
}

func censusInputSchemas(catalog map[string]any) int {
	count := 0
	tools, ok := catalog["tools"].(map[string]any)
	if !ok {
		return 0
	}
	list, ok := tools["tools"].([]any)
	if !ok {
		return 0
	}
	contract := contractSummaries(catalog)
	for _, tool := range list {
		if fields, ok := tool.(map[string]any); ok {
			count += censusCopy(fields["inputSchema"], "inputSchema", contract, toolSummaries(contract, "tools", tool, nil))
		}
	}
	return count
}

// censusDocuments counts the distinct strings of each resource body.
// Not catalogValues: a census that shares the walk's code passes when the walk skips.
func censusDocuments(catalog map[string]any) int {
	documents, ok := catalog["documents"].(map[string]any)
	if !ok {
		return 0
	}
	count := 0
	for _, body := range documents {
		text, ok := body.(string)
		if !ok {
			continue
		}
		var decoded any
		if json.Unmarshal([]byte(text), &decoded) != nil {
			count++
			continue
		}
		distinct := map[string]bool{}
		var leaves func(any)
		leaves = func(node any) {
			switch value := node.(type) {
			case map[string]any:
				for _, child := range value {
					leaves(child)
				}
			case []any:
				for _, child := range value {
					leaves(child)
				}
			case string:
				distinct[value] = true
			}
		}
		leaves(decoded)
		count += len(distinct)
	}
	return count
}

type catalogMember uint8

const (
	catalogProse catalogMember = iota + 1
	catalogWire
	// catalogNamed members map a name the data chooses to a schema or an action list.
	catalogNamed
	catalogDocuments
)

var catalogMembers = map[string]catalogMember{
	"description": catalogProse, "title": catalogProse, "does": catalogProse, "how_to_call": catalogProse,
	"ask_user_first_means": catalogProse, "instructions": catalogProse, "note": catalogProse,

	"name": catalogWire, "type": catalogWire, "format": catalogWire, "enum": catalogWire, "required": catalogWire,
	"pattern": catalogWire, "uri": catalogWire, "mimeType": catalogWire, "resourceUri": catalogWire,
	"visibility": catalogWire, "cacheScope": catalogWire, "resultType": catalogWire, "version": catalogWire,
	"default": catalogWire, "examples": catalogWire, "x-enum-varnames": catalogWire, "x-extensible-enum": catalogWire,
	"x-response-only-values": catalogWire, "router": catalogWire, "route": catalogWire, "action": catalogWire,
	"ids": catalogWire, "largest_tool": catalogWire, "scopes": catalogWire,

	"properties": catalogNamed, "patternProperties": catalogNamed, "action_catalog": catalogNamed,
	"documents": catalogDocuments,
}

// contractRoute marks an action the catalog describes from api/crm.yaml; the gate reads the text modules/agents writes.
var contractRoute = regexp.MustCompile(`^(?:GET|POST|PUT|PATCH|DELETE) /`)

// contractMembers are the members of a contract action copied from its api/crm.yaml operation.
var contractMembers = []string{"does", "body", "query"}

// catalogCopy is one sentence of the catalog and the JSON path it sits at.
type catalogCopy struct{ where, text string }

type catalogCopyWalk struct {
	// contract maps a router to the summary each of its contract actions takes from api/crm.yaml.
	contract map[string]map[string]string
	tool     string
	copies   []catalogCopy
	wire     []catalogCopy
	unread   []string
}

//craft:ignore naked-any a decoded JSON document IS map[string]any, []any and string
func walkCatalogCopy(catalog any) catalogCopyWalk {
	walk := catalogCopyWalk{contract: contractSummaries(catalog)}
	walk.node("", "", catalog)
	return walk
}

// contractSummaries reads, per router, the summary of each action the catalog
// routes to an api/crm.yaml operation.
//
//craft:ignore naked-any a decoded JSON document IS map[string]any, []any and string
func contractSummaries(catalog any) map[string]map[string]string {
	summaries := map[string]map[string]string{}
	for router, actions := range catalogActions(catalog) {
		for _, action := range actions {
			route, routed := action["route"].(string)
			name, named := action["action"].(string)
			does, described := action["does"].(string)
			if routed && named && described && contractRoute.MatchString(route) {
				if summaries[router] == nil {
					summaries[router] = map[string]string{}
				}
				summaries[router][name] = does
			}
		}
	}
	return summaries
}

// catalogActions lists each router's actions; a part of another shape is
// left to the walk, which reports it.
//
//craft:ignore naked-any a decoded JSON document IS map[string]any, []any and string
func catalogActions(catalog any) map[string][]map[string]any {
	found := map[string][]map[string]any{}
	root, ok := catalog.(map[string]any)
	if !ok {
		return found
	}
	routers, ok := root["action_catalog"].(map[string]any)
	if !ok {
		return found
	}
	for router, described := range routers {
		fields, ok := described.(map[string]any)
		if !ok {
			continue
		}
		actions, ok := fields["actions"].([]any)
		if !ok {
			continue
		}
		for _, entry := range actions {
			if action, ok := entry.(map[string]any); ok {
				found[router] = append(found[router], action)
			}
		}
	}
	return found
}

// ownLines drops each "action: sentence" line of a router's tool text that is
// a contract action's lead sentence, keeping every line the agents module wrote.
func ownLines(text string, summaries map[string]string) string {
	var kept []string
	for line := range strings.SplitSeq(text, "\n") {
		action, said, _ := strings.Cut(line, ": ")
		if does, routed := summaries[action]; routed && said == leadSentence(does) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// leadSentence is a summary up to its first sentence's period, as the agents
// module's actionSentences cuts it for a route verb's line.
func leadSentence(summary string) string {
	if end := strings.Index(summary, ". "); end >= 0 {
		summary = summary[:end]
	}
	return strings.TrimSuffix(strings.TrimSpace(summary), ".")
}

//craft:ignore naked-any the node is any part of the decoded catalog
func (w *catalogCopyWalk) node(where, key string, node any) {
	switch value := node.(type) {
	case map[string]any:
		route, routed := value["route"].(string)
		contract := routed && contractRoute.MatchString(route)
		for _, member := range slices.Sorted(maps.Keys(value)) {
			if !contract || !slices.Contains(contractMembers, member) {
				w.member(where+"."+member, member, value[member])
			}
		}
	case []any:
		outer := w.tool
		for i, child := range value {
			label := catalogLabel(child, i)
			if key == "tools" {
				w.tool = label
			}
			w.node(fmt.Sprintf("%s[%s]", where, label), key, child)
		}
		w.tool = outer
	case string:
		switch catalogMembers[key] {
		case catalogProse:
			if own := ownLines(value, w.contract[w.tool]); own != "" {
				w.copies = append(w.copies, catalogCopy{where, own})
			}
		case catalogWire:
		default:
			w.unread = append(w.unread, where)
		}
	}
}

//craft:ignore naked-any the child is any part of the decoded catalog
func (w *catalogCopyWalk) member(where, key string, child any) {
	named, ok := child.(map[string]any)
	switch {
	case !ok:
		w.node(where, key, child)
	case catalogMembers[key] == catalogNamed:
		for _, name := range slices.Sorted(maps.Keys(named)) {
			w.node(where+"."+name, "", named[name])
		}
	case catalogMembers[key] == catalogDocuments:
		for _, uri := range slices.Sorted(maps.Keys(named)) {
			w.document(where+"."+uri, named[uri])
		}
	default:
		w.node(where, key, child)
	}
}

// document reads a resource body. Its members are named by the resource rather
// than by a schema, so every string in it is read as copy.
//
//craft:ignore naked-any a resource body decodes to any JSON shape
func (w *catalogCopyWalk) document(where string, body any) {
	text, ok := body.(string)
	if !ok {
		w.unread = append(w.unread, where)
		return
	}
	var decoded any
	if json.Unmarshal([]byte(text), &decoded) != nil {
		w.copies = append(w.copies, catalogCopy{where, text})
		return
	}
	w.recordFieldsWire(where, decoded)

	for _, said := range sortedCatalogKeys(catalogValues(decoded)) {
		w.copies = append(w.copies, catalogCopy{where, said})
	}
}

// catalogValues collects the string values of a decoded document, without its member names.
//
//craft:ignore naked-any a decoded JSON document IS map[string]any, []any and string
func catalogValues(node any) map[string]struct{} {
	found := map[string]struct{}{}
	var walk func(any)
	walk = func(n any) {
		switch value := n.(type) {
		case map[string]any:
			for _, child := range value {
				walk(child)
			}
		case []any:
			for _, child := range value {
				walk(child)
			}
		case string:
			found[value] = struct{}{}
		}
	}
	walk(node)
	return found
}

// catalogLabel names an array element by its tool or action name, which a
// reader can grep, and by its index otherwise.
//
//craft:ignore naked-any the element is any part of the decoded catalog
func catalogLabel(element any, index int) string {
	if fields, ok := element.(map[string]any); ok {
		for _, key := range []string{"name", "action"} {
			if label, ok := fields[key].(string); ok {
				return label
			}
		}
	}
	return fmt.Sprint(index)
}

//craft:ignore naked-any the decoded catalog is map[string]any, []any and string
func readPublishedCatalog(t *testing.T) any {
	t.Helper()
	source, err := gatekit.ReadFile(publishedCatalog)
	if err != nil {
		t.Fatalf("reading the published catalog: %v", err)
	}
	var catalog any
	if err := json.Unmarshal(source, &catalog); err != nil {
		t.Fatalf("parsing the published catalog: %v", err)
	}
	return catalog
}

// checkCatalogCopy holds each distinct sentence to the style page once, named
// by the first place it sits.
func checkCatalogCopy(t testing.TB, catalog map[string]any) {
	t.Helper()
	walk := walkCatalogCopy(catalog)
	for _, short := range catalogShortParts(catalog, walk) {
		t.Errorf("%s", short)
	}
	for _, where := range walk.unread {
		t.Errorf("%s holds a string under a member catalogMembers has no rule for; "+
			"say whether it is copy a model reads or a wire value", where)
	}
	seen := map[string]bool{}
	for _, said := range walk.copies {
		if !seen[said.text] {
			seen[said.text] = true
			langcopytest.EnglishText(t, said.where, said.text)
		}
	}
}

// catalogShortParts names each part the walk read under its floor.
func catalogShortParts(catalog map[string]any, walk catalogCopyWalk) []string {
	var short []string
	for _, part := range catalogCopyParts {
		held := part.census(catalog)
		if read := len(slices.DeleteFunc(append(slices.Clone(walk.copies), walk.wire...), func(said catalogCopy) bool {
			return !part.holds(said.where)
		})); read < max(1, held) {
			short = append(short, fmt.Sprintf("read %d of the %d sentence(s) in the catalog's %s, which it must read whole; "+
				"the walk passed over part of it, or the part is gone", read, held, part.part))
		}
	}
	return short
}

// A walk that passes over a part the catalog still holds, or over one sentence
// of it, is short there.
func TestAWalkThatPassesOverAPartIsShortThere(t *testing.T) {
	t.Parallel()
	catalog, ok := readPublishedCatalog(t).(map[string]any)
	if !ok {
		t.Fatalf("%s is not a JSON object", publishedCatalog)
	}
	for _, part := range catalogCopyParts {
		for _, skip := range []struct {
			what string
			n    int
		}{{"every sentence", -1}, {"one sentence", 1}} {
			walk := walkCatalogCopy(catalog)
			left := skip.n
			walk.copies = slices.DeleteFunc(walk.copies, func(said catalogCopy) bool {
				if left == 0 || !part.holds(said.where) {
					return false
				}
				left--
				return true
			})
			short := catalogShortParts(catalog, walk)
			if !strings.Contains(strings.Join(short, "\n"), "in the catalog's "+part.part+",") {
				t.Errorf("a walk that skipped %s of the %s was not reported short: %v", skip.what, part.part, short)
			}
		}
	}
}

func TestTheToolCatalogIsWrittenInTheEnglishOfTheStylePage(t *testing.T) {
	t.Parallel()
	catalog, ok := readPublishedCatalog(t).(map[string]any)
	if !ok {
		t.Fatalf("%s is not a JSON object", publishedCatalog)
	}
	checkCatalogCopy(t, catalog)
}

// A sentence planted at each kind of place the catalog holds copy fails. A
// contract action's text stays unread, and an unknown member fails.
func TestTheCatalogCopyWalkReportsWhatItIsGiven(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		plant func(catalog map[string]any) bool
		want  string
	}{
		{"tool description", plantIn("tools", "tools", 0, "description"), "uses a dash"},
		{"router action list", plantActionList, "uses a dash"},
		{"shortened contract line", plantShortenedLine, "uses a dash"},
		{"nested input description", plantNested, "uses a British spelling"},
		{"router how to call", plantRouter("how_to_call"), "uses a dash"},
		{"in-process action", plantInProcessAction, "uses a British spelling"},
		{"resource title", plantIn("resources", "resources", 0, "title"), "uses a dash"},
		{"text document", plantDocument(plantedBritish), "uses a British spelling"},
		{"JSON document", plantDocument(`{"model":"` + plantedBritish + `"}`), "uses a British spelling"},
		{"unknown member", plantUnknownMember, "no rule for"},
		{"unknown member of a contract action", plantUnknownContractMember, "no rule for"},
		{"no tools", dropPart("tools"), "in the catalog's tools,"},
		{"no input schemas", dropInputSchemas, "in the catalog's input schemas,"},
		{"no resources", dropPart("resources"), "in the catalog's resources,"},
		{"no documents", dropPart("documents"), "in the catalog's documents,"},
		{"no action catalog", dropPart("action_catalog"), "in the catalog's action catalog,"},
		{"contract action", plantContractAction, ""},
		{"router action list of contract lines only", plantContractLinesOnly, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			catalog, ok := readPublishedCatalog(t).(map[string]any)
			if !ok || !tc.plant(catalog) {
				t.Fatalf("the catalog has no place to plant %s", tc.name)
			}
			findings := &parityFindings{TB: t}
			checkCatalogCopy(findings, catalog)
			got := strings.Join(findings.messages, "\n")
			if tc.want == "" && got != "" {
				t.Errorf("planting at %s reported findings, want none:\n%s", tc.name, got)
			}
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Errorf("planting at %s reported %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

const (
	plantedDash    = " The plant — a dash."
	plantedBritish = " The plant is colour."
)

func plantIn(top, list string, index int, field string) func(map[string]any) bool {
	return func(catalog map[string]any) bool {
		parent, ok := catalog[top].(map[string]any)
		if !ok {
			return false
		}
		items, ok := parent[list].([]any)
		if !ok || len(items) <= index {
			return false
		}
		return appendTo(items[index], field, plantedDash)
	}
}

//craft:ignore naked-any the member is any part of the decoded catalog
func appendTo(object any, field, plant string) bool {
	fields, ok := object.(map[string]any)
	if !ok {
		return false
	}
	text, ok := fields[field].(string)
	if ok {
		fields[field] = text + plant
	}
	return ok
}

// plantActionList adds a line of the router's own beside the lines it repeats from contract summaries.
func plantActionList(catalog map[string]any) bool {
	action, ok := actionArgument(catalog, "change_activities")
	return ok && appendTo(action, "description", "\nown_line:"+plantedDash)
}

// plantContractLinesOnly leaves a router's action list only the lines it repeats
// from contract summaries. The walk reads none of it, and no census asks it to.
func plantContractLinesOnly(catalog map[string]any) bool {
	action, ok := actionArgument(catalog, "change_activities")
	if !ok {
		return false
	}
	text, ok := action["description"].(string)
	if !ok {
		return false
	}
	summaries := contractSummaries(catalog)["change_activities"]
	var repeated []string
	for line := range strings.SplitSeq(text, "\n") {
		if ownLines(line, summaries) == "" {
			repeated = append(repeated, line)
		}
	}
	action["description"] = strings.Join(repeated, "\n")
	return len(repeated) > 0
}

// plantShortenedLine cuts a repeated contract line short at a word and adds the
// plant. The line is then the agents module's own words, not the contract's.
func plantShortenedLine(catalog map[string]any) bool {
	action, ok := actionArgument(catalog, "change_activities")
	if !ok {
		return false
	}
	text, ok := action["description"].(string)
	if !ok {
		return false
	}
	summaries := contractSummaries(catalog)["change_activities"]
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if ownLines(line, summaries) != "" {
			continue
		}
		if word := strings.LastIndexByte(line, ' '); word > strings.Index(line, ": ")+1 {
			lines[i] = line[:word] + plantedDash
			action["description"] = strings.Join(lines, "\n")
			return true
		}
	}
	return false
}

// actionArgument is the schema of a router tool's action argument.
func actionArgument(catalog map[string]any, tool string) (map[string]any, bool) {
	tools, ok := catalog["tools"].(map[string]any)
	if !ok {
		return nil, false
	}
	list, ok := tools["tools"].([]any)
	if !ok {
		return nil, false
	}
	for _, entry := range list {
		fields, ok := entry.(map[string]any)
		if !ok || fields["name"] != tool {
			continue
		}
		schema, ok := fields["inputSchema"].(map[string]any)
		if !ok {
			return nil, false
		}
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			return nil, false
		}
		action, ok := properties["action"].(map[string]any)
		return action, ok
	}
	return nil, false
}

// plantNested finds an input property description inside an array's items.
func plantNested(catalog map[string]any) bool {
	return plantFirst(catalog["tools"], func(where string) bool {
		return strings.Contains(where, ".items.") && strings.HasSuffix(where, ".description")
	}, plantedBritish)
}

func plantRouter(field string) func(map[string]any) bool {
	return func(catalog map[string]any) bool {
		return plantFirst(catalog["action_catalog"], func(where string) bool {
			return strings.HasSuffix(where, "."+field)
		}, plantedDash)
	}
}

func plantInProcessAction(catalog map[string]any) bool {
	return plantFirst(catalog["action_catalog"], func(where string) bool {
		return strings.Contains(where, ".body.") && strings.HasSuffix(where, ".description")
	}, plantedBritish)
}

func plantDocument(body string) func(map[string]any) bool {
	return func(catalog map[string]any) bool {
		documents, ok := catalog["documents"].(map[string]any)
		if !ok {
			return false
		}
		documents["margince://schema/analytics"] = body
		return true
	}
}

func plantUnknownMember(catalog map[string]any) bool {
	tools, ok := catalog["tools"].(map[string]any)
	if !ok {
		return false
	}
	tools["summary"] = plantedDash
	return true
}

// plantContractAction plants in the summary a routed action carries from api/crm.yaml.
func plantContractAction(catalog map[string]any) bool {
	return plantInContractAction(catalog, func(action map[string]any) bool {
		return appendTo(action, "does", plantedDash)
	})
}

// plantUnknownContractMember adds a member no rule names to a contract action.
func plantUnknownContractMember(catalog map[string]any) bool {
	return plantInContractAction(catalog, func(action map[string]any) bool {
		action["zzz"] = plantedDash
		return true
	})
}

func plantInContractAction(catalog map[string]any, plant func(action map[string]any) bool) bool {
	actions := catalogActions(catalog)
	for _, router := range slices.Sorted(maps.Keys(actions)) {
		for _, action := range actions[router] {
			if route, ok := action["route"].(string); ok && contractRoute.MatchString(route) {
				return plant(action)
			}
		}
	}
	return false
}

// dropPart removes one part of the catalog, which its floor must notice.
func dropPart(part string) func(map[string]any) bool {
	return func(catalog map[string]any) bool {
		_, held := catalog[part]
		delete(catalog, part)
		return held
	}
}

// dropInputSchemas removes every tool's input schema and keeps the rest of each tool.
func dropInputSchemas(catalog map[string]any) bool {
	tools, ok := catalog["tools"].(map[string]any)
	if !ok {
		return false
	}
	list, ok := tools["tools"].([]any)
	for _, tool := range list {
		if fields, isTool := tool.(map[string]any); isTool {
			delete(fields, "inputSchema")
		}
	}
	return ok && len(list) > 0
}

// plantFirst appends plant to the first copy the walk reads at a path matching
// at. The plant then sits where the walk is known to look.
//
//craft:ignore naked-any the subtree is any part of the decoded catalog
func plantFirst(subtree any, at func(where string) bool, plant string) bool {
	walk := catalogCopyWalk{}
	walk.node("", "", subtree)
	for _, said := range walk.copies {
		if at(said.where) {
			return plantText(subtree, said.text, plant)
		}
	}
	return false
}

// plantText appends plant to the first string member equal to text.
//
//craft:ignore naked-any the subtree is any part of the decoded catalog
func plantText(subtree any, text, plant string) bool {
	switch value := subtree.(type) {
	case map[string]any:
		if route, ok := value["route"].(string); ok && contractRoute.MatchString(route) {
			return false
		}
		for _, key := range slices.Sorted(maps.Keys(value)) {
			if said, ok := value[key].(string); ok && said == text {
				value[key] = said + plant
				return true
			}
			if plantText(value[key], text, plant) {
				return true
			}
		}
	case []any:
		for _, child := range value {
			if plantText(child, text, plant) {
				return true
			}
		}
	}
	return false
}

// checkContractActionWords fails a contract action's sentence that its own
// api/crm.yaml operation does not say, which the walk above leaves unread. A
// head the catalog puts before a contract sentence is its own copy. A sentence
// is read again as printed, since a Markdown list collapsed onto one line
// prints its markers as spaced hyphens.
//
//craft:ignore naked-any the catalog is decoded JSON, as readPublishedCatalog answers it
func checkContractActionWords(t testing.TB, catalog any, contract operationWords) {
	t.Helper()
	actions, routed, described := catalogActions(catalog), 0, 0
	for _, router := range slices.Sorted(maps.Keys(actions)) {
		for _, action := range actions[router] {
			route, _ := action["route"].(string)
			if !contractRoute.MatchString(route) {
				continue
			}
			routed++
			own, served := contract.of(route)
			if !served {
				t.Errorf(".action_catalog.%s[%v] routes to %s, which no operation of %s serves", router, action["action"], route, copyContract)
			}
			summary := map[string]bool{contract.summary(route): true}
			for _, member := range contractMembers {
				where := fmt.Sprintf(".action_catalog.%s[%v].%s", router, action["action"], member)
				words, own := contractActionWords(action[member], member), own
				if member == "does" {
					words, own = doesLine(t, where, action[member]), summary
					described += min(1, len(words))
				}
				for _, said := range words {
					head, tail, cut := strings.Cut(said, ": ")
					switch {
					case own[said]:
						langcopytest.EnglishMarkdown(t, where, said)
					case cut && own[tail]:
						langcopytest.EnglishText(t, where, head)
						langcopytest.EnglishMarkdown(t, where, tail)
					default:
						t.Errorf("%s says %q, which its operation in %s does not say, so no gate reads it as this action's", where, said, copyContract)
					}
				}
			}
		}
	}
	if routed == 0 || described < routed {
		t.Errorf("read the does line of %d of the catalog's %d contract actions, and each has one", described, routed)
	}
}

// doesLine is a contract action's does line, which the catalog prints as one
// sentence. Anything but a nonempty string is no does line, whatever it holds.
//
//craft:ignore naked-any the node is the decoded member as the catalog holds it
func doesLine(t testing.TB, where string, node any) []string {
	t.Helper()
	does, isString := node.(string)
	if collapsed := strings.Join(strings.Fields(does), " "); collapsed != "" {
		return []string{collapsed}
	}
	if node != nil || isString {
		t.Errorf("%s is %v, and a does line is one nonempty sentence", where, node)
	}
	return nil
}

//craft:ignore naked-any the node is any part of the decoded catalog
func contractActionWords(node any, key string) []string {
	var words []string
	switch value := node.(type) {
	case map[string]any:
		for _, member := range slices.Sorted(maps.Keys(value)) {
			words = append(words, contractActionWords(value[member], member)...)
		}
	case []any:
		for _, child := range value {
			words = append(words, contractActionWords(child, key)...)
		}
	case string:
		if catalogMembers[key] == catalogProse {
			words = append(words, strings.Join(strings.Fields(value), " "))
		}
	}
	return words
}

func TestTheCatalogTakesAContractActionsWordsFromTheContract(t *testing.T) {
	t.Parallel()
	checkContractActionWords(t, readPublishedCatalog(t), readOperationWords(t))
}

// borrowDoesLine gives a contract action the does line of another.
func borrowDoesLine(catalog, action map[string]any) bool {
	own, _ := action["does"].(string)
	for _, actions := range catalogActions(catalog) {
		for _, other := range actions {
			route, _ := other["route"].(string)
			if does, said := other["does"].(string); said && contractRoute.MatchString(route) && does != own {
				action["does"] = does
				return true
			}
		}
	}
	return false
}

// doesFromElsewhere gives action, as its does line, a description its operation
// holds other than its summary.
func doesFromElsewhere(_, action map[string]any, contract operationWords) bool {
	route, _ := action["route"].(string)
	_, operation := contract.operation(route)
	if operation == nil {
		return false
	}
	for _, said := range walkContractCopy(operation, "", nil) {
		if said.Field == "description" {
			action["does"] = strings.Join(strings.Fields(said.Text), " ")
			return true
		}
	}
	return false
}

// printListInBody gives the operation of action a Markdown list, and prints it
// in action's body collapsed onto one line, as the catalog prints a description.
func printListInBody(contract operationWords, action map[string]any) bool {
	route, _ := action["route"].(string)
	_, operation := contract.operation(route)
	if operation == nil {
		return false
	}
	for _, said := range walkContractCopy(operation, "", nil) {
		if said.Field == "description" {
			said.node.Value += "\n\n- One choice.\n- Another."
			printed := strings.Join(strings.Fields(said.node.Value), " ")
			action["body"] = map[string]any{"properties": map[string]any{"note": map[string]any{"description": printed}}}
			return true
		}
	}
	return false
}

// A sentence of the catalog's own is read in a contract action's body or before
// its does line. A contract sentence is read as printed. A contract action with
// no words is short.
func TestAContractActionsOwnWordsAreRead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		plant func(catalog, action map[string]any, contract operationWords) bool
		want  string
	}{
		{"body description", func(_, action map[string]any, _ operationWords) bool {
			action["body"] = map[string]any{"properties": map[string]any{"note": map[string]any{"description": plantedDash}}}
			return true
		}, "its operation in api/crm.yaml does not say"},
		{"another operation's does line", func(catalog, action map[string]any, _ operationWords) bool {
			return borrowDoesLine(catalog, action)
		}, "its operation in api/crm.yaml does not say"},
		{"a does line its operation says only elsewhere", doesFromElsewhere, "its operation in api/crm.yaml does not say"},
		{"head before the does line", func(_, action map[string]any, _ operationWords) bool {
			does, ok := action["does"].(string)
			action["does"] = "Gone — soon: " + does
			return ok
		}, "uses a dash"},
		{"list printed on one line", func(_, action map[string]any, contract operationWords) bool {
			return printListInBody(contract, action)
		}, "uses a dash"},
		{"no does line", func(_, action map[string]any, _ operationWords) bool { delete(action, "does"); return true }, ""},
		{"a does object holding its summary", func(_, action map[string]any, contract operationWords) bool {
			route, _ := action["route"].(string)
			action["does"] = map[string]any{"description": contract.summary(route)}
			return contract.summary(route) != ""
		}, "a does line is one nonempty sentence"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			contract := readOperationWords(t)
			catalog, ok := readPublishedCatalog(t).(map[string]any)
			if !ok || !plantInContractAction(catalog, func(action map[string]any) bool { return tc.plant(catalog, action, contract) }) {
				t.Fatalf("the catalog has no contract action to plant %s in", tc.name)
			}
			findings := &parityFindings{TB: t}
			checkContractActionWords(findings, catalog, contract)
			got := strings.Join(findings.messages, "\n")
			want := tc.want
			if want == "" {
				want = "and each has one"
			}
			if !strings.Contains(got, want) {
				t.Errorf("planting %s reported %q, want %q", tc.name, got, want)
			}
		})
	}
}
