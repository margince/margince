// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The two `OR` forms of the owner query, and the `UNION` form beside them.
// The first `OR` form joins the company. The second asks a subquery.
var ownerQueryForms = []struct{ name, sql string }{
	{"or_join", `SELECT d.id FROM deal d LEFT JOIN company c ON c.id = d.company_id
	      WHERE d.status = 'open' AND d.archived_at IS NULL AND (d.owner_id = $1 OR (c.owner_id = $1 AND c.archived_at IS NULL))`},
	{"or_subquery", `SELECT d.id FROM deal d
	      WHERE d.status = 'open' AND d.archived_at IS NULL
	        AND (d.owner_id = $1 OR d.company_id IN (SELECT id FROM company WHERE owner_id = $1 AND archived_at IS NULL))`},
	{"union", ownedDealsUnionSQL},
}

const (
	explainRuns      = 5
	explainTimeout   = "60s"
	planLinesToPrint = 40
)

var (
	ownerPlanLine = regexp.MustCompile(`Planning Time: ([0-9.]+) ms`)
	executionLine = regexp.MustCompile(`Execution Time: ([0-9.]+) ms`)
)

// explained is one EXPLAIN (ANALYZE, BUFFERS) run of an owner query.
type explained struct {
	planning, execution float64
	plan                []string
	err                 error
}

func explainOwnerQuery(ctx context.Context, m *costMeter, sql string, uid ids.UUID) explained {
	var out explained
	out.err = database.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '"+explainTimeout+"'"); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				return err
			}
			out.plan = append(out.plan, line)
			if m := ownerPlanLine.FindStringSubmatch(line); m != nil {
				out.planning, _ = strconv.ParseFloat(m[1], 64)
			}
			if m := executionLine.FindStringSubmatch(line); m != nil {
				out.execution, _ = strconv.ParseFloat(m[1], 64)
			}
		}
		return rows.Err()
	})
	return out
}

// logOwnerPlans records `EXPLAIN (ANALYZE, BUFFERS)` timings of the `OR` forms
// and of the `UNION` form for one owner. It also records each plan for the
// largest sellers.
func logOwnerPlans(t *testing.T, e *apptest.AppEnv, m *costMeter, s costSeller) {
	t.Helper()
	ctx := sellerCtx(t, e, s.Seat)
	uid := ids.MustParse(s.Seat.UserID)
	label := fmt.Sprintf("seller with %d deals", s.Deals)
	if s.Deals < 0 {
		label = "the corpus's heaviest owner"
	}
	for _, form := range ownerQueryForms {
		var runs []explained
		for range explainRuns {
			r := explainOwnerQuery(ctx, m, form.sql, uid)
			if r.err != nil {
				t.Logf("home-read-cost: owner query %-11s %s: failed after %s: %v", form.name, label, explainTimeout, r.err)
				runs = nil
				break
			}
			runs = append(runs, r)
		}
		if len(runs) == 0 {
			continue
		}
		best, worst := runs[0], runs[0]
		for _, r := range runs {
			if r.execution < best.execution {
				best = r
			}
			if r.execution > worst.execution {
				worst = r
			}
		}
		t.Logf("home-read-cost: owner query %-11s %s: execution best %.2f ms worst %.2f ms, planning %.2f ms (best of %d EXPLAIN ANALYZE runs)",
			form.name, label, best.execution, worst.execution, best.planning, len(runs))
		if s.Deals == 300 || s.Deals < 0 {
			plan := best.plan
			if len(plan) > planLinesToPrint {
				plan = plan[:planLinesToPrint]
			}
			t.Logf("home-read-cost: plan of %s for %s:\n%s", form.name, label, strings.Join(plan, "\n"))
		}
	}
}

