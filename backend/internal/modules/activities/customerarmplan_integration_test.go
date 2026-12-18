// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// Plans of the link tests in the follow-up reads, meeting list, waiting queue, response spread and sender repair.
// Links that look empty to the planner must not make any of them test every link per candidate.

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The other links outnumber perMeetingSteps a candidate. So a step that runs
// once for every link on record fails the per-candidate bound.
const (
	planMeetings    = 201
	planDeals       = 20
	perMeetingSteps = 8
	armSentMail     = 150
	armQuestions    = 150
	armOtherLinks   = 2000
)

func TestTheAwaitingReplyTestsOnlyEachMailsOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	for _, includeCommitments := range []bool{false, true} {
		plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, _ pgx.Tx, asOf time.Time) (string, []any, error) {
			return awaitingRepliesStatement(e.as(), asOf, 3, nil, includeCommitments)
		})
		if plan.ActualRows != armSentMail {
			t.Fatalf("the read answered %.0f messages, want %d", plan.ActualRows, armSentMail)
		}
		assertStepsRunPerCandidate(t, plan, armSentMail, openDealArm)
	}
}

func TestTheCustomerMeetingListTestsOnlyEachMeetingsOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, _ pgx.Tx, asOf time.Time) (string, []any, error) {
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

func TestTheWaitingQueueTestsOnlyEachMessagesOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, tx pgx.Tx, asOf time.Time) (string, []any, error) {
		args := []any{}
		arg := func(v any) int { args = append(args, v); return len(args) }
		slots, err := (&Store{}).waitingQueueSlots(e.as(), tx, asOf, mailSeats{}, waitingShape{drawsRows: true}, arg)
		if err != nil {
			return "", nil, err
		}
		slots.values[waitingCapSlot] = waitingLimitSQL(arg, WaitingScanCap)
		return fmt.Sprintf(waitingRepliesSQL, slots.values...), planEachBind(e.as(), args), nil
	})
	if plan.ActualRows != armQuestions {
		t.Fatalf("the queue answered %.0f messages, want all %d questions", plan.ActualRows, armQuestions)
	}
	assertStepsRunPerCandidate(t, plan, armQuestions, unmarkedContactArm)
}

func TestTheResponseSpreadTestsOnlyEachMessagesOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, tx pgx.Tx, asOf time.Time) (string, []any, error) {
		return (&Store{}).waitingHorizonStatement(e.as(), tx, asOf, wholeWindow)
	})
	if plan.ActualRows != 1 {
		t.Fatalf("the spread answered %.0f rows, want its one figure", plan.ActualRows)
	}
	assertStepsRunPerCandidate(t, plan, armQuestions, salesLinkScan)
}

// Every seeded activity is a candidate of the repair's walk.
const armActivities = planMeetings + 2*armSentMail + armQuestions + armOtherLinks

func TestTheProvenSenderWalkTestsOnlyEachActivitysOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	plan := explainWithLinksLookingEmpty(t, func(e *promiseEnv, tx pgx.Tx, _ time.Time) (string, []any, error) {
		sent := &statementQuerier{Tx: tx}
		if _, err := CountProvenSenderActivities(e.as(), sent, armActivities); !errors.Is(err, errRendered) {
			return "", nil, fmt.Errorf("rendering the proven-sender count: %w", err)
		}
		return sent.sql, sent.args, nil
	})
	assertStepsRunPerCandidate(t, plan, armActivities, provenLinkScan)
}

// Pages that dead rows from earlier tests' resets and rollbacks leave behind. Planned
// as empty, contacts and links that span them make a walk of every contact look cheap.
var armSpreadPages = map[string]int{"contact": 800, "activity_link": 500}

