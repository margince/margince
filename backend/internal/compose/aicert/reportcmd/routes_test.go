// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aicert"
)

// A route row names both halves of the chain and where its runs ended.
// A stale row says why. With no route record the report prints no table.
func TestTheRouteReportNamesBothModelsAndWhereRunsEnded(t *testing.T) {
	if out := renderRoutes(nil); out != "" {
		t.Fatalf("an empty route report printed:\n%s", out)
	}
	rec := aicert.Record{
		Task: "mail_assessment", Kind: aicert.KindRoute, Site: "classification", Provider: "decider", Model: "decide-1",
		EnvClass: "cloud_frontier", Verdict: aicert.VerdictCertified, Runs: 4, Passed: 4,
		Route: &aicert.RouteStats{ReviewProvider: "reviewer", ReviewModel: "review-1", Local: 1, Settled: 2, Reviewed: 1, FallbackRate: 0.25},
	}
	out := renderRoutes([]aicert.RouteRow{
		{Site: "mail_assessment/classification", Record: rec, Standing: aicert.Standing{Measured: 1, Total: 1}},
		{Site: "mail_assessment/classification", Record: rec, Standing: aicert.Standing{
			Stale: true, Moved: []string{"a"}, MovedParts: map[string]aicert.StampParts{"a": {Case: true}}, Total: 1,
		}},
	})
	fields := strings.Fields(strings.Split(out, "\n")[4])
	want := []string{
		"mail_assessment/classification", aicert.StatusCurrent, aicert.VerdictCertified, "decider", "·", "decide-1",
		"reviewer", "·", "review-1", "cloud_frontier", "4", "4", "1", "0", "2", "0", "1", "0", "0", "0.25",
	}
	if strings.Join(fields, " ") != strings.Join(want, " ") {
		t.Errorf("route row = %q, want %q", fields, want)
	}
	if !strings.Contains(out, "  - mail_assessment/classification on decide-1 · cloud_frontier: ") {
		t.Errorf("the stale route row gives no reason:\n%s", out)
	}
}

// A route record with no stats fills every chain column as unmeasured. The
// table keeps its shape, and no cell shifts under the wrong header.
func TestARouteRowWithNoStatsReadsUnmeasured(t *testing.T) {
	rec := aicert.Record{Task: "mail_assessment", Kind: aicert.KindRoute, Site: "privacy", Provider: "decider", Model: "decide-1"}
	cells := routeCells(aicert.RouteRow{Site: "mail_assessment/privacy", Record: rec})
	if len(cells) != len(routeColumns) {
		t.Fatalf("cells = %d, want one per column (%d)", len(cells), len(routeColumns))
	}
	for i, cell := range cells[4:] {
		if cell != aicert.Unmeasured {
			t.Errorf("column %s = %q, want %q", routeColumns[i+4], cell, aicert.Unmeasured)
		}
	}
}
