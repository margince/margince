// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// The run_report tool (interfaces.md §2.1, 🟢): reads aggregate rows
// through the compiled report engine. The engine lives above the
// modules (it queries across domain tables), so the composition root
// injects it here as a function — the tool owns the surface contract,
// never the SQL.

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// ReportRunner executes one named report with the request's plan
// arguments and returns the contract-shaped result JSON.
type ReportRunner func(ctx context.Context, report string, planArgs json.RawMessage) (json.RawMessage, error)

// ReportCatalogEntry is one prebuilt report as a CALLER sees it: its key and
// the three closed vocabularies the engine will accept from them.
//
// The engine owns the catalog (it is where the SQL lives), so the composition
// root hands it over here rather than this package restating it. Every list is
// sorted by its producer, so the rendered description is byte-stable across
// processes — a description that reshuffles per boot reads as a changed tool to
// a client that caches it.
type ReportCatalogEntry struct {
	Report string
	// GroupBy, Filters and Aggregates are the dimension, filter and measure
	// keys this report accepts. Anything else is refused by the engine.
	GroupBy    []string
	Filters    []string
	Aggregates []string
	// Measures is the default aggregates as bare terms, "" when there are
	// none. DefaultBy is the default grouping, a subset of GroupBy.
	Measures  string
	DefaultBy []string
	// Notes says what a filter MEANS when its name alone does not: which
	// rows `project_id` admits, what unit `days` is in. Empty when every
	// name is self-evident.
	Notes string
}

// RegisterReportTool joins run_report to the surface once the engine
// exists — the same conditional-registration pattern the other
// verb-gated tools follow.
//
// The catalog travels with it because a report key was previously a free-form
// string documented by three examples, and its filter/group_by/aggregate
// vocabularies were documented as "the report's vocabulary" — a phrase naming
// something no tool on this surface yielded. A caller had to guess a key, then
// guess the words that key accepts, and read a refusal for each miss.
func RegisterReportTool(r *Registry, run ReportRunner, catalog []ReportCatalogEntry, plan ReportPlanVocabulary) {
	r.Register(runReport{run: run, catalog: catalog, plan: plan})
}

type runReport struct {
	run     ReportRunner
	catalog []ReportCatalogEntry
	plan    ReportPlanVocabulary
}

func (t runReport) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "run_report", Title: "Run a report", Version: toolVersionV1,
		ProductMadeAnswer: true,
		Description:       runReportCopy.render(),
		Instead:           runReportCopy.Instead,
		RequiredScope:     principal.ScopeRead, Tier: mcp.TierAutoExecute,
		Unlisted:  true,
		OpenAPIOp: "runReport",
		InputSchema: schema(`{"type":"object","required":["report"],"properties":{
			"report":` + reportProperty(t.catalog) + `,
            "scope":` + string(argumentSchemaFor[reportsapi.ReportScope](windowRule)) + `,
			"filters":{"type":"object","description":"Equality predicates using this report's published filter names."},
			"group_by":{"type":"array","items":{"type":"string"},"description":"Published dimension names; omit for default grouping."},
			"aggregates":{"type":"array","items":{"type":"object","required":["fn"],"properties":{
				"fn":` + aggregateFunctionProperty(t.plan.Functions) + `,
				"field":{"type":"string","description":"A measure name from this report's list. Omit only with fn=count."},
				"as":{"type":"string","description":"Output column name for this aggregate"}},"additionalProperties":false},
				"description":"Omit for the report's own default aggregates."}},
			"additionalProperties":false}`),
		// Unkeyed rather than keyed by the union of every report's filter
		// names: those names are the published vocabulary's, and reciting them
		// here costs more than one tool's share of an agent's window
		// (TestNoSingleToolTakesMoreOfTheWindowThanItsShare), the limit that
		// keeps the plan vocabularies out of this schema too.
		UnkeyedArguments: map[string]string{
			"$.filters": "filters is keyed by the named report's own filter names, published in its vocabulary",
		},
		OutputSchema: schemaFor[RunReportResult](),
	}
}

