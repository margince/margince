// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"errors"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// REPORT-VOCAB-1 pins win-loss's four vocabularies. These assert the
// PROPERTIES it pins rather than re-listing the map, so a deliberate addition
// stays green and a rule broken goes red.
// The aggregate spellings a per-deal measure may not contain. OVER catches a
// window function, which is the shape that would NOT fail loudly: Postgres
// accepts it and answers per partition.
var aggregateInExpr = regexp.MustCompile(
	`(?i)\b(sum|avg|count|min|max|percentile_cont|percentile_disc|array_agg|string_agg)\s*\(|\bOVER\s*\(`)

func TestWinLossVocabularyMatchesItsPinnedShape(t *testing.T) {
	spec, ok := prebuiltReports["win-loss"]
	if !ok {
		t.Fatal("win-loss missing from the prebuilt catalog")
	}
	// The base set is closed deals only: an open deal is absent from this
	// report, never a zero in it.
	if !strings.Contains(spec.baseWhere, "t.status IN ('won','lost')") {
		t.Errorf("baseWhere = %q, want it restricted to won/lost", spec.baseWhere)
	}
	// Every dimension also filters, so "won deals in 2026" is one call.
	for name := range spec.dimensions {
		if _, ok := spec.filters[name]; !ok {
			t.Errorf("dimension %q is not also a filter", name)
		}
	}
	// Win rate is deliberately not a measure — it is a ratio across two groups.
	if _, ok := spec.measures["win_rate"]; ok {
		t.Error("win_rate is a measure; it is a ratio across groups and must be read off the rows")
	}
	// Every measure is a figure ONE closed deal carries, so the engine's own
	// sum, median and p75 over a group of them mean something.
	//
	// Read off the EXPRESSION, not the name. This replaced an exact list of
	// measure names, written when there was one, which failed a deliberate
	// addition and a mistake identically — and this file's header says it pins
	// properties for that reason. A name-shaped rule was the first attempt and
	// was no better: "win_rate" is refused by a suffix scan and "win_ratio"
	// walks past it, so the test would have asserted a spelling convention
	// rather than the thing that makes a measure summable.
	//
	// A measure whose SQL already aggregates is the real defect. The engine
	// wraps every measure in its own aggregate — sum(expr), percentile over
	// expr — so an expr containing one produces nested aggregates, which
	// Postgres refuses outright, or a window function, which silently returns
	// a figure per PARTITION rather than per deal.
	for name, expr := range spec.measures {
		if aggregateInExpr.MatchString(expr) {
			t.Errorf("measure %q already aggregates: %s\n\n"+
				"A measure is a figure ONE deal carries; the engine applies the "+
				"aggregate. A ratio or a group figure belongs in the reader's "+
				"arithmetic over the rows, as win rate does.", name, expr)
		}
	}
	if len(spec.measures) == 0 {
		t.Error("win-loss offers no measures, so it can answer no question about size or duration")
	}
	// The grain is one row per deal, and every join must keep it that way.
	//
	// This asked for the BARE table until size_band arrived, which is a
	// stronger claim than the grain needs and the wrong one to hold: it forbids
	// a to-one lookup, which cannot multiply anything, while saying nothing
	// about the to-many join that would. What matters is that each join matches
	// at most one row per deal — `company.id` is a primary key — and that it is
	// LEFT, so a deal with no company stays in the totals instead of vanishing
	// from them.
	if got := spec.fromClause(); got != "deal t" {
		for _, join := range spec.joins {
			if !strings.HasPrefix(join, "LEFT JOIN ") {
				t.Errorf("win-loss join %q is not LEFT: an inner join drops the deals "+
					"whose side is missing, and a report that quietly stops counting "+
					"some of the business is worse than one that refuses", join)
			}
			if !isToOneJoin(join) {
				t.Errorf("win-loss join %q does not match a single row per deal, so an "+
					"aggregate over it double-counts: join on the joined table's PRIMARY "+
					"KEY, or the grain is no longer one row per deal", join)
			}
		}
	}
}

// toOneJoin captures a join's own alias and the alias whose `id` the ON
// compares. isToOneJoin holds that they are the SAME alias, which is what makes
// the join to-one: `id` is the joined table's primary key, so at most one row
// matches per left row and the grain survives.
//
// Two groups compared in code rather than a backreference, because Go's RE2 has
// none — and a `\1` here compiles to a pattern that panics at init, which is how
// this was first written.
var toOneJoin = regexp.MustCompile(`JOIN\s+\w+\s+(\w+)\s+ON\s+(\w+)\.id\s*=`)