// spreadContactsAndLinks grows each table to its armSpreadPages with rows it rolls
// back, so the plan does not depend on how much earlier tests left behind.
func spreadContactsAndLinks(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	spread := map[string]string{
		"contact": `INSERT INTO contact (id, full_name, source, captured_by)
		  SELECT gen_random_uuid(), 'Spread', 'manual', 'human:seed' FROM generate_series(1, 5000)`,
		"activity_link": `INSERT INTO activity_link (activity_id, entity_type, contact_id)
		  SELECT gen_random_uuid(), 'contact', gen_random_uuid() FROM generate_series(1, 5000)`,
	}
	for table, pages := range armSpreadPages {
		for spreadPages(ctx, t, tx, table) < pages {
			if _, err := tx.Exec(ctx, "SAVEPOINT arm_spread;\n"+seedReplicaRole+spread[table]); err != nil {
				t.Fatalf("spreading %s: %v", table, err)
			}
			if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT arm_spread"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func spreadPages(ctx context.Context, t *testing.T, tx pgx.Tx, table string) int {
	t.Helper()
	var pages int
	if err := tx.QueryRow(ctx, `SELECT pg_relation_size($1::regclass) / current_setting('block_size')::int`, table).Scan(&pages); err != nil {
		t.Fatal(err)
	}
	return pages
}

// reanalyzeWithoutTheSeed analyzes the tables once the seed is rolled back. ANALYZE
// writes table sizes in place, past any rollback, so the next test sees the true ones.
func reanalyzeWithoutTheSeed(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT arm_seed; ANALYZE"); err != nil {
		t.Errorf("analyzing the tables without the seed: %v", err)
	}
}

// statementQuerier keeps the statement a querier-taking read sends and fails it.
type statementQuerier struct {
	pgx.Tx
	sql  string
	args []any
}

func (q *statementQuerier) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	q.sql, q.args = sql, args
	return renderedRow{}
}

type renderedRow struct{}

func (renderedRow) Scan(...any) error { return errRendered }

// explainWithLinksLookingEmpty pins its tables only after a full ANALYZE, so the rest look current.
func explainWithLinksLookingEmpty(t *testing.T, statementFor func(*promiseEnv, pgx.Tx, time.Time) (string, []any, error)) planNode {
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
	if _, err := tx.Exec(ctx, "SAVEPOINT arm_seed"); err != nil {
		t.Fatal(err)
	}
	defer reanalyzeWithoutTheSeed(ctx, t, tx)
	seedDealMeetings(ctx, t, tx, e.rep)
	seedSentMailToDeals(ctx, t, tx)
	seedCustomerQuestions(ctx, t, tx)
	seedOtherContactsMail(ctx, t, tx)
	spreadContactsAndLinks(ctx, t, tx)
	if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "ANALYZE"); err != nil {
		t.Fatal(err)
	}
	pinAnalyzedEmpty(ctx, t, tx)
	statement, args, err := statementFor(e, tx, clocktest.Now(t))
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
// linked contact's visibility as sp (auth.LinkTargetReadableClause). The queue
// tests that a contact is not marked as sc, the spread reads links as sales,
// and the sender repair reads them as l.
var (
	openDealArm         = planStep{"deal", "d"}
	visibleContactProbe = planStep{"contact", "sp"}
	unmarkedContactArm  = planStep{"contact", "sc"}
	salesLinkScan       = planStep{"activity_link", "sales"}
	provenLinkScan      = planStep{"activity_link", "l"}
)

