// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind reachability H2

package gates

// A replay is a read, so every operation the idempotency middleware can replay
// must either re-probe the row scope of the record its recorded body carries,
// or say in writing that the body carries no such record.
//
// The operation's 2xx response names its schema, so the route's obligation
// follows from the contract once the SHAPES are classified. Classifying them —
// rowScopedResponses below — is a human judgment this gate cannot make for
// itself; what it does is hold every route answering a given schema to the
// same answer, which is what makes a fix here a class fix rather than a
// one-route one. It catches four kinds of drift: a new replayable route
// landing in neither map, an exemption claimed for a body that does carry a
// record, a reasonless exemption, and a probe aimed at the wrong table or
// field.

import (
	"go/ast"
	"go/token"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// rowScopedResponses maps a contract response schema to the row-scoped record
// it carries and where that record's id sits in the body. Expressed over
// SCHEMAS rather than routes on purpose: routes are added constantly, response
// shapes rarely, so a new route inherits the right answer for free.
//
// A shape belongs here whether it IS a row-scoped record or merely POINTS at
// one. The second half is the easier one to miss and the more dangerous: a
// body with no owner column of its own still hands back whatever its parent
// record contains, so "this table has no owner_id" is never on its own a
// reason to skip the probe.
var rowScopedResponses = map[string]expectedTarget{
	"MeetingInvitation":                    {table: "activity", idPath: "id"},
	"inline:POST /v1/scheduling/proposals": {table: "activity", idPath: "id"},
	"Contact":                              {table: "contact", idPath: "id"},
	"Company":                              {table: "company", idPath: "id"},
	"Deal":                                 {table: "deal", idPath: "id"},
	"DealAdvanced":                         {table: "deal", idPath: "id"},
	"Lead":                                 {table: "lead", idPath: "id"},
	"Project":                              {table: "project", idPath: "id"},
	// A contract has no owner column; it is row-scoped through the deal it came
	// from, falling back to its company (ADR-0109 §8). It still hands back
	// a record — terms, value, dates — so it is probed like any other.
	"Contract": {object: "contract", moduleProbe: "contract", idPath: "id", rowNote: "a contract carries no owner column; visibility is inherited from its deal or company, so the contracts store owns the probe"},
	// A Deal Room has no owner column either: its visibility IS its deal's. It
	// hands back a record — title, welcome text, steward, expiry — so it is
	// probed like any other rather than waved through for lacking an owner.
	"DealRoom": {object: "deal_room", moduleProbe: "deal_room", idPath: "id", rowNote: "a Deal Room carries no owner column; its visibility is its parent deal's, so the dealrooms store owns the probe"},
	// A Deal Scout suggestion has no owner column: it is visible only to a
	// reader who may see its company and every piece of its evidence, a rule
	// the deals store holds. It hands back evidence titles, so it is probed.
	"DealSuggestion":           {object: "deal", moduleProbe: "deal_suggestion", idPath: "id", rowNote: "a suggestion carries no owner column; its visibility is its company's and its evidence's, so the deals store owns the probe"},
	"DealSuggestionAcceptance": {object: "deal", moduleProbe: "deal_suggestion", idPath: "suggestion.id", rowNote: "the acceptance hands back the suggestion it decided, probed like DealSuggestion; the deal it opened rides as a companion"},

	"Activity":            {table: "activity", idPath: "id"},
	"SalesDecision":       {table: "activity", idPath: "id"},
	"VoiceProfile":        {table: "voice_profile", idPath: "id"},
	"List":                {table: "list", idPath: "id"},
	"SavedView":           {table: "saved_view", idPath: "id"},
	"Automation":          {table: "automation", idPath: "id"},
	"PromoteLeadResponse": {table: "contact", idPath: "contact.id"},
	// A rejection hands back the archived company alongside the standing domain
	// decision recorded with it. The COMPANY is the record a replay returns —
	// its name, its fields, its archived stamp — so it is probed exactly as the
	// wrapper shapes above are. The admission beside it has no owner column and
	// no scope of its own: it is the same company's, which is why one
	// probe covers the body.
	"RejectCompanyResponse": {table: "company", idPath: "company.id"},
	"DemoteLeadResponse":    {table: "lead", idPath: "lead.id"},
	// The quick-capture result wraps the contact it created, alongside the
	// employer it attached them to. The contact is the record a replay hands
	// back, so it is probed exactly as PromoteLeadResponse above is — the
	// company id beside it is a reference, not a second body.
	"QuickCaptureContactResult":  {table: "contact", idPath: "contact.id"},
	"LinkContactEmployerResult":  {table: "contact", idPath: "contact.id"},
	"LinkCompanyContactsResult":  {table: "company", pathParam: "id"},
	"ShareCompanyContactsResult": {table: "company", pathParam: "id"},
	// A scheduled message is readable only by the rep who scheduled it, which
	// the store enforces with its own scheduled_by predicate rather than an
	// owner column the generic probe could read. It still carries an id and
	// still hands back a body — subject, recipients, blind copies — so it is
	// probed like any other record rather than exempted.
	"ScheduledSend": {table: "scheduled_send", idPath: "id"},
	// Not row-scoped in themselves — they carry a reference to a record that
	// is, and inherit its visibility. An offer without its deal's scope would
	// hand back that deal's pricing and buyer snapshot to someone who can no
	// longer open the deal.
	"Offer": {table: "deal", idPath: "deal_id"},
	// No owner column, scoped through its subject entity instead
	// (auth.EnsureSignalVisible) — "no owner_id" is not a reason to skip.
	"Signal": {table: "signal", idPath: "id"},
	// Row-scoped through its TARGET, by a rule that lives inside the approvals
	// module; compose borrows that rule rather than keeping a second copy.
	"Approval": {moduleProbe: "approval", pathParam: "id"},
	// A sales goal plan answers a seller's draft and history, which only
	// the reporting module decides who may read.
	"SalesGoalPlan": {object: "sales_target", moduleProbe: "sales_goal_plan", pathParam: "owner_id", rowNote: "a plan carries no owner column a scope reads; it answers the seller's draft and history, so the reporting module owns the probe"},
	// A bulk answer carries no record of its own, but it names every record
	// the change left alone and why. Only the batch's stored result says which,
	// so the bulk engine owns the probe.
	"BulkChangeResult":  {moduleProbe: "bulk_batch", idPath: "batch_id"},
	"RecordGrant":       {tableField: "record_type", idPath: "record_id"},
	"OwnershipRequest":  {tableField: "record_type", idPath: "record_id"},
	"EditAccessRequest": {tableField: "record_type", idPath: "record_id"},
	"OwnershipOffer":    {tableField: "record_type", idPath: "record_id"},
	"CallOutcomeResult": {tableField: "item.kind", idPath: "item.id"},
	// A health assessment has no owner column: its visibility IS the project it
	// judges, which the body names as project_id. Probed rather than waved
	// through, because a replay hands back how a delivery is going — something
	// to say only to a caller who may still open that project.
	"ProjectHealthAssessment": {object: "project", table: "project", pathParam: "id"},
	// An assignment has no owner column: its visibility IS the record it hangs
	// on, and the body names that record polymorphically exactly as a grant
	// does. Probed rather than waved through for lacking an owner, because a
	// replay hands back who is responsible for a record — which is something
	// to say only to a caller who may still open it.
	"RecordAssignment": {
		objectNote: "authority is the parent record's own — auth.Require plus auth.HoldWritableLive on company/deal/project",
		tableField: "record_type", idPath: "record_id",
	},
	// Projections that name their parent nowhere in the body — the route
	// parameter is the only handle on the record whose scope governs them.
	// A body with no reference of its own is the easiest kind to wave through
	// and still hands back whatever its parent contains.
	"ContactConsentState": {table: "contact", pathParam: "id"},
	// A consent mail's answer names the contact's own live address, so it is
	// read about the contact in the path.
	"ConfirmRequestIssued": {table: "contact", pathParam: "id"},
	// The company's evidence sidecars. Neither carries an id or an owner of
	// its own — the claim belongs to the company named in the path and
	// inherits exactly its visibility, so the probe is the parent's.
	"CompanyProfileField":  {table: "company", pathParam: "id"},
	"CompanyFact":          {table: "company", pathParam: "id"},
	"VoiceBuild":           {table: "voice_profile", pathParam: "id"},
	"VoiceLearningSummary": {table: "voice_profile", pathParam: "id"},
	"VoiceProfileVersion":  {table: "voice_profile", pathParam: "id"},
	// An inline response schema has no name to key on, so the route is.
	"inline:POST /v1/voice-profiles/{id}/sources": {table: "voice_profile", pathParam: "id"},
}

// expectedTarget mirrors compose's replayTarget for comparison.
type expectedTarget struct {
	object, objectNote, table, tableField, moduleProbe, idPath, pathParam, rowNote string
	// companions are the OTHER row-scoped records the body names, as
	// "table:idPath" so a slice compares as text.
	companions []string
}

const replayScopeSource = "internal/compose/replayscope.go"

func TestReplayScopeCoversEveryIdempotentOperation(t *testing.T) {
	t.Parallel()
	governance := mappedReplayScope(t)
	responses := successResponseSchemas(t)

	// Vacuous-pass guard: all three sides carry dozens of entries, so
	// finding almost none means an extractor stopped seeing its source.
	if len(governance) < 20 {
		t.Fatalf("only %d replayable operations found — the extractor lost its source", len(governance))
	}

	for route, got := range governance {
		// Every gate is either run or accounted for. A blank entry is the
		// shape this whole table exists to prevent: a body replayed with
		// nobody having said what governs it.
		if got.object == "" && got.objectNote == "" {
			t.Errorf("%s re-checks no object grant and gives no reason — say which object governs the body, or why none does", route)
		}
		if got.object != "" && got.objectNote != "" {
			t.Errorf("%s both names an object and explains why it has none", route)
		}

		schemas := responses[route]
		if len(schemas) == 0 {
			// Unclassifiable reads as "carries no record", which would wave
			// through every exemption unexamined — the way this gate would
			// pass for the wrong reason.
			t.Errorf("%s: no 2xx response schema resolved from the contract, so its governance cannot be checked", route)
			continue
		}
		// A route answering several shapes is governed by whichever one the
		// probe is aimed at, and every OTHER row-scoped shape it can answer
		// must be probed by something too. Take the classified shape the probe
		// matches; fall back to the first row-scoped one so a mismatch is
		// still reported against a real target rather than passing silently.
		schema, want, carriesRecord := classifyResponse(schemas, got)
		probesRow := got.table != "" || got.tableField != "" || got.moduleProbe != ""

		switch {
		case carriesRecord && !probesRow:
			t.Errorf("%s answers %s, a row-scoped record, but re-probes no row scope (reason given: %q) — the reason is wrong, not the contract", route, schema, got.rowNote)
		case !carriesRecord && probesRow:
			t.Errorf("%s answers %s, which is not a row-scoped record shape, yet a row scope is probed — either the schema belongs in rowScopedResponses or the entry is wrong", route, schema)
		case carriesRecord && probesRow:
			if got.table != want.table || got.tableField != want.tableField ||
				got.moduleProbe != want.moduleProbe ||
				got.idPath != want.idPath || got.pathParam != want.pathParam {
				t.Errorf("%s answers %s: probes %+v, contract says %+v", route, schema, got, want)
			}
			// Exactly one handle on the record: none and the probe has
			// nothing to look up, both and it is ambiguous which one runs.
			sources := 0
			if got.idPath != "" {
				sources++
			}
			if got.pathParam != "" {
				sources++
			}
			if sources != 1 {
				t.Errorf("%s names %d id sources (idPath=%q pathParam=%q) — a probe needs exactly one", route, sources, got.idPath, got.pathParam)
			}
			// A route parameter that is not IN the route resolves to "" at
			// runtime, so the probe would refuse every replay — retry safety
			// silently inverted into a permanent 404.
			if got.pathParam != "" && !strings.Contains(route, "{"+got.pathParam+"}") {
				t.Errorf("%s probes route parameter {%s}, which the route does not declare — at runtime it resolves to empty and refuses every replay", route, got.pathParam)
			}
		case !probesRow && strings.TrimSpace(got.rowNote) == "":
			t.Errorf("%s re-probes no row scope and gives no reason — a reasonless exemption is itself the finding", route)
		}

		// EVERY record the body names, not only the one it replays by. A
		// companion reference discloses that a record exists and what it was to
		// this call: quick-capture hands back the employer a contact was
		// attached to, and probing the contact alone returned that id to a
		// caller who may since have lost sight of the employer.
		//
		// Derived from the contract rather than listed, so a third schema that
		// grows one is caught the day it lands.
		for _, want := range companionsInContract(t, schemas, got) {
			if !slices.Contains(got.companions, want) {
				table, field, _ := strings.Cut(want, ":")
				t.Errorf("%s answers a body naming %s, a row-scoped %s, and no probe re-checks it — a replay hands that id back to a caller who may no longer see the record",
					route, field, table)
			}
		}
		for _, declared := range got.companions {
			if !slices.Contains(companionsInContract(t, schemas, got), declared) {
				t.Errorf("%s probes companion %s, which its response schema does not carry — the probe reads a field that is never there and passes for free",
					route, declared)
			}
		}
	}
}

// companionRecordFields names the row-scoped tables a `<table>_id` property
// refers to. Spelled here because it is the gate's own reading of a convention
// the contract follows, and a property this list does not know is not treated
// as a record — a guess in that direction would demand probes for ids that name
// no row-scoped table.
// gatekit:fixture the field-to-table convention this census reads, not costs
// anyone is waived from: an entry here adds a check rather than removing one.
var companionRecordFields = map[string]string{
	"contact_id": "contact",
	"company_id": "company",
	"deal_id":    "deal",
	"lead_id":    "lead",
	"project_id": "project",
}

// companionsInContract names the row-scoped references a route's response
// schemas carry, beyond the record the replay is keyed on.
//
// Only for a body that wraps a record or is keyed by its route parameter.
// `company_id` on a Deal is the deal's own field: the live read of that
// deal returns it to anyone who can see the deal, so replaying it discloses
// nothing the product would not. `company_id` on QuickCaptureContactResult
// sits BESIDE the contact, naming a second record the call attached them to —
// and that one the live path never hands back with the contact.
//
// A dotted idPath is what says the body is a wrapper: the record is nested
// inside it, and the fields beside it are the wrapper's own. TOP-LEVEL
// properties only, for the same reason — the nested record's fields are its
// own, covered by the probe that already resolves it. A body keyed by its route
// parameter is no record, so every id its array elements name is a companion.
func companionsInContract(t *testing.T, schemas []string, got expectedTarget) []string {
	t.Helper()
	wraps, projects := strings.Contains(got.idPath, "."), got.pathParam != ""
	var out []string
	for _, schema := range schemas {
		if wraps {
			for field, table := range schemaRecordFields(t, schema) {
				out = append(out, table+":"+field)
			}
		}
		if wraps || projects {
			out = append(out, arrayCompanions(t, schema)...)
		}
	}
	sort.Strings(out)
	return out
}

// arrayCompanions are the record ids each element of a top-level array of
// named schemas carries, as "table:field[].id_field".
func arrayCompanions(t *testing.T, schema string) []string {
	t.Helper()
	var out []string
	for field, format := range contractSchemaProperties(t)[schema] {
		item, isArray := strings.CutPrefix(format, arrayOfSchema)
		if !isArray {
			continue
		}
		for idField, table := range schemaRecordFields(t, item) {
			out = append(out, table+":"+field+"[]."+idField)
		}
	}
	return out
}

// arrayOfSchema prefixes the item schema of an array property in
// contractSchemaProperties, where a scalar property holds its format.
const arrayOfSchema = "array-of:"

// schemaRecordFields reads one named schema's top-level uuid properties that
// name a row-scoped record.
func schemaRecordFields(t *testing.T, schema string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for field, format := range contractSchemaProperties(t)[schema] {
		_, last, _ := strings.Cut(field, ".")
		if last == "" {
			last = field
		}
		table, named := companionRecordFields[last]
		if named && format == "uuid" {
			out[field] = table
		}
	}
	return out
}

// noResponseBody stands for a 2xx that answers nothing — a 204. It is a schema
// NAME rather than an absence so an operation whose contract this gate could
// not read stays distinguishable from one that genuinely carries no record.
const noResponseBody = "no-response-body"

// successResponseSchemas reads each operation's 2xx response schema name
// out of the contract, keyed like the runtime maps.
// successResponseSchemas maps a route to every schema its 2xx responses name.
//
// A route may answer more than one shape: an accepted send returns its
// activity, and the same operation returns a ScheduledSend when the caller
// asked for it later (ADR-0104). Both are governed, so both are classified —
// reading only one would let the other's row scope go unchecked.
func successResponseSchemas(t *testing.T) map[string][]string {
	t.Helper()
	src, err := gatekit.ReadFile("api/crm.yaml")
	if err != nil {
		t.Fatalf("reading api/crm.yaml: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := unmarshalYAML(src, &doc); err != nil {
		t.Fatalf("parsing api/crm.yaml: %v", err)
	}
	type responseBody struct {
		Content map[string]struct {
			Schema struct {
				Ref string `yaml:"$ref"`
			} `yaml:"schema"`
		} `yaml:"content"`
	}
	schemas := map[string][]string{}
	for path, item := range doc.Paths {
		for key, node := range item {
			if !httpMethods[key] {
				continue
			}
			var op struct {
				Responses map[string]responseBody `yaml:"responses"`
			}
			if err := node.Decode(&op); err != nil {
				continue // not an operation shape this gate reads
			}
			for code, resp := range op.Responses {
				if !strings.HasPrefix(code, "2") {
					continue
				}
				route := strings.ToUpper(key) + " /v1" + path
				if ref := resp.Content["application/json"].Schema.Ref; ref != "" {
					schemas[route] = append(schemas[route], ref[strings.LastIndex(ref, "/")+1:])
					continue
				}
				if _, hasBody := resp.Content["application/json"]; hasBody {
					// An inline schema carries no name to classify by, so the
					// route stands in for one rather than silently reading as
					// "no response record at all".
					schemas[route] = append(schemas[route], "inline:"+route)
					continue
				}
				// A success with no body at all — a 204 — carries no record,
				// which is a real and checkable answer rather than an
				// unreadable contract. It is named so the gate can tell it
				// apart from an operation whose schema the extractor simply
				// failed to resolve: the first is governed (there is nothing
				// to re-probe on a replay), the second is the silent gap this
				// gate exists to catch.
				schemas[route] = append(schemas[route], noResponseBody)
			}
		}
	}
	return schemas
}

// classifyResponse picks which of a route's 2xx shapes its probe governs.
//
// It prefers the shape the probe actually names, so a route answering both an
// Activity and a ScheduledSend is judged against the one it declares. When no
// shape matches, the first row-scoped one is returned, which is what turns a
// wrongly-aimed probe into a reported mismatch instead of a silent pass.
func classifyResponse(schemas []string, got expectedTarget) (string, expectedTarget, bool) {
	var firstScoped string
	var firstWant expectedTarget
	for _, schema := range schemas {
		want, ok := rowScopedResponses[schema]
		if !ok {
			continue
		}
		if want.table == got.table && want.tableField == got.tableField &&
			want.moduleProbe == got.moduleProbe && want.idPath == got.idPath &&
			want.pathParam == got.pathParam {
			return schema, want, true
		}
		if firstScoped == "" {
			firstScoped, firstWant = schema, want
		}
	}
	if firstScoped != "" {
		return firstScoped, firstWant, true
	}
	return schemas[0], expectedTarget{}, false
}

// mappedReplayScope reads the replayScope map literal out of the compose
// source, the same AST technique the idempotency mirror uses — the root
// component walks the contract, it never imports compose.
func mappedReplayScope(t *testing.T) map[string]expectedTarget {
	t.Helper()
	out := map[string]expectedTarget{}
	forEachMapEntry(t, "replayableOperations", func(route string, value ast.Expr, constants map[string]string) {
		lit, ok := value.(*ast.CompositeLit)
		if !ok {
			t.Fatalf("%s: replayableOperations[%q] is not a replayTarget literal — teach this extractor the new shape", replayScopeSource, route)
		}
		entry := expectedTarget{}
		for _, field := range lit.Elts {
			kv, ok := field.(*ast.KeyValueExpr)
			if !ok {
				t.Fatalf("%s: replayableOperations[%q] has a positional field — teach this extractor the new shape", replayScopeSource, route)
			}
			name, _ := kv.Key.(*ast.Ident)
			if name != nil && name.Name == "companions" {
				entry.companions = companionRefs(t, route, kv.Value, constants)
				continue
			}
			if name != nil && name.Name == "retired" {
				// A func value, not a string: it only picks the probe a replay runs.
				continue
			}
			text := stringLiteral(t, kv.Value, constants)
			switch {
			case name == nil:
				t.Fatalf("%s: replayableOperations[%q] has an unnamed field", replayScopeSource, route)
			case name.Name == "table":
				entry.table = text
			case name.Name == "tableField":
				entry.tableField = text
			case name.Name == "idPath":
				entry.idPath = text
			case name.Name == "pathParam":
				entry.pathParam = text
			case name.Name == "moduleProbe":
				entry.moduleProbe = text
			case name.Name == "objectNote":
				entry.objectNote = text
			case name.Name == "rowNote":
				entry.rowNote = text
			case name.Name == "object":
				entry.object = text
			}
		}
		out[route] = entry
	})
	return out
}

// companionRefs reads a companions slice literal as "table:idPath" strings.
func companionRefs(t *testing.T, route string, expr ast.Expr, constants map[string]string) []string {
	t.Helper()
	slice, ok := expr.(*ast.CompositeLit)
	if !ok {
		t.Fatalf("%s: replayableOperations[%q].companions is not a slice literal", replayScopeSource, route)
	}
	var out []string
	for _, element := range slice.Elts {
		lit, isLit := element.(*ast.CompositeLit)
		if !isLit {
			t.Fatalf("%s: replayableOperations[%q] has a companion that is not a literal", replayScopeSource, route)
		}
		var table, idPath string
		for _, field := range lit.Elts {
			kv, isField := field.(*ast.KeyValueExpr)
			if !isField {
				t.Fatalf("%s: replayableOperations[%q] has a positional companion field", replayScopeSource, route)
			}
			name, _ := kv.Key.(*ast.Ident)
			switch {
			case name == nil:
			case name.Name == "table":
				table = stringLiteral(t, kv.Value, constants)
			case name.Name == "idPath":
				idPath = stringLiteral(t, kv.Value, constants)
			}
		}
		out = append(out, table+":"+idPath)
	}
	sort.Strings(out)
	return out
}

// stringLiteral flattens a string literal, a concatenation of them (the
// reasons wrap across lines), or a reference to a string const in the file.
func stringLiteral(t *testing.T, expr ast.Expr, constants map[string]string) string {
	t.Helper()
	switch node := expr.(type) {
	case *ast.Ident:
		text, ok := constants[node.Name]
		if !ok {
			t.Fatalf("%s: %s is not a string const in this file — teach this extractor where it comes from", replayScopeSource, node.Name)
		}
		return text
	case *ast.BasicLit:
		if node.Kind != token.STRING {
			t.Fatalf("%s: expected a string literal, found %s", replayScopeSource, node.Kind)
		}
		text, err := strconv.Unquote(node.Value)
		if err != nil {
			t.Fatalf("%s: unquoting %s: %v", replayScopeSource, node.Value, err)
		}
		return text
	case *ast.BinaryExpr:
		return stringLiteral(t, node.X, constants) + stringLiteral(t, node.Y, constants)
	default:
		t.Fatalf("%s: expected a string literal, found %T", replayScopeSource, expr)
		return ""
	}
}

// forEachMapEntry walks one named package-level map literal, failing loudly
// on any element that is not a plain "key": value pair rather than dropping
// it silently.
func forEachMapEntry(t *testing.T, name string, visit func(key string, value ast.Expr, constants map[string]string)) {
	t.Helper()
	file, err := gatekit.ParseFile(replayScopeSource, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", replayScopeSource, err)
	}
	constants := map[string]string{}
	// Collect the file's string consts first: an entry may reference one by
	// name, and a name resolves to the same claim as the literal would.
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
				continue
			}
			if lit, ok := value.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				text, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("%s: unquoting const %s: %v", replayScopeSource, value.Names[0].Name, err)
				}
				constants[value.Names[0].Name] = text
			}
		}
	}

	found := false
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != name || len(value.Values) != 1 {
				continue
			}
			lit, ok := value.Values[0].(*ast.CompositeLit)
			if !ok {
				t.Fatalf("%s: %s is no longer a composite map literal — teach this extractor the new shape", replayScopeSource, name)
			}
			found = true
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					t.Fatalf("%s: %s holds a non key/value element — teach this extractor the new shape", replayScopeSource, name)
				}
				visit(stringLiteral(t, kv.Key, constants), kv.Value, constants)
			}
		}
	}
	if !found {
		t.Fatalf("%s: no package-level map named %s — teach this extractor where it moved", replayScopeSource, name)
	}
}