// ReportPlanVocabulary is what the engine accepts from a plan BEYOND the
// per-report names: the aggregate functions, which are the same for every
// report because the engine applies them rather than a spec declaring them.
//
// Handed over rather than restated here, for the reason the catalog is. The
// list was written out in this file once, and the engine grew median and p75
// without it — so two reports came to DEFAULT to a percentile no agent could
// ask for, because the only document naming the functions listed five of seven.
type ReportPlanVocabulary struct {
	// Functions are the aggregate names, sorted by the producer so the
	// rendered schema is byte-stable across processes — a schema that
	// reshuffles per boot reads as a changed tool to a client that caches it.
	Functions []string
}

// aggregateFunctionProperty renders the `fn` argument, closed to the functions
// the ENGINE implements.
//
// An empty set omits the enum for the reason reportProperty does: `"enum":[]`
// is a schema no value can satisfy, so it would advertise an argument nothing
// can fill.
func aggregateFunctionProperty(functions []string) string {
	const described = `"type":"string","description":"How to aggregate the field. ` +
		`count takes no field; every other function names one from this report's aggregates list."`
	if len(functions) == 0 {
		return "{" + described + "}"
	}
	quoted := make([]string, 0, len(functions))
	for _, fn := range functions {
		quoted = append(quoted, jsonString(fn))
	}
	return `{"enum":[` + strings.Join(quoted, ",") + `],` + described + `}`
}

// reportProperty renders the `report` argument, closing it to the catalog's own
// keys so a caller reads the answer instead of guessing it.
//
// An empty catalog omits the enum rather than emitting an empty one: `"enum":[]`
// is a schema no value can satisfy, which advertises a tool that cannot be
// called, and JSON Schema requires an ARRAY there — so there is no honest
// placeholder to write either.
func reportProperty(catalog []ReportCatalogEntry) string {
	described := `"type":"string","description":` + jsonString(describeReportCatalog(catalog))
	if len(catalog) == 0 {
		return "{" + described + "}"
	}
	keys := make([]string, 0, len(catalog))
	for _, entry := range catalog {
		keys = append(keys, jsonString(entry.Report))
	}
	return `{"enum":[` + strings.Join(keys, ",") + `],` + described + `}`
}

// describeReportCatalog says what each report ANSWERS (measures, every
// dimension, default starred) and names where the `filters` and `aggregates`
// vocabularies are rather than reciting them.
//
// Reciting all three vocabularies for every report cost 3.4KB here, held by
// every client for a whole session. Filters and aggregates are the document's.
//
// WHERE THE LINE FALLS is MEASURED rather than reasoned, and the measurement is
// worth keeping: with the defaults deferred too, leaving an enum of bare keys,
// the certification lane scored 0/3 on "how much open pipeline do we have in
// each stage" and every run opened the vocabulary door instead of the report.
// That was correct of it — `deals-by-stage` answers that goal with no plan at
// all, and a bare key does not say so. The default line is the selection
// signal, and nothing else on this surface carries one.
//
// So the split is by QUESTION, not by size:
//
//   - Which report answers my goal, and do I need a plan at all? Answered here,
//     by each key and its default, at zero round trips. It is the cheap half —
//     ~180 tokens for nine reports — and it is what a caller needs FIRST.
//   - What may a plan SAY? The three closed name lists, which only a caller who
//     is narrowing needs at all. That is the 3.4KB, and it is the document's.
//
// The sentence NAMES the document and does not order a read
// (TestNoToolOrdersTheModelToReadADocument), and it says the document is NOT a
// prerequisite: naming one beside an argument reads as an order even with no
// imperative in it, so the default call is stated first and says outright that
// it needs nothing read.
func describeReportCatalog(catalog []ReportCatalogEntry) string {
	if len(catalog) == 0 {
		return "No prebuilt report is available on this installation."
	}
	var b strings.Builder
	b.WriteString("The prebuilt report to run. Send `report` ALONE for the default answer listed ")
	b.WriteString("below: that call takes no other argument and needs nothing read first. ")
	writeReportDefaults(&b, catalog)
	b.WriteString("A report's `filters` and `aggregates` are its own, ")
	b.WriteString("published at ")
	b.WriteString(ReportVocabularyURI)
	b.WriteString(" and answered by describe_report_vocabulary; a name outside them is refused with ")
	b.WriteString("the accepted list.")
	writePipelineSource(&b, catalog)
	return b.String()
}

