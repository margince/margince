// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// The route table the report prints after the decision table. It lists each
// committed route record: one site's chain, graded on the answer it stores.
// It also says how often the chain needed the review model.

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/compose/aitasks"
)

var routeColumns = []string{
	siteColumn, statusColumn, "VERDICT", "DECISION_MODEL", "REVIEW_MODEL", envColumn, runsColumn, "PASSED",
	"LOCAL", "LOCAL_WRONG", "SETTLED", "SETTLED_WRONG", "REVIEWED", "REVIEWED_WRONG", "UNDECIDED", "FALLBACK_RATE",
}

// routeReport is the route table over this build's route stamps. A stamp that
// cannot be computed ends the report, as a stale one cannot be told from a current one.
func routeReport(corpus []aicert.Scenario, census *aitasks.Registry, records []aicert.Record) string {
	stamps, err := aicert.CurrentRouteStamps(context.Background(), corpus, census)
	if err != nil {
		fmt.Fprintf(os.Stderr, "reportcmd: %v\n", err)
		os.Exit(1)
	}
	return renderRoutes(aicert.RouteReadiness(stamps, records))
}

// renderRoutes reports the route records, or nothing when none is committed:
// a site without a chain has no route to report.
func renderRoutes(rows []aicert.RouteRow) string {
	if len(rows) == 0 {
		return ""
	}
	var buf strings.Builder
	buf.WriteString("\nRoutes: each site's chain as production runs it; FALLBACK_RATE is how often it paid the review model.\n\n")
	w := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	lines := []string{strings.Join(routeColumns, "\t")}
	var reasons []string
	for _, row := range rows {
		lines = append(lines, strings.Join(routeCells(row), "\t"))
		if reason := row.Standing.Reason(); reason != "" {
			reasons = append(reasons, "  - "+row.Site+" on "+row.Record.Model+" · "+row.Record.EnvClass+": "+reason)
		}
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return fmt.Sprintf("aicert: formatting the route report: %v\n", err)
		}
	}
	if err := w.Flush(); err != nil {
		return fmt.Sprintf("aicert: formatting the route report: %v\n", err)
	}
	for _, reason := range reasons {
		buf.WriteString(reason + "\n")
	}
	return buf.String()
}

func routeCells(row aicert.RouteRow) []string {
	rec := row.Record
	cells := []string{row.Site, row.Status(), rec.Verdict, rec.Provider + " · " + rec.Model}
	stats := rec.Route
	if stats == nil {
		for len(cells) < len(routeColumns) {
			cells = append(cells, aicert.Unmeasured)
		}
		return cells
	}
	return append(cells, stats.ReviewProvider+" · "+stats.ReviewModel, rec.EnvClass,
		fmt.Sprint(rec.Runs), fmt.Sprint(rec.Passed), fmt.Sprint(stats.Local), fmt.Sprint(stats.LocalWrong), fmt.Sprint(stats.Settled), fmt.Sprint(stats.SettledWrong),
		fmt.Sprint(stats.Reviewed), fmt.Sprint(stats.ReviewedWrong), fmt.Sprint(stats.Undecided), fmt.Sprintf("%.2f", stats.FallbackRate))
}