// contractProperties caches the contract's schema properties, so a gate that
// asks about thirty routes parses the document once.
// It is not a reason map and carries no marker: the values are the contract's
// own formats, keyed by schema and field, and nothing here is waived.
var (
	contractPropertiesMu sync.Mutex
	contractProperties   map[string]map[string]string
)

// contractSchemaProperties maps each named schema to its top-level properties
// and their `format`, which is how a uuid reference is told from a name.
func contractSchemaProperties(t *testing.T) map[string]map[string]string {
	t.Helper()
	contractPropertiesMu.Lock()
	defer contractPropertiesMu.Unlock()
	if contractProperties != nil {
		return contractProperties
	}
	src, err := gatekit.ReadFile("api/crm.yaml")
	if err != nil {
		t.Fatalf("reading api/crm.yaml: %v", err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Format string `yaml:"format"`
					Items  struct {
						Ref string `yaml:"$ref"`
					} `yaml:"items"`
					Properties map[string]struct {
						Format string `yaml:"format"`
					} `yaml:"properties"`
				} `yaml:"properties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := unmarshalYAML(src, &doc); err != nil {
		t.Fatalf("parsing api/crm.yaml: %v", err)
	}
	if len(doc.Components.Schemas) == 0 {
		t.Fatal("the contract yielded no schemas: this reader has stopped matching, and an empty answer would " +
			"report every body as naming no companion record")
	}
	contractProperties = map[string]map[string]string{}
	for name, schema := range doc.Components.Schemas {
		fields := map[string]string{}
		for field, property := range schema.Properties {
			fields[field] = property.Format
			for inner, nested := range property.Properties {
				fields[field+"."+inner] = nested.Format
			}
			if item, ok := strings.CutPrefix(property.Items.Ref, "#/components/schemas/"); ok {
				fields[field] = arrayOfSchema + item
			}
		}
		contractProperties[name] = fields
	}
	return contractProperties
}
