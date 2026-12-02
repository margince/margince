// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Running a compiled generic query, and withholding what the floor covers.
//
// The floor is applied HERE rather than in SQL, and that is deliberate: it
// needs every group's size before it can decide which complements to withhold,
// and a HAVING clause sees one group at a time. Postgres does the arithmetic;
// this decides what a reader is allowed to be told about it.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	"github.com/margince/margince/backend/internal/compose/dealcoverage"
	"github.com/margince/margince/backend/internal/platform/database/rowvalue"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// AnalyticsAnswer is one generic query's result.
type AnalyticsAnswer struct {
	// Columns names each value in a row, in order — the group keys, then the
	// caller's measures. The plan's own row count is not among them: it is the
	// floor's input, not an answer.
	Columns []string
	Rows    []map[string]any
	// Withheld says the floor kept something back. A boolean and never a
	// count, for the reason every other withheld flag in this tree is one.
	Withheld bool
	// TotalSafe says whether a total over these rows may be shown. False once
	// anything is withheld, because total-minus-shown is the subtraction the
	// floor exists to stop.
	TotalSafe bool
	// Floor is the fewest records a group needs to be shown. It names the floor
	// in force even when a reader's own records skip it.
	Floor int
	// SchemaVersion is the vocabulary this ran against. A caller comparing two
	// answers needs to know they were asked in the same language.
	SchemaVersion        string
	BaseCurrency         string
	RateDate             time.Time
	ExcludedByPermission *int
	// PopulationNarrowed is reportOutcome's: why the answer covers fewer
	// owners than the report's population, or "".
	PopulationNarrowed string
}

// RunAnalyticsQuery compiles and runs one question.
//
// The row scope is NOT applied here, and that is not an omission: the entity's
// table and base predicate come from a report spec, and the report engine's own
// gate covers the population. What this adds is the field-level narrowing —
// which happened when the schema was derived, before the query was planned.
func RunAnalyticsQuery(
	ctx context.Context, tx pgx.Tx, q analyticsquery.Query, floor analyticsquery.Floor,
) (AnalyticsAnswer, error) {
	schema, specs, err := AnalyticsSchemaIn(ctx, tx)
	if err != nil {
		return AnalyticsAnswer{}, err
	}
	spec, ok := specs[q.Entity]
	if !ok {
		// A name no catalog entry carries is judged by the caller's own
		// derived vocabulary, so the refusal is Validate's — the one writer
		// of it, and the one that answers with the names that would work.
		if err := q.Validate(schema); err != nil {
			return AnalyticsAnswer{}, err
		}
		// Validate admits only schema entities and the schema is derived from
		// this catalog, so reaching here is a wiring fault, and the safe
		// reading of it is to refuse.
		return AnalyticsAnswer{}, &analyticsquery.RefusalError{
			Kind:    analyticsquery.RefusalUnsupported,
			Message: "no population by that name",
			Suggest: "call the schema endpoint for the populations this seat may ask about",
		}
	}
	// The population's own read gate, asked BEFORE anything is compiled. A
	// catalog population the caller may not read answers the permission
	// sentinel rather than "no such population": the catalog is the
	// installation's compile-time table, so the name's existence is not the
	// caller's secret to be kept — and a saved run's reader must hear the
	// denial, not be told the population their citation names does not exist.
	if err := requireAnalyticsRead(ctx, spec.entity); err != nil {
		return AnalyticsAnswer{}, err
	}

	groupFloor := floor
	own, err := ownRecordsOnly(ctx, tx, spec, q)
	if err != nil {
		return AnalyticsAnswer{}, err
	}
	if own {
		groupFloor = 0
	}

	// Every owner a filter names is judged before anything compiles, the same
	// refusal run_report gives. The explanation re-runs this question first, so
	// it is judged there too.
	if err := requireMeasurableTypedOwners(ctx, tx, spec, requestedFromQuery(q), q.Filters); err != nil {
		return AnalyticsAnswer{}, err
	}
	if err := requireIndividualQuestion(ctx, tx, spec, requestedFromQuery(q), q.GroupBy, typedFilters(q.Filters)); err != nil {
		return AnalyticsAnswer{}, err
	}
	var narrowed string
	var masks []string
	plan, err := analyticsquery.Compile(q, schema, analyticsScope(ctx, tx, spec, q, &narrowed, &masks))
	if err != nil {
		return AnalyticsAnswer{}, err
	}

	frame, err := readReportFrame(ctx, tx)
	if err != nil {
		return AnalyticsAnswer{}, err
	}
	sql, args, err := bindReportTokens(ctx, tx, frame, plan.SQL, plan.Args)
	if err != nil {
		return AnalyticsAnswer{}, err
	}

	// What this query's filters removed, judged BEFORE the answer is served.
	// A filtered answer and an unfiltered one differ by exactly that set, and
	// somebody who can ask both has it — so a filter that excludes fewer
	// records than the floor is refused rather than answered.
	if err := refuseIfTheFilterHidesTooLittle(ctx, tx, frame, plan, floor); err != nil {
		return AnalyticsAnswer{}, err
	}
	if err := requireNoLoneColleagueIn(ctx, tx, frame, plan.ContributorsSQL, plan.ContributorsArgs); err != nil {
		return AnalyticsAnswer{}, err
	}
	if err := requireSpecPopulationFloor(ctx, tx, spec, requestedFromQuery(q)); err != nil {
		return AnalyticsAnswer{}, err
	}

	pgRows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		// The statement is not in the message. A caller who can read the SQL
		// back learns the schema's expressions, which the derivation narrowed
		// on purpose.
		return AnalyticsAnswer{}, fmt.Errorf("compose: running an analytics query: %w", err)
	}
	defer pgRows.Close()

	// Scanned POSITIONALLY, not into a map keyed by the caller's column names.
	// A map lets one alias shadow another: aliasing a measure to the count's
	// name overwrote the floor's own input, and the floor then judged a
	// two-deal group by that measure's value and served it whole.
	raw, err := scanAnalyticsRows(pgRows)
	if err != nil {
		return AnalyticsAnswer{}, fmt.Errorf("compose: reading an analytics answer: %w", err)
	}
	answer := withheldAnswer(raw, plan, groupFloor, schema.Version)
	// The floor in force is the installation's on every door. A reader's own
	// records skip it, and the answer still names the number it would apply.
	answer.Floor = int(floor)
	answer.PopulationNarrowed = narrowed
	answer.BaseCurrency, answer.RateDate = frame.BaseCurrency, frame.AsOf
	answer.ExcludedByPermission, err = analyticsMaskExcluded(ctx, tx, frame, spec, plan, masks)
	if err != nil {
		return AnalyticsAnswer{}, err
	}

	return answer, nil
}

