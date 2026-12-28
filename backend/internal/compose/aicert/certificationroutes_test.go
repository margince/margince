// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

// The certification page's "Routes" section lists every committed route record.
// It reads them through aicert.RouteReadiness, as the readiness report does, so
// the two agree on which route records are current.

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/compose/aitasks"
)

// aiCertRoute is one route record as the document carries it: one site's chain.
// The decision model answers first, the review model where it leaves mail open.
type aiCertRoute struct {
	Task          string           `json:"task"`
	Site          string           `json:"site"`
	Binding       aiCertBindingRef `json:"binding"`
	ReviewBinding aiCertBindingRef `json:"review_binding"`
	State         string           `json:"state"`
	Verdict       string           `json:"verdict"`
	Runs          int              `json:"runs"`
	Passed        int              `json:"passed"`
	Local         int              `json:"local"`
	LocalWrong    int              `json:"local_wrong"`
	Settled       int              `json:"settled"`
	SettledWrong  int              `json:"settled_wrong"`
	Reviewed      int              `json:"reviewed"`
	ReviewedWrong int              `json:"reviewed_wrong"`
	Undecided     int              `json:"undecided"`
	FallbackRate  float64          `json:"fallback_rate"`
	StaleReason   string           `json:"stale_reason"`
}

// readAICertRoutes is the route rows for this build's corpus and records.
func readAICertRoutes(t *testing.T, corpus []aicert.Scenario, census *aitasks.Registry, records []aicert.Record) []aicert.RouteRow {
	t.Helper()
	stamps, err := aicert.CurrentRouteStamps(context.Background(), corpus, census)
	if err != nil {
		t.Fatalf("stamping the chains this build runs: %v", err)
	}
	return aicert.RouteReadiness(stamps, records)
}

func buildAICertRoutes(readiness []aicert.RouteRow) []aiCertRoute {
	routes := []aiCertRoute{}
	for _, row := range readiness {
		rec := row.Record
		entry := aiCertRoute{
			Task: rec.Task, Site: rec.Site,
			Binding: aiCertBindingRef{Provider: rec.Provider, Model: rec.Model, Env: rec.EnvClass},
			State:   row.Status(), Verdict: rec.Verdict, Runs: rec.Runs, Passed: rec.Passed,
			StaleReason: row.Standing.Reason(),
		}
		if stats := rec.Route; stats != nil {
			entry.ReviewBinding = aiCertBindingRef{Provider: stats.ReviewProvider, Model: stats.ReviewModel, Env: rec.EnvClass}
			entry.Local, entry.LocalWrong = stats.Local, stats.LocalWrong
			entry.Settled, entry.SettledWrong = stats.Settled, stats.SettledWrong
			entry.Reviewed, entry.ReviewedWrong = stats.Reviewed, stats.ReviewedWrong
			entry.Undecided, entry.FallbackRate = stats.Undecided, stats.FallbackRate
		}
		routes = append(routes, entry)
	}
	return routes
}

// routeRecordKey is the record key a document entry stands for, spelled by
// aicert.RecordKey itself so the accounting assertion cannot key it otherwise.
func routeRecordKey(r aiCertRoute) string {
	return aicert.RecordKey(aicert.Record{
		Task: r.Task, Kind: aicert.KindRoute, Site: r.Site,
		Provider: r.Binding.Provider, Model: r.Binding.Model, EnvClass: r.Binding.Env,
		Route: &aicert.RouteStats{ReviewProvider: r.ReviewBinding.Provider, ReviewModel: r.ReviewBinding.Model},
	})
}

// writeAICertRoutes renders the section, or says no route record is committed.
func writeAICertRoutes(page *strings.Builder, routes []aiCertRoute) {
	page.WriteString("### Routes\n\n")
	page.WriteString("A route record runs a site's whole chain as the worker does. The decision model\n")
	page.WriteString("answers first, unless the worker's own rules answer before any model, and the review\n")
	page.WriteString("model answers only where the decisions leave the message open. Each run is graded on the answer the worker would store, so a\n")
	page.WriteString("message left open counts as no answer. A route record comes from `make e2e-ai-mail`.\n")
	page.WriteString("*Fallback rate* is how often a run reached the review model.\n\n")
	if len(routes) == 0 {
		page.WriteString("No route record is committed.\n\n")
		return
	}
	page.WriteString("| Site | Decision model | Review model | State | Verdict | Runs | Passed | Local | Local wrong | Settled | Settled wrong | Reviewed | Reviewed wrong | Left open | Fallback rate |\n")
	page.WriteString("|---|---|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, r := range routes {
		state := "`" + r.State + "`"
		if r.StaleReason != "" {
			state += ": " + r.StaleReason
		}
		fmt.Fprintf(page, "| `%s/%s` | `%s` | `%s` | %s | `%s` | %d | %d | %d | %d | %d | %d | %d | %d | %d | %.2f |\n",
			r.Task, r.Site, r.Binding.label(), r.ReviewBinding.label(), state, r.Verdict, r.Runs, r.Passed,
			r.Local, r.LocalWrong, r.Settled, r.SettledWrong, r.Reviewed, r.ReviewedWrong, r.Undecided, r.FallbackRate)
	}
	page.WriteString("\n")
}

// A route record reaches the page with both models and where its runs ended.
func TestTheRouteSectionShowsEachRecordAndWhereItsRunsEnded(t *testing.T) {
	rec := aicert.Record{
		Task: "mail_assessment", Kind: aicert.KindRoute, Site: "classification", Provider: "decider",
		Model: "decide-1", EnvClass: "cloud_frontier", Verdict: aicert.VerdictCertified, Runs: 4, Passed: 4,
		Route: &aicert.RouteStats{
			ReviewProvider: "reviewer", ReviewModel: "review-1", Local: 1, LocalWrong: 1, Settled: 2, Reviewed: 1, FallbackRate: 0.25,
		},
	}
	routes := buildAICertRoutes([]aicert.RouteRow{
		{Site: "mail_assessment/classification", Record: rec, Standing: aicert.Standing{Measured: 1, Total: 1}},
	})
	if len(routes) != 1 || routeRecordKey(routes[0]) != aicert.RecordKey(rec) {
		t.Fatalf("routes = %+v, want one entry keyed as its record", routes)
	}
	var page strings.Builder
	writeAICertRoutes(&page, routes)
	want := "| `mail_assessment/classification` | `decider · decide-1 · cloud_frontier` | `reviewer · review-1 · cloud_frontier` | `current` | `certified` | 4 | 4 | 1 | 1 | 2 | 0 | 1 | 0 | 0 | 0.25 |"
	if !strings.Contains(page.String(), want) {
		t.Errorf("the section lacks %q:\n%s", want, page.String())
	}
}