// seedSentMailToDeals logs mail the reader sent after the seeded meetings.
// Each goes to a contact of its own, filed under one of the seeded open deals.
// A later mail on each thread goes to a stranger, so it answers nothing.
func seedSentMailToDeals(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE arm_mail AS
	  SELECT gen_random_uuid() id, gen_random_uuid() contact, gen_random_uuid() later, gen_random_uuid() stranger, g, d.id deal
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
	INSERT INTO activity_link (activity_id, entity_type, deal_id) SELECT id, 'deal', deal FROM arm_mail;
	INSERT INTO contact (id, full_name, source, captured_by, owner_id)
	  SELECT m.stranger, 'Stranger '||m.g, 'manual', 'human:seed', s.rep FROM arm_mail m, plan_seed s;
	INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by, thread_key)
	  SELECT m.later, 'email', 'Fwd: Proposal '||m.g, s.at - interval '3 days', 'outbound', 'manual', 'human:seed', 'arm'||m.g
	    FROM arm_mail m, plan_seed s;
	INSERT INTO activity_link (activity_id, entity_type, contact_id) SELECT later, 'contact', stranger FROM arm_mail`); err != nil {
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

// seedCustomerQuestions logs armQuestions messages from customers of the
// reader's own to the reader's address, each on its own thread and unanswered.
func seedCustomerQuestions(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE arm_question AS
	  SELECT gen_random_uuid() id, gen_random_uuid() contact, g, 'customer'||g||'@customers.example' address
	    FROM generate_series(1, $1::int) g`, armQuestions); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
	INSERT INTO contact (id, full_name, source, captured_by, owner_id)
	  SELECT q.contact, 'Customer '||q.g, 'manual', 'human:seed', s.rep FROM arm_question q, plan_seed s;
	INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by, thread_key, counterparty_email)
	  SELECT q.id, 'email', 'Question '||q.g, s.at - interval '1 day' - q.g * interval '1 minute', 'inbound', 'manual', 'human:seed',
	         'question'||q.g, q.address
	    FROM arm_question q, plan_seed s;
	INSERT INTO activity_participant (activity_id, address, address_domain_folded, role)
	  SELECT id, address, 'customers.example', 'from' FROM arm_question;
	INSERT INTO activity_participant (activity_id, address, role)
	  SELECT q.id, seat.email, 'to' FROM arm_question q, plan_seed s JOIN app_user seat ON seat.id = s.rep;
	INSERT INTO activity_link (activity_id, entity_type, contact_id) SELECT id, 'contact', contact FROM arm_question`); err != nil {
		t.Fatalf("seeding the customers' questions: %v", err)
	}
}

// pinAnalyzedEmpty leaves contacts, links and participants as an analyze right after
// a reset leaves them. They hold pages but no rows, so the planner sees none.
func pinAnalyzedEmpty(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(ctx, `UPDATE pg_class SET reltuples = 0,
	  relpages = greatest(1, pg_relation_size(oid) / current_setting('block_size')::int)
	 WHERE relnamespace = 'public'::regnamespace AND relname IN ('contact', 'activity_link', 'activity_participant')`); err != nil {
		t.Fatal(err)
	}
}

func seedDealMeetings(ctx context.Context, t *testing.T, tx pgx.Tx, rep ids.UUID) {
	t.Helper()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE plan_seed AS
	  SELECT $1::uuid rep, $2::timestamptz at, gen_random_uuid() pipeline, $3::int meetings, $4::int deals`,
		rep, clocktest.Now(t), planMeetings, planDeals); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
	INSERT INTO pipeline (id, name) SELECT pipeline, 'Plan pipeline' FROM plan_seed;
	INSERT INTO stage (id, pipeline_id, name, "position") SELECT pipeline, pipeline, 'Qualified', 1 FROM plan_seed;
	CREATE TEMP TABLE plan_deal AS SELECT n, gen_random_uuid() id FROM plan_seed s, generate_series(1, s.deals) n;
	INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
	  SELECT d.id, 'Deal '||d.n, 'open', s.rep, s.pipeline, s.pipeline, 'manual', 'system' FROM plan_deal d, plan_seed s;
	CREATE TEMP TABLE plan_meeting AS
	  SELECT gen_random_uuid() id, gen_random_uuid() contact, g, d.id deal,
	         s.at - interval '4 days' - random() * interval '12 days' at_time
	    FROM plan_seed s CROSS JOIN LATERAL generate_series(1, s.meetings) g
	    JOIN plan_deal d ON d.n = greatest(1, g - (s.meetings - s.deals));
	INSERT INTO contact (id, full_name, source, captured_by, owner_id)
	  SELECT m.contact, 'Attendee '||m.g, 'manual', 'human:seed', s.rep FROM plan_meeting m, plan_seed s;
	INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by, meeting_status)
	  SELECT id, 'meeting', 'Meeting '||g, at_time, 'outbound', 'manual', 'human:seed', 'held' FROM plan_meeting;
	INSERT INTO activity_participant (activity_id, address, user_id, role)
	  SELECT m.id, 'rep@mine.example', s.rep, 'attendee' FROM plan_meeting m, plan_seed s;
	INSERT INTO activity_link (activity_id, entity_type, contact_id) SELECT id, 'contact', contact FROM plan_meeting;
	INSERT INTO activity_link (activity_id, entity_type, deal_id) SELECT id, 'deal', deal FROM plan_meeting`); err != nil {
		t.Fatalf("seeding the meetings: %v", err)
	}
}