// ownRecordsOnly answers whether the population the query measures is the
// reader's own records. A reader can open each of those one by one, so a floor
// over their groups protects nobody. The spec must narrow its population to the
// resolved owner. A spec that measures every readable row without a named scope
// is the installation's, whoever asks. Only the group floor lifts, and the
// filter check still counts against the full floor.
func ownRecordsOnly(ctx context.Context, tx pgx.Tx, spec reportSpec, q analyticsquery.Query) (bool, error) {
	requested := requestedFromQuery(q)
	namedScope := requested.Kind != "" && measuresOwners(spec)
	if spec.population != measureCallersOwn && !namedScope {
		return false, nil
	}
	return populationIsReader(ctx, tx, requested)
}

// refuseIfTheFilterHidesTooLittle refuses an answer whose filter narrowed the
// population by less than the floor.
//
// The attack it stops takes two calls and no aliases: ask for a total, then ask
// again with `owner_id ne <them>`. Each answer covers a large group, so the
// floor withholds nothing from either — and the difference is that owner's
// exact figure. The complement rule inside one answer does nothing about
// arithmetic performed across two.
//
// The refusal names the coarser question rather than the number, because saying
// "that excludes 2 records" would BE the disclosure.
func refuseIfTheFilterHidesTooLittle(
	ctx context.Context, tx pgx.Tx, frame reportFrame,
	plan analyticsquery.Plan, floor analyticsquery.Floor,
) error {
	if plan.ExcludedSQL == "" || floor <= 0 {
		return nil
	}
	sql, args, err := bindReportTokens(ctx, tx, frame, plan.ExcludedSQL, plan.ExcludedArgs)
	if err != nil {
		return err
	}
	var excluded int64
	if err := tx.QueryRow(ctx, sql, args...).Scan(&excluded); err != nil {
		return fmt.Errorf("compose: counting what an analytics filter excluded: %w", err)
	}
	// Zero is a filter that removed nothing — no disclosure, and refusing it
	// would refuse every query whose filter happens to match everything.
	if excluded == 0 || excluded >= int64(floor) {
		return nil
	}
	return &analyticsquery.RefusalError{
		Kind: analyticsquery.RefusalPrivacy,
		Message: "this filter separates out too few records: the answer to it, " +
			"set beside the answer without it, would describe them",
		Suggest: "ask without the filter, or with one that covers more records",
	}
}