func isToOneJoin(join string) bool {
	m := toOneJoin.FindStringSubmatch(join)
	return m != nil && m[1] == m[2]
}

// The three grains are the closed set (REPORT-PARAM-4), and each is anchored on
// the key's own date column (REPORT-PARAM-7) rather than a caller-chosen one.
func TestPeriodDimensionsAreTheThreeClosedGrains(t *testing.T) {
	got := sortedKeys(periodDimensions(colClosedAt))
	want := []string{"period_month", "period_quarter", "period_year"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("grains = %v, want %v", got, want)
	}
	for name, expr := range periodDimensions(colClosedAt) {
		if !strings.Contains(expr, colClosedAt) {
			t.Errorf("%s is not anchored on %s: %q", name, colClosedAt, expr)
		}
		// The zone token is what bindInstallationZone swaps for a real bind
		// position; an expression without it reports in the server's zone
		// silently (REPORT-PARAM-6).
		if !strings.Contains(expr, reportZoneToken) {
			t.Errorf("%s does not bucket in the installation zone: %q", name, expr)
		}
	}
}

// The issue's third "done when": an out-of-vocabulary request still fails with
// the existing clear error rather than running. A grain outside the closed set
// is the case a caller is most likely to try.
func TestWinLossRefusesAGrainOutsideTheClosedSet(t *testing.T) {
	_, _, err := buildSelectList(prebuiltReports["win-loss"],
		[]string{"period_week"},
		[]reportAggregate{{Fn: "count", As: "deals"}})
	var notAllowed *FieldNotAllowedError
	if !errors.As(err, &notAllowed) {
		t.Fatalf("period_week → %v, want FieldNotAllowedError", err)
	}
	if notAllowed.Field != "period_week" {
		t.Errorf("refusal names %q, want period_week", notAllowed.Field)
	}
	// The refusal has to be actionable: it names the grains that DO work.
	_, message := notAllowed.MessageFault()
	for _, grain := range []string{"period_year", "period_quarter", "period_month"} {
		if !strings.Contains(message, grain) {
			t.Errorf("the refusal does not offer %q as an alternative: %s", grain, message)
		}
	}
}

// A period bucket's value must survive the derivation handle round trip: out as
// a group key in a URL query string, back as an equality predicate. Canonical
// text does; this is the unit-level half of the guarantee the integration suite
// proves against a real database.
func TestPeriodBucketValuesSurviveTheDerivationHandleRoundTrip(t *testing.T) {
	aggs := []reportAggregate{{Fn: "sum", Field: "amount_minor", As: "amount_minor_sum"}}
	for _, bucket := range []struct{ dimension, value string }{
		{"period_year", "2026"},
		{"period_quarter", "2026-Q1"},
		{"period_month", "2026-03"},
	} {
		minted := derivationURL("win-loss", map[string]any{"status": "won"},
			[]string{bucket.dimension}, aggs,
			map[string]any{bucket.dimension: bucket.value, "amount_minor_sum": int64(35000)},
			time.Time{}, "")

		parsed, err := url.Parse(minted)
		if err != nil {
			t.Fatalf("%s: %v", bucket.dimension, err)
		}
		q, err := parseDerivationQuery(parsed.Query())
		if err != nil {
			t.Fatalf("%s: %v", bucket.dimension, err)
		}
		if got := q.Predicates[bucket.dimension]; got != bucket.value {
			t.Errorf("%s round-tripped to %q, want %q — the bucket does not survive its own handle",
				bucket.dimension, got, bucket.value)
		}
		// The handle must still compile against the report's vocabulary.
		if _, err := compileDerivation(prebuiltReports["win-loss"], q); err != nil {
			t.Errorf("%s: minted handle does not compile: %v", bucket.dimension, err)
		}
	}
}

// The definition is the plain-language half of AC-R6, and for this report it
// has to say the thing a reader would otherwise get wrong: an open deal is not
// in here at all.
func TestWinLossDefinitionSaysOpenDealsAreAbsent(t *testing.T) {
	got, err := renderDefinition(prebuiltReports["win-loss"], nil,
		[]boundPredicate{{Field: "period_year", Value: "2026"}},
		[]reportAggregate{{Fn: "sum", Field: "amount_minor", As: "amount_minor_sum"}})
	if err != nil {
		t.Fatal(err)
	}
	want := `Over live (unarchived) deals that have been won or lost, bucketed by when they closed ` +
		`in the installation's reporting timezone (an open deal is absent from this report, not a zero in it), ` +
		`within the group where period_year = "2026": the sum of amount_minor as amount_minor_sum.`
	if got != want {
		t.Errorf("definition:\n got %q\nwant %q", got, want)
	}
}
