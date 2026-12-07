// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// Mail whose thread is already settled, with no request anyone holds, never
// reaches the seat rule, the dearest per-message subquery of the waiting scan.
// The times that rule ran are the messages it judged.
func TestSettledMailIsDroppedBeforeAnyPerMessageSubquery(t *testing.T) {
	t.Parallel()
	const settledShare = 90
	statement := `SELECT a.id FROM activity a
		WHERE a.direction = 'inbound' AND a.archived_at IS NULL
		  AND ` + soleDirectSeatSQL("'{}'::jsonb") + ` IS NULL
		  AND ` + settledOrIntendedSQL("$1::timestamptz")
	plan := explainOnMailbox(t, `
		UPDATE activity SET reply_settled_at = occurred_at + interval '2 days'
		 WHERE id IN (SELECT id FROM mailbox_inbound WHERE g % 100 < `+fmt.Sprint(settledShare)+`);
		ANALYZE activity`,
		"SET LOCAL enable_bitmapscan = off; SET LOCAL max_parallel_workers_per_gather = 0",
		"EXPLAIN (ANALYZE, FORMAT JSON) ", statement, clocktest.Now(t))
	var inbound, kept, probed float64
	plan.walk(func(n planNode) {
		switch {
		case n.Alias == "a" && n.RelationName == "activity":
			inbound, kept = n.ActualRows+n.RemovedByFilter, n.ActualRows
		case strings.HasPrefix(n.Alias, "direct"):
			probed = max(probed, n.ActualLoops)
		}
	})
	if inbound == 0 || kept == 0 || kept >= inbound {
		t.Fatalf("the scan read %v inbound messages and kept %v: the mailbox settles none of them, so this test checks nothing", inbound, kept)
	}
	if probed > kept {
		t.Errorf("the seat rule ran %v times for %v unsettled messages: settled mail is judged by it before its stamp", probed, kept)
	}
}

// The settled term reads the requests a human took once per statement. Read per
// message, that check walks audit_log, and on a large log Postgres prices it
// above the seat rule and runs the seat rule first.
func TestTheSettledTermReadsTakenRequestsOncePerStatement(t *testing.T) {
	t.Parallel()
	plan := explainOnMailbox(t, "", "SET LOCAL max_parallel_workers_per_gather = 0", "EXPLAIN (FORMAT JSON) ",
		`SELECT a.id FROM activity a WHERE a.direction = 'inbound' AND `+settledOrIntendedSQL("$1::timestamptz"),
		clocktest.Now(t))
	var reads []string
	var visit func(n planNode, subplan string)
	visit = func(n planNode, subplan string) {
		if n.SubplanName != "" {
			subplan = n.SubplanName
		}
		if n.Alias == "accepted" {
			reads = append(reads, subplan)
		}
		for _, child := range n.Plans {
			visit(child, subplan)
		}
	}
	visit(plan, "")
	if len(reads) == 0 {
		t.Fatal("the plan reads no taken request, so this test checks nothing")
	}
	for _, subplan := range reads {
		if !strings.HasPrefix(subplan, "InitPlan") {
			t.Errorf("the settled term reads taken requests in %q, once per message; want an InitPlan", subplan)
		}
	}
}

// The waiting queue states the settled rule once, as the term the scan orders
// ahead of its subqueries.
func TestTheWaitingQueueCarriesTheSettledRuleOnce(t *testing.T) {
	t.Parallel()
	if got := strings.Count(waitingEligibleFromSQL, settledOrIntendedSQL("$%[1]d")); got != 1 {
		t.Fatalf("the waiting queue carries the settled rule %d times, want once", got)
	}
}