// analyticsScope yields every narrowing the population carries.
//
// A NAMED function rather than a closure at the call site, and that is not
// style: the gate holding this rule walks function declarations, and a closure
// is invisible to it. Written inline, swapping the whole composer for its scope
// half passed the gate — which is the defect the gate exists to catch.
//
// narrowed receives the narrowing the answer must announce, since the compiler
// takes clauses and has no place to carry it back.
func analyticsScope(
	ctx context.Context, tx pgx.Tx, spec reportSpec, q analyticsquery.Query, narrowed *string, masks *[]string,
) analyticsquery.ScopeClauses {
	named := namedByAnalyticsQuery(spec, q)
	breakdown := typedOwnerBreakdown(spec, q)
	captured := false
	return func(arg func(any) int) ([]string, error) {
		parts, err := specNarrowings(ctx, tx, spec, requestedFromQuery(q), named, breakdown, arg)
		*narrowed = parts.reason
		if masks != nil && !captured {
			*masks, captured = parts.masks, true
		}
		return parts.clauses, err
	}
}

// namedByAnalyticsQuery is namedByReport for the typed grammar: every field the
// query groups by, filters on or measures, resolved to the SQL the compiler
// will render for it.
//
// EVERY field goes through one lookup, and that is the correction rather than a
// tidy-up. The analytics schema a caller's field name is validated against is
// the spec's dimensions and measures (analyticsqueryseam.go), NOT spec.filters
// — those are the report engine's own filter vocabulary and a different map.
// Resolving a filter through spec.filters therefore missed wherever the two
// disagree, and open-deals-per-company is that spec: company_id is a
// dimension there and not a filter, so `filter company_id eq <id>` bound
// with no reference scope and answered whether a capture-private company
// exists and how many deals point at it.
//
// One set serves both the answer and its explanation. CompileExplain selects
// the group-bys and the measure fields — nothing wider — so the drill-through
// cannot name a reference the headline did not, and the two read one row set
// (explain.go: the explanation must not out-see the number).
func namedByAnalyticsQuery(spec reportSpec, q analyticsquery.Query) referencedColumns {
	named := make(referencedColumns, len(q.GroupBy)+len(q.Filters)+len(q.Measures))
	// The compiler resolves a field name through the schema, which is built
	// from these two maps and nothing else.
	//
	// scopeVia is asked here for the same reason the report builder asks it:
	// this grammar derives its vocabulary from the SAME specs, so a dimension
	// published for a report is published here too. A joined attribute that
	// does not name the id it hangs off carries no row scope on this surface
	// either — which is the identical leak, one surface over.
	name := func(field string) {
		if expr, ok := spec.dimensions[field]; ok {
			named[expr] = true
		}
		if expr, ok := spec.measures[field]; ok {
			named[expr] = true
		}
		nameScopeVia(spec, field, named)
	}
	for _, field := range q.GroupBy {
		name(field)
	}
	for _, f := range q.Filters {
		name(f.Field)
	}
	for _, m := range q.Measures {
		// A measure's field may be a DIMENSION: count_distinct is not a
		// numeric aggregate, so validateMeasures does not require KindMeasure
		// for it, and count_distinct over a reference puts that reference in
		// front of the caller through the explain's select list.
		if m.Field != "" {
			name(m.Field)
		}
	}
	return named
}

// requestedFromQuery carries the stored question's scope words across to the
// resolver's vocabulary.
//
// An unparseable id is passed on as absent rather than refused here: the
// resolver decides what this seat may measure, and a shape check in front of it
// would refuse on the wrong grounds and with the wrong message.
func requestedFromQuery(q analyticsquery.Query) RequestedScope {
	requested := RequestedScope{Kind: q.ScopeKind}
	if q.ScopeID != "" {
		if id, err := ids.Parse(q.ScopeID); err == nil {
			requested.ID = &id
		}
	}
	return requested
}