// logCurrentMovesCallees runs CurrentMoves once with every statement noted.
// The count per callee comes from what the pool ran, in order. The total
// matches the statement counter of the same run.
func logCurrentMovesCallees(t *testing.T, e *apptest.AppEnv, s costSeller) {
	t.Helper()
	m := newCostMeter(t, e)
	ctx := sellerCtx(t, e, s.Seat)
	uid := ids.MustParse(s.Seat.UserID)
	status := compose.DealStatusForHomeReadCost(m.pool, time.Now)
	dealIDs := ownedOpenDealIDs(ctx, t, m, uid)
	for range homeReadCostWarmup {
		if _, err := status.CurrentMoves(ctx, dealIDs); err != nil {
			t.Fatalf("CurrentMoves: %v", err)
		}
	}
	database.ForgetInstallationProof(m.pool)
	mctx, stmts := database.WithStatementMeter(ctx)
	m.sql.Start()
	moves, err := status.CurrentMoves(mctx, dealIDs)
	noted, own, gaps := m.sql.Recorded()
	if err != nil {
		t.Fatalf("CurrentMoves: %v", err)
	}
	cost := stmts.Cost()
	t.Logf("home-read-cost: CurrentMoves for %d deals returned %d moves: %d statements by the counter, %d noted, %d exchanges",
		len(dealIDs), len(moves), cost.Statements, len(noted), cost.Exchanges)
	counts := map[string]int{}
	took, ownTook := map[string]time.Duration{}, map[string]time.Duration{}
	var order []string
	var lines []string
	labels := calleesOf(noted)
	for i, sql := range noted {
		callee := labels[i]
		if counts[callee] == 0 {
			order = append(order, callee)
		}
		counts[callee]++
		took[callee] += gaps[i]
		ownTook[callee] += own[i]
		lines = append(lines, fmt.Sprintf("%3d %-28s own %7.1f ms gap %7.1f ms %s", i+1, callee, ms(own[i]), ms(gaps[i]), squash(sql, 90)))
	}
	t.Logf("home-read-cost: statements of one CurrentMoves call of seller %d, in order:\n%s", s.Deals, strings.Join(lines, "\n"))
	var tally []string
	for _, callee := range order {
		tally = append(tally, fmt.Sprintf("%s=%d stmts/%.1f ms own/%.1f ms gap", callee, counts[callee], ms(ownTook[callee]), ms(took[callee])))
	}
	t.Logf("home-read-cost: statements and time per callee for seller %d (own is start to rows closed, gap is start to the next start, one run): %s", s.Deals, strings.Join(tally, "; "))
}

func squash(sql string, n int) string {
	flat := strings.Join(strings.Fields(sql), " ")
	if len(flat) > n {
		return flat[:n]
	}
	return flat
}

// calleePhases are the callees of CurrentMoves in the order the call reaches
// them. A statement opens the next phase when its text holds that phase's
// marker. The markers are read off the statement list this bench logs. A
// callee that changes its SQL moves its statements to the phase before it.
var calleePhases = []struct{ callee, marker string }{
	{"snapshot begin", "begin isolation level"},
	{"zone and languages", "select value from setting"},
	{"ListDealsTx", "select id, name, amount_minor, expected_arr_minor"},
	{"ListActivitiesByDealTx x3", "select a.system_text"},
	{"OpenTasksByDealTx", "select d.id, a.id, coalesce(a.subject, ''), case when a.kind = 'task'"},
	{"NextBookedMeetingsByDealTx", "a.occurred_precision from deal d cross join lateral"},
	{"NextMeetingFollowUpsByDealTx", "select value from setting"},
	{"seat batch", "select r.deal_id, r.contact_id"},
	{"withManagerMoves", "select distinct u.id from team_membership"},
	{"CitedActivityContent", "select a.id, a.archived_at is null"},
	{"MovesSetAside", "deal_move_dismissal"},
	{"transaction commit", "commit"},
	{"refreshMoveCoverage", ""},
}

// calleesOf names the callee of each statement of one CurrentMoves call. A
// second page of deals reads again from ListDealsTx and is named as page 2.
func calleesOf(sqls []string) []string {
	out := make([]string, len(sqls))
	phase, pages := 0, 0
	for i, sql := range sqls {
		flat := strings.ToLower(strings.Join(strings.Fields(sql), " "))
		if phase+1 < len(calleePhases) {
			next := calleePhases[phase+1]
			if next.callee == "transaction commit" && flat == "commit" || next.callee != "transaction commit" && strings.Contains(flat, next.marker) {
				phase++
				if next.callee == "ListDealsTx" {
					pages = 1
				}
			} else if phase == 2 && strings.Contains(flat, calleePhases[2].marker) {
				pages++
			}
		}
		out[i] = calleePhases[phase].callee
		if phase == 2 {
			out[i] = fmt.Sprintf("ListDealsTx page %d", pages)
		}
	}
	return out
}

