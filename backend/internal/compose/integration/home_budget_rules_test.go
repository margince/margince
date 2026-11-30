// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/platform/database"
)

// Cold reads start without kept answers or prepared plans. The three-second
// budget includes each fresh test app's first HTTP handshake and DB planning.
const (
	homeColdBudget = 3 * time.Second
	homeWarmBudget = 250 * time.Millisecond
	// homeColdRounds is how many cold reads the cold p95 is taken over. At ten
	// the p95 is the slowest read. At thirty a single slow boot no longer moves
	// it; a second one is needed.
	homeColdRounds = 30
	// homeMissBudget holds the read a running server assembles after a write
	// forgot the reader's kept answer, its plans already chosen.
	homeMissBudget = 500 * time.Millisecond
)

// homeBudgetModeEnv picks how the check judges speed. "absolute" (the default)
// holds each read to its fixed budget. "relative" leaves speed to
// scripts/home-budget-compare.sh, which compares the run with one of the merge
// base on the same runner. It still fails a read not measured cleanly.
const homeBudgetModeEnv = "MARGINCE_HOME_BUDGET_MODE"

type homeBudgetMode int

const (
	homeBudgetAbsolute homeBudgetMode = iota
	homeBudgetRelative
)

// The cold and warm passes over Home's reads. Their flow names are Home's own,
// so no DailyKnownIssues entry can ever cover one of their rows.
var (
	homeColdFlow = dailyFlow{Name: "home_cold", ID: "HOME-API", Budget: homeColdBudget, PerCall: true, Calls: homeCalls}
	homeMissFlow = dailyFlow{Name: "home_miss", ID: "HOME-API", Budget: homeMissBudget, PerCall: true, Calls: homeCalls}
	homeWarmFlow = dailyFlow{Name: "home_warm", ID: "HOME-API", Budget: homeWarmBudget, PerCall: true, Calls: homeCalls}
)

const homeStatementBudget = 160 << 10

func homeSQLSizeFailure(largest int64) string {
	if largest < int64(database.CensusMinBytes) || largest > homeStatementBudget {
		return fmt.Sprintf("SQL size %d bytes is outside %d-%d bytes", largest, database.CensusMinBytes, homeStatementBudget)
	}
	return ""
}

// homePlannedSamples is how many samples each pass takes per read: one per
// cold round, and the daily sampler's count warm.
var homePlannedSamples = map[string]int{
	homeColdFlow.Name: homeColdRounds, homeMissFlow.Name: homeColdRounds, homeWarmFlow.Name: dailySamples,
}

// HomeBudgetFailures names every reason the Home check fails. It judges each
// row on its own p95 with the daily rule, and never asks DailyKnownIssues. In
// relative mode a p95 over budget is no failure; every other reason still is.
func HomeBudgetFailures(results []DailyResult, mode homeBudgetMode) []string {
	if len(results) == 0 {
		return []string{"no Home read was measured"}
	}
	var failures []string
	for _, r := range results {
		planned, known := homePlannedSamples[r.Flow]
		switch verdict := judgeP95(r.P95, r.Budget, r.Samples); {
		case !known:
			failures = append(failures, fmt.Sprintf("%s: flow %q is neither Home pass", r.Row, r.Flow))
		case verdict == DailyNoData:
			failures = append(failures, fmt.Sprintf("%s: no samples, so no p95 to judge", r.Row))
		case r.Samples != planned:
			failures = append(failures, fmt.Sprintf("%s: %d samples, want %d", r.Row, r.Samples, planned))
		case verdict == DailyOver && mode == homeBudgetAbsolute:
			failures = append(failures, fmt.Sprintf("%s: p95 %d ms is at or over its %d ms budget",
				r.Row, r.P95.Milliseconds(), r.Budget.Milliseconds()))
		}
		if r.Status5xx > 0 {
			failures = append(failures, fmt.Sprintf("%s: %d server errors", r.Row, r.Status5xx))
		}
		if r.Status422 > 0 {
			failures = append(failures, fmt.Sprintf("%s: refused %d times with 422", r.Row, r.Status422))
		}
	}
	return failures
}

// homeRequired keeps the rows the judge must see: every read in every pass,
// except an optional one the corpus has nothing behind. A required read with
// no row at all comes back with zero samples, so the judge fails it.
func homeRequired(rows []dailyRow, calls []dailyCall) []DailyResult {
	var required []DailyResult
	for _, flow := range []dailyFlow{homeColdFlow, homeMissFlow, homeWarmFlow} {
		for _, call := range calls {
			name := dailyRowName(flow.Name, call)
			at := slices.IndexFunc(rows, func(r dailyRow) bool { return r.Measurement.Name == name })
			switch {
			case at >= 0 && (rows[at].Result.Samples > 0 || !call.Optional):
				required = append(required, rows[at].Result)
			case at < 0 && !call.Optional:
				required = append(required, DailyResult{Flow: flow.Name, Row: name, Budget: flow.Budget})
			}
		}
	}
	return required
}

// postgresCustomPlanTrials is how many custom plans Postgres makes for a
// prepared statement before the next run weighs the generic plan
// (choose_custom_plan in plancache.c). It is not a setting.
const postgresCustomPlanTrials = 5

// preparedStatement names one prepared statement on one server connection.
type preparedStatement struct {
	pid  uint32
	name string
}

// planCount is how often Postgres ran a prepared statement on each kind of
// plan, and the statement's SQL.
type planCount struct {
	custom, generic int64
	sql             string
}

// inCustomPlanTrials names, on every connection, the statements still in their
// custom-plan trials whose SQL ran on any connection between the two readings.
// A trial ends at the run that weighs the generic plan, so a statement that has
// made only postgresCustomPlanTrials custom plans is still in it.
func inCustomPlanTrials(before, after map[preparedStatement]planCount) []preparedStatement {
	ran := map[string]bool{}
	for statement, now := range after {
		then := before[statement]
		if now.custom+now.generic > then.custom+then.generic {
			ran[statement.name] = true
		}
	}
	var trying []preparedStatement
	for statement, now := range after {
		if ran[statement.name] && now.generic == 0 && now.custom <= postgresCustomPlanTrials {
			trying = append(trying, statement)
		}
	}
	return trying
}

// homeReadsDeclaration is HOME_READS in the frontend's Home judge, the reads the
// browser check waits for.
var homeReadsDeclaration = regexp.MustCompile(`export const HOME_READS = \[([^\]]*)\] as const;`)

// homeReadsGaps names what is wrong with the HOME_READS declaration in source,
// against the read names this check times.
func homeReadsGaps(source []byte, timed []string) []string {
	declared := homeReadsDeclaration.FindSubmatch(source)
	if declared == nil {
		return []string{"declares no HOME_READS list this check can read"}
	}
	var reads, gaps []string
	for read := range strings.SplitSeq(string(declared[1]), ",") {
		if read = strings.Trim(strings.TrimSpace(read), `"`); read != "" {
			reads = append(reads, read)
		}
	}
	if len(reads) == 0 {
		return []string{"HOME_READS is empty, so the browser check waits for no read"}
	}
	for _, read := range reads {
		if !slices.Contains(timed, read) {
			gaps = append(gaps, fmt.Sprintf("the browser check waits for Home read %q, which homeCalls does not time", read))
		}
	}
	return gaps
}
