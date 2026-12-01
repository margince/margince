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

// catalogCopyParts are each a little under the copy that part of the catalog
// holds. A part read short was walked past, whatever the total says.
var catalogCopyParts = []struct {
	part  string
	holds func(where string) bool
	floor int
}{
	{"tools", catalogUnder(".tools."), 600},
	{"input schemas", func(where string) bool { return strings.Contains(where, ".inputSchema.") }, 470},
	{"resources", catalogUnder(".resources."), 27},
	{"documents", catalogUnder(".documents."), 520},
	{"action catalog", catalogUnder(".action_catalog."), 210},
}

func catalogUnder(prefix string) func(string) bool {
	return func(where string) bool { return strings.HasPrefix(where, prefix) }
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
func (w *catalogCopyWalk) ownLines(text string) string {
	summaries := w.contract[w.tool]
	var kept []string
	for _, line := range strings.Split(text, "\n") {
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
			if own := w.ownLines(value); own != "" {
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
func checkCatalogCopy(t testing.TB, walk catalogCopyWalk) {
	t.Helper()
	for _, part := range catalogCopyParts {
		if read := len(slices.DeleteFunc(slices.Clone(walk.copies), func(said catalogCopy) bool {
			return !part.holds(said.where)
		})); read < part.floor {
			t.Errorf("read %d sentence(s) from the catalog's %s, expected at least %d; "+
				"a part read short was walked past", read, part.part, part.floor)
		}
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

func TestTheToolCatalogIsWrittenInTheEnglishOfTheStylePage(t *testing.T) {
	t.Parallel()
	checkCatalogCopy(t, walkCatalogCopy(readPublishedCatalog(t)))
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
		{"no tools", dropPart("tools"), "from the catalog's tools"},
		{"no input schemas", dropInputSchemas, "from the catalog's input schemas"},
		{"no resources", dropPart("resources"), "from the catalog's resources"},
		{"no documents", dropPart("documents"), "from the catalog's documents"},
		{"no action catalog", dropPart("action_catalog"), "from the catalog's action catalog"},
		{"contract action", plantContractAction, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			catalog, ok := readPublishedCatalog(t).(map[string]any)
			if !ok || !tc.plant(catalog) {
				t.Fatalf("the catalog has no place to plant %s", tc.name)
			}
			findings := &parityFindings{TB: t}
			checkCatalogCopy(findings, walkCatalogCopy(catalog))
			got := strings.Join(findings.messages, "\n")
			if tc.want == "" && got != "" {
				t.Errorf("a contract action's text was read:\n%s", got)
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

// plantShortenedLine cuts a repeated contract line short, which leaves it the
// agents module's own words and no longer the contract's.
func plantShortenedLine(catalog map[string]any) bool {
	action, ok := actionArgument(catalog, "change_activities")
	if !ok {
		return false
	}
	text, ok := action["description"].(string)
	if !ok {
		return false
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if dash := strings.Index(line, " — "); dash > 0 {
			lines[i] = line[:dash+len(" —")]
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