// logLatestActivity times the three "latest activity per deal" reads of
// CurrentMoves for the seller's deals, each on its own and all three together.
func logLatestActivity(t *testing.T, e *apptest.AppEnv, m *costMeter, s costSeller) {
	t.Helper()
	ctx := sellerCtx(t, e, s.Seat)
	uid := ids.MustParse(s.Seat.UserID)
	dealIDs := ownedOpenDealIDs(ctx, t, m, uid)
	now := clocktest.Now(t)
	one, three := 1, 3
	mail := string(crmcontracts.ActivityKindEmail)
	reads := []struct {
		name  string
		input activities.ListActivitiesInput
	}{
		{"request_current", activities.ListActivitiesInput{Kind: &mail, Limit: &one, RequestCurrentAsOf: &now, ReadableOnly: true}},
		{"request_review", activities.ListActivitiesInput{Kind: &mail, Limit: &one, RequestReviewAsOf: &now, ReadableOnly: true}},
		{"last_exchange", activities.ListActivitiesInput{Limit: &one, InteractionsAsOf: &now}},
	}
	run := func(only ...int) func(context.Context) error {
		return func(ctx context.Context) error {
			return database.WithSnapshot(ctx, m.pool, func(ctx context.Context) error {
				return database.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
					for _, i := range only {
						if _, err := activities.ListActivitiesByDealTx(ctx, tx, dealIDs, reads[i].input); err != nil {
							return err
						}
					}
					return nil
				})
			})
		}
	}
	for i, read := range reads {
		r := m.measure(ctx, t, read.name, run(i))
		t.Logf("home-read-cost: latest activity %-16s %d deals: p50 %.1f ms p95 %.1f ms, %d statements, %d round trips",
			read.name, len(dealIDs), ms(r.P50), ms(r.P95), r.Statements, r.Trips)
	}
	reads = append(reads, struct {
		name  string
		input activities.ListActivitiesInput
	}{"combined_proxy", activities.ListActivitiesInput{Limit: &three, ReadableOnly: true}})
	p := m.measure(ctx, t, "combined proxy", run(3))
	t.Logf("home-read-cost: latest activity %-16s %d deals: p50 %.1f ms p95 %.1f ms, %d statements, %d round trips (one read of the latest three activities per deal with the access check; a stand-in for the combined read, which does not exist yet)",
		"combined_proxy", len(dealIDs), ms(p.P50), ms(p.P95), p.Statements, p.Trips)
	r := m.measure(ctx, t, "all three", run(0, 1, 2))
	t.Logf("home-read-cost: latest activity %-16s %d deals: p50 %.1f ms p95 %.1f ms, %d statements, %d round trips",
		"all three", len(dealIDs), ms(r.P50), ms(r.P95), r.Statements, r.Trips)
}

// logQueueSize pages the seller's whole Worklist queue and counts its rows.
// It also counts the rows Home's own read returns when it is not cut at a page.
func logQueueSize(t *testing.T, e *apptest.AppEnv, m *costMeter, s costSeller) {
	t.Helper()
	ctx := sellerCtx(t, e, s.Seat)
	at := clocktest.Now(t).UTC()
	service := compose.NewAttentionService(m.pool, approvals.NewService(compose.InstallationDB(m.pool)), func() time.Time { return at })
	rows, pages, token := 0, 0, ""
	for {
		page, err := service.Worklist(ctx, "mine", "all", ids.UUID{}, 200, token)
		if err != nil {
			t.Fatalf("paging the worklist queue: %v", err)
		}
		rows += len(page.Queue)
		pages++
		if page.NextCursor == nil || *page.NextCursor == "" || pages > 100 {
			break
		}
		token = *page.NextCursor
	}
	home, err := service.OmittingRelationships().ShapedForHome().WorklistView(ctx, "today", "mine", "all", ids.UUID{}, 1000, "")
	if err != nil {
		t.Fatalf("Home's read: %v", err)
	}
	t.Logf("home-read-cost: queue of the seller with %d owned deals: %d rows over %d pages of 200 in the Worklist queue; %d rows in Home's shape",
		s.Deals, rows, pages, len(home.Queue))
}