// writePipelineSource closes the obligation the defaults above open: several
// reports group by `pipeline_id` and `stage_id`, and naming an id a caller
// cannot obtain is a correct refusal that dead-ends.
//
// It sits HERE as well as in the document because the obligation follows the
// NAMES: TestEveryToolNeedingAPipelineOrStageIDPointsAtListPipelines reads the
// input schema, so this sentence is owed exactly while the defaults above name
// those ids.
//
// The predicate and the sentence are SHARED with the document rather than
// re-typed there: they were two copies of one obligation and had already
// drifted by a word.
func writePipelineSource(b *strings.Builder, catalog []ReportCatalogEntry) {
	if catalogNamesAPipelineID(catalog) {
		b.WriteString(" ")
		b.WriteString(pipelineIDProvenance)
	}
}

// pipelineIDProvenance is the one sentence saying where those ids come from,
// read by run_report's description and by the published document.
const pipelineIDProvenance = "A `pipeline_id` or `stage_id` used in a plan comes from " + pipelinesSource + "."

// catalogNamesAPipelineID reports whether any rendered vocabulary names an id a
// caller has to obtain elsewhere. Keyed on what is actually rendered, so a
// catalog without those keys carries no advice about them.
func catalogNamesAPipelineID(catalog []ReportCatalogEntry) bool {
	for _, entry := range catalog {
		for _, names := range [][]string{entry.GroupBy, entry.Filters, entry.Aggregates} {
			if slices.Contains(names, "pipeline_id") || slices.Contains(names, "stage_id") {
				return true
			}
		}
	}
	return false
}

// writeReportDefaults renders one list per report: the measures it computes
// with no plan, then `by:` with every dimension it accepts, the default
// grouping starred. The legend comes once, ahead of the lines.
//
// A report with neither measures nor dimensions stays silent, so no key
// renders with an empty clause.
func writeReportDefaults(b *strings.Builder, catalog []ReportCatalogEntry) {
	b.WriteString("Per report: default measures; by: every dimension, * = grouped by default. ")
	for _, entry := range catalog {
		if entry.Measures == "" && len(entry.GroupBy) == 0 {
			continue
		}
		b.WriteString(entry.Report)
		b.WriteString(": ")
		b.WriteString(entry.Measures)
		if len(entry.GroupBy) > 0 {
			if entry.Measures != "" {
				b.WriteString("; ")
			}
			b.WriteString("by: ")
			b.WriteString(strings.Join(starDefaults(entry), ", "))
		}
		b.WriteString(". ")
	}
}

// starDefaults is the entry's dimensions with each default grouping suffixed
// `*`, in the entry's own (sorted) order.
func starDefaults(entry ReportCatalogEntry) []string {
	out := make([]string, len(entry.GroupBy))
	for i, name := range entry.GroupBy {
		out[i] = name
		if slices.Contains(entry.DefaultBy, name) {
			out[i] += "*"
		}
	}
	return out
}

func (t runReport) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args struct {
		Report string          `json:"report"`
		Rest   json.RawMessage `json:"-"`
	}
	if err := decodeReportArgs(in, &args.Report, &args.Rest); err != nil {
		return nil, err
	}
	noteDerivedContent(ctx)
	return t.run(ctx, args.Report, args.Rest)
}

// decodeReportArgs pops the report key and forwards the remaining plan
// arguments verbatim — the engine validates the vocabulary.
func decodeReportArgs(in json.RawMessage, report *string, rest *json.RawMessage) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(in, &m); err != nil {
		return &BadArgsError{Cause: err}
	}
	raw, ok := m["report"]
	if !ok || json.Unmarshal(raw, report) != nil || *report == "" {
		return &BadArgsError{Cause: errMissingReport}
	}
	delete(m, "report")
	remaining, err := json.Marshal(m)
	if err != nil {
		return err
	}
	*rest = remaining
	return nil
}

var errMissingReport = jsonError("a report key is required")

type jsonError string

func (e jsonError) Error() string { return string(e) }

// defaults renders what the report answers with no plan arguments, for the
// published document. Each half appears only when it exists, because a spec
// with aggregates and no grouping is already buildable (runAdHocPlan).
func (e ReportCatalogEntry) defaults() string {
	by := strings.Join(e.DefaultBy, ", ")
	switch {
	case e.Measures != "" && by != "":
		return e.Measures + " grouped by " + by
	case e.Measures != "":
		return e.Measures + " over the whole set"
	case by != "":
		return "grouped by " + by
	default:
		return ""
	}
}