// withheldAnswer applies the floor and drops the count column.
func withheldAnswer(
	raw [][]any, plan analyticsquery.Plan,
	floor analyticsquery.Floor, schemaVersion string,
) AnalyticsAnswer {
	rows := make([]analyticsquery.Row, len(raw))
	for i, row := range raw {
		rows[i] = analyticsquery.Row{Count: rowCount(row[plan.CountColumn])}
	}
	judged, withheld := floor.Apply(rows)

	// The count column never reaches the caller. It is the floor's input, and
	// serving it would report the size of a group whose numbers were withheld
	// for being that size.
	columns := make([]string, 0, len(plan.Columns)-1)
	for i, name := range plan.Columns {
		if i != plan.CountColumn {
			columns = append(columns, name)
		}
	}

	out := make([]map[string]any, len(raw))
	for i, row := range raw {
		shaped := make(map[string]any, len(columns))
		for j, name := range columns {
			// The value comes from its POSITION in the scanned row. Read by
			// name, a caller aliasing a measure to a group key's name would
			// have one overwrite the other in the map — and aliasing it to the
			// count's name overwrote the floor's own input, which turned the
			// floor off for a five-character JSON field.
			source := j
			if j >= plan.CountColumn {
				source = j + 1
			}
			// A withheld group loses its KEYS as well as its numbers.
			//
			// Keeping the keys read as the gentler choice and was not. Group by
			// project_id, name and key and every group is one project, so every
			// group is under the floor — and the answer was a paginated dump of
			// every project's identity with the measures blanked. Identity is
			// the thing EnsureVisible and the reference scopes exist to
			// protect, so a surface that hands it over while withholding a
			// count has withheld the wrong half.
			if judged[i].Withheld {
				shaped[name] = nil
				continue
			}
			shaped[name] = row[source]
		}
		withholdBeyondExactRange(shaped, columns)
		shaped[withheldColumn] = judged[i].Withheld
		if plan.CoverageColumn > 0 && !judged[i].Withheld {
			at := plan.CoverageColumn
			shaped[analyticsquery.CoverageColumnName] = dealcoverage.Object(row[at], row[at+1], row[at+2], plan.Covered)
		}
		out[i] = shaped
	}
	return AnalyticsAnswer{
		Columns: columns, Rows: out, Withheld: withheld,
		TotalSafe: analyticsquery.TotalIsSafe(withheld), SchemaVersion: schemaVersion, Floor: int(floor),
	}
}

// scanAnalyticsRows reads every row as its raw values, in select order.
//
// Positional on purpose: the caller names the columns, and two names that
// collide are the caller's business right up until one of them is the privacy
// floor's input.
func scanAnalyticsRows(pgRows pgx.Rows) ([][]any, error) {
	// Empty, never nil. "Nothing matched" is a real answer and arrives shaped
	// like the array it is; nil marshals to null, which a model reads as
	// "unknown".
	out := [][]any{}
	// Instants, as analytics answers have always been: its screens, shares and the model read them so.
	reader := rowvalue.NewInstantReader()
	for pgRows.Next() {
		values, err := reader.Values(pgRows)
		if err != nil {
			return nil, err
		}
		for i, v := range values {
			values[i] = rowvalue.Document(v)
		}
		out = append(out, values)
	}
	return out, pgRows.Err()
}

// withheldColumn marks a row the floor kept back. Prefixed so it cannot
// collide with a caller's alias, which would be a column they read as their
// own measure.
const withheldColumn = "_withheld"

// rowCount reads the plan's count, whatever integer width the driver returned.
//
// A count that failed to parse answers ZERO, which the floor reads as below it
// and withholds. Failing open here would serve a group whose size nothing
// established. v is one scanAnalyticsRows value off a caller-composed plan;
// its Go type follows the plan's own count expression, which this function
// exists to not have to know ahead of time.
//
//craft:ignore naked-any v's type follows the caller's own analytics plan, which is what this switch exists to not have to know ahead of time
func rowCount(v any) int {
	switch n := v.(type) {
	case int64:
		return int(n)
	case int32:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}
