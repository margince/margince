// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// The plan behind each customer test over an activity's links: the follow-up
// reads and the customer meeting list. Links analyzed right after a reset look
// empty to the planner. That must not make a read test every link per candidate.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// The other links outnumber perMeetingSteps a candidate. So a step that runs
// once for every link on record fails the per-candidate bound.
const (
	armSentMail   = 150
	armOtherLinks = 2000
)

func TestTheMeetingFollowUpTestsOnlyEachMeetingsOwnLinksWhenLinksLookEmpty(t *testing.T) {
	plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, asOf time.Time) (string, []any, error) {
		return meetingFollowUpsStatement(e.as(), asOf, 3, everyMeetingFollowUp, AwaitingReplyScanCap)
	})
	if want := min(planMeetings, AwaitingReplyScanCap); plan.ActualRows != float64(want) {
		t.Fatalf("the read answered %.0f meetings, want %d", plan.ActualRows, want)
	}
	assertStepsRunPerCandidate(t, plan, planMeetings, openDealArm)
}

func TestTheAwaitingReplyTestsOnlyEachMailsOwnLinksWhenLinksLookEmpty(t *testing.T) {
	plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, asOf time.Time) (string, []any, error) {
		return awaitingRepliesStatement(e.as(), asOf, 3, nil)
	})
	if plan.ActualRows != armSentMail {
		t.Fatalf("the read answered %.0f messages, want %d", plan.ActualRows, armSentMail)
	}
	assertStepsRunPerCandidate(t, plan, armSentMail, openDealArm)
}

func TestTheCustomerMeetingListTestsOnlyEachMeetingsOwnLinksWhenLinksLookEmpty(t *testing.T) {
	plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, asOf time.Time) (string, []any, error) {
		kind := "meeting"
		page, err := timelinePageSQL(e.as(), ListActivitiesInput{Kind: &kind, CustomerMeetingsOnly: true, AsOf: &asOf}, planMeetings)
		return page.sql, page.args, err
	})
	// The page is as long as the meetings, so it holds them all.
	if plan.ActualRows != planMeetings {
		t.Fatalf("the list answered %.0f meetings, want all %d", plan.ActualRows, planMeetings)
	}
	assertStepsRunPerCandidate(t, plan, planMeetings, visibleContactProbe)
}

// explainWithLinksLookingEmpty seeds the reader's meetings and sent mail among
// other links, and analyzes every table. It pins contacts, links and
// participants as analyzed while empty, then runs the statement.
func explainWithLinksLookingEmpty(t *testing.T, statementFor func(*promiseEnv, time.Time) (string, []any, error)) planNode {
	t.Helper()
	e := setupPromises(t)
	ctx := context.Background()
	tx, err := e.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back the seeded mail: %v", err)
		}
	}()
	seedDealMeetingsAmongOtherMail(ctx, t, tx, e.rep, 0, 0)
	seedSentMailToDeals(ctx, t, tx)
	seedOtherContactsMail(ctx, t, tx)
	if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "ANALYZE"); err != nil {
		t.Fatal(err)
	}
	pinAnalyzedEmpty(ctx, t, tx)
	statement, args, err := statementFor(e, clocktest.Now(t))
	if err != nil {
		t.Fatal(err)
	}
	// Bounded, the read takes well under a second. A walk of every link per candidate runs far longer.
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '15s'"); err != nil {
		t.Fatal(err)
	}
	var raw string
	err = tx.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+statement, args...).Scan(&raw)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.QueryCanceled {
		t.Fatal("the read ran past 15s with links looking empty: a step walks every link once per candidate")
	}
	if err != nil {
		t.Fatalf("running the read: %v", err)
	}
	return decodePlan(t, raw)
}

// assertStepsRunPerCandidate holds every step to a few runs per candidate, the
// customer test's probes among them. customerTest names one of its steps, so a
// plan that skips the test fails.
func assertStepsRunPerCandidate(t *testing.T, plan planNode, candidates int, customerTest planStep) {
	t.Helper()
	tested := 0.0
	plan.walk(func(n planNode) {
		if n.ActualLoops > float64(perMeetingSteps*candidates) {
			t.Errorf("%s %s %s ran %.0f times for %d candidates, more than %d a candidate",
				n.NodeType, n.RelationName, n.Alias, n.ActualLoops, candidates, perMeetingSteps)
		}
		if n.RelationName == customerTest.relation && planCopySuffix.ReplaceAllString(n.Alias, "") == customerTest.alias {
			tested += n.ActualLoops
		}
	})
	if tested == 0 {
		t.Fatalf("the plan never reads %s as %s, so this test checks nothing", customerTest.relation, customerTest.alias)
	}
}

// planStep names a scan by its relation and its alias without EXPLAIN's copy suffix.
type planStep struct{ relation, alias string }

// The follow-up reads test an open deal as d; the meeting list tests a
// linked contact's visibility as sp (auth.LinkTargetReadableClause).
var (
	openDealArm         = planStep{"deal", "d"}
	visibleContactProbe = planStep{"contact", "sp"}
)

// seedSentMailToDeals logs mail the reader sent after the seeded meetings.
// Each goes to a contact of its own, filed under one of the seeded open deals.
func seedSentMailToDeals(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE arm_mail AS
	  SELECT gen_random_uuid() id, gen_random_uuid() contact, g, d.id deal
	    FROM plan_seed s CROSS JOIN LATERAL generate_series(1, $1::int) g JOIN plan_deal d ON d.n = 1 + g % s.deals`, armSentMail); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
	INSERT INTO contact (id, full_name, source, captured_by, owner_id)
	  SELECT m.contact, 'Addressee '||m.g, 'manual', 'human:seed', s.rep FROM arm_mail m, plan_seed s;
	INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by, thread_key)
	  SELECT m.id, 'email', 'Proposal '||m.g, s.at - interval '4 days' - m.g * interval '1 minute', 'outbound', 'manual', 'human:seed', 'arm'||m.g
	    FROM arm_mail m, plan_seed s;
	INSERT INTO activity_participant (activity_id, user_id, role) SELECT m.id, s.rep, 'from' FROM arm_mail m, plan_seed s;
	INSERT INTO activity_link (activity_id, entity_type, contact_id) SELECT id, 'contact', contact FROM arm_mail;
	INSERT INTO activity_link (activity_id, entity_type, deal_id) SELECT id, 'deal', deal FROM arm_mail`); err != nil {
		t.Fatalf("seeding the sent mail: %v", err)
	}
}

// seedOtherContactsMail files armOtherLinks mail under contacts of their own.
// The reads under test derive nothing from what the triggers stamp on it, so
// the triggers are skipped for the rest of this seed.
func seedOtherContactsMail(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE arm_other AS
	  SELECT gen_random_uuid() mail, gen_random_uuid() contact, g FROM generate_series(1, $1::int) g`, armOtherLinks); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, seedReplicaRole+`
	INSERT INTO contact (id, full_name, source, captured_by) SELECT contact, 'Other '||g, 'manual', 'human:seed' FROM arm_other;
	INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by, thread_key)
	  SELECT o.mail, 'email', 'Other mail '||o.g, s.at - interval '2 days', 'outbound', 'manual', 'human:seed', 'other'||o.g
	    FROM arm_other o, plan_seed s;
	INSERT INTO activity_link (activity_id, entity_type, contact_id) SELECT mail, 'contact', contact FROM arm_other;
	`+seedOriginRole); err != nil {
		t.Fatalf("seeding the other contacts' mail: %v", err)
	}
}
