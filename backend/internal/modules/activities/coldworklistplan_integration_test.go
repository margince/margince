// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A seat's page reads the seat's own mail by id. A seat may have less young
// mail than the cap. A walk of the date index then never stops early, and it
// reads every young mail the team received.
func TestASeatsPageReadsItsOwnMailNotTheTeamsHorizon(t *testing.T) {
	t.Parallel()
	const pageCap = 3
	seat := ids.NewV7()
	onSeededMailbox(t, func(ctx context.Context, tx pgx.Tx) {
		// Two young mails reach the seat. Every other mail goes to a colleague,
		// and the colleagues' young mail is many times the page.
		if _, err := tx.Exec(ctx, `
			UPDATE activity_participant p SET address = 'rep'||i.g % 10||'@work.test'
			  FROM mailbox_inbound i WHERE p.activity_id = i.id AND p.role = 'to';
			WITH young AS (
			  INSERT INTO activity (kind, subject, occurred_at, direction, source, captured_by, thread_key)
			  SELECT 'email', 'Busy '||g, $1::timestamptz - (g % 600) * interval '1 hour', 'inbound', 'manual', 'human:seed', 'busy'||g
			    FROM generate_series(1, 20000) g RETURNING id, subject)
			INSERT INTO activity_participant (activity_id, address, role)
			  SELECT id, 'rep'||length(subject) % 10||'@work.test', 'to' FROM young;
			UPDATE activity_participant p SET address = 'seat@work.test'
			  FROM (SELECT id FROM mailbox_inbound ORDER BY at_time DESC LIMIT 2) young
			 WHERE p.activity_id = young.id AND p.role = 'to'`, pgx.QueryExecModeSimpleProtocol, clocktest.Now(t)); err != nil {
			t.Fatal(err)
		}
		args := []any{clocktest.Now(t)}
		arg := func(v any) int { args = append(args, v); return len(args) }
		identities := fmt.Sprintf("jsonb_build_object($%d::text, jsonb_build_array('seat@work.test'))", arg(seat.String()))
		narrowed := personalMailResponsibilitySQL(&seat, identities, arg, "$1::timestamptz", "30")
		limit := waitingLimitSQL(arg, pageCap) + "::int"
		eligible := waitingPlanProbeFromSQL + " AND " + strings.ReplaceAll(narrowed, "%", "%%")
		statement := fmt.Sprintf(strings.ReplaceAll(waitingCappedArmsSQL, waitingEligibleFromSQL, eligible), 1, nil, nil, limit, 30)
		plan := explainVariant(ctx, t, tx, "ANALYZE activity, activity_participant",
			"SET LOCAL plan_cache_mode = force_generic_plan; SET LOCAL max_parallel_workers_per_gather = 0",
			"EXPLAIN (ANALYZE, FORMAT JSON) ", statement, args...)
		judged, read := waitingPlanWork(plan)
		if judged == 0 {
			t.Fatal("the page judged no mail, so the seat's young mail is not on it and this test checks nothing")
		}
		if indexes := candidateIndexes(plan); len(indexes) == 0 || slices.ContainsFunc(indexes, func(index string) bool { return index != "activity_pkey" }) {
			t.Errorf("the page read activity by %v for a seat with 2 young mails, not by id alone", indexes)
		}
		if read > 4*pageCap {
			t.Errorf("the page read %v messages and judged %v for a seat with 2 young mails", read, judged)
		}
	})
}

// candidateIndexes names every index the plan reads the candidate activity by,
// a bitmap's own index scans included.
func candidateIndexes(plan planNode) []string {
	var out []string
	plan.walk(func(n planNode) {
		if n.RelationName != "activity" || planCopySuffix.ReplaceAllString(n.Alias, "") != "a" {
			return
		}
		if n.IndexName != "" {
			out = append(out, n.IndexName)
		}
		out = append(out, bitmapIndexes(n)...)
	})
	return out
}

// bitmapIndexes names the index scans a bitmap heap scan combines, leaving out
// the subplans its filter runs.
func bitmapIndexes(n planNode) []string {
	var out []string
	for _, child := range n.Plans {
		switch {
		case child.Parent != "Outer" && child.Parent != "Member":
		case child.NodeType == "Bitmap Index Scan":
			out = append(out, child.IndexName)
		default:
			out = append(out, bitmapIndexes(child)...)
		}
	}
	return out
}

// A statement tests its activities against its one gated set by a hashed
// lookup. Planned as a join, the set is priced at a few rows and read once for
// every activity the statement reaches.
func TestTheGatedSetIsAHashedLookup(t *testing.T) {
	t.Parallel()
	statement := `WITH readable AS MATERIALIZED (SELECT id FROM activity WHERE archived_at IS NULL)
		SELECT later.id FROM activity later WHERE later.direction = 'inbound' AND ` + InGatedSetSQL("readable", "later")
	plan := explainOnMailbox(t, "", "SET LOCAL max_parallel_workers_per_gather = 0", "EXPLAIN (ANALYZE, FORMAT JSON) ", statement)
	hashed, setScans := false, 0.0
	plan.walk(func(n planNode) {
		if strings.Contains(n.Filter, "hashed SubPlan") {
			hashed = true
		}
		if n.NodeType == "CTE Scan" && n.Alias != "" && planCopySuffix.ReplaceAllString(n.Alias, "") == "readable" {
			setScans += n.ActualLoops
		}
	})
	if !hashed || setScans > 1 {
		t.Errorf("the gated set is not one hashed lookup (hashed=%v, set scanned %v times)", hashed, setScans)
	}
}
