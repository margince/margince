// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package auth

// Plans of the activity gates while link statistics look empty, as an analyze
// right after a reset leaves them. Each link test must read only the activity's
// own links, never every link on record.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// Every seeded note links one contact and one deal. The other notes' links
// outnumber linkPlanStepsPerCandidate a candidate, so a step that runs or
// reads once per link fails the bound.
const (
	linkPlanCandidates        = 200
	linkPlanOtherNotes        = 2000
	linkPlanStepsPerCandidate = 8
)

// linkPlanNode is the part of an EXPLAIN (ANALYZE, FORMAT JSON) node these tests read.
type linkPlanNode struct {
	NodeType        string         `json:"Node Type"`              //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	RelationName    string         `json:"Relation Name"`          //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	Alias           string         `json:"Alias"`                  //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	ActualRows      float64        `json:"Actual Rows"`            //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	ActualLoops     float64        `json:"Actual Loops"`           //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	RemovedByFilter float64        `json:"Rows Removed by Filter"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	Plans           []linkPlanNode `json:"Plans"`                  //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
}

func (n linkPlanNode) walk(visit func(linkPlanNode)) {
	visit(n)
	for _, child := range n.Plans {
		child.walk(visit)
	}
}

func TestTheActivityWriteScopeTestsOnlyEachActivitysOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tx := linkPlanTx(t)
	seed := seedLinkedNotes(ctx, t, tx)
	p := linkPlanRep(seed.rep)

	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	subset := activityWritableSubsetSQL(p, seed.candidates, arg)
	plan := explainLinkPlan(ctx, t, tx, subset, args)
	if plan.ActualRows != linkPlanCandidates/2 {
		t.Fatalf("the scope admitted %.0f activities, want the %d linked to the caller's contacts", plan.ActualRows, linkPlanCandidates/2)
	}
	assertLinkStepsPerCandidate(t, plan, linkPlanCandidates, "contact", "wp")

	args = nil
	single := activityWritableSQL(p, seed.colleagues, arg)
	assertLinkStepsPerCandidate(t, explainLinkPlan(ctx, t, tx, single, args), 1, "contact", "wp")
}

// The seeded notes are chat recaps, so the read gate reads each one's deal links.
func TestTheActivityReadGateTestsOnlyEachActivitysOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tx := linkPlanTx(t)
	seed := seedLinkedNotes(ctx, t, tx)
	reader := principal.WithActor(ctx, linkPlanRep(seed.rep))

	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsPos := arg(seed.candidates)
	content, err := ActivityContentClause(reader, "a", arg)
	if err != nil {
		t.Fatal(err)
	}
	statement := fmt.Sprintf(`SELECT a.id FROM activity a WHERE a.id = ANY($%d) AND %s`, idsPos, content)
	assertLinkStepsPerCandidate(t, explainLinkPlan(ctx, t, tx, statement, args), linkPlanCandidates, "activity_link", "chat_link")
}

func TestWhatTheCallerWorksOnTestsOnlyEachActivitysOwnLinksWhenLinksLookEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tx := linkPlanTx(t)
	seed := seedLinkedNotes(ctx, t, tx)
	reader := principal.WithActor(ctx, linkPlanRep(seed.rep))

	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsPos := arg(seed.candidates)
	worksOn, err := ActivityWorksOnClause(reader, "a", arg)
	if err != nil {
		t.Fatal(err)
	}
	statement := fmt.Sprintf(`SELECT a.id FROM activity a WHERE a.id = ANY($%d) AND %s`, idsPos, worksOn)
	plan := explainLinkPlan(ctx, t, tx, statement, args)
	if plan.ActualRows != linkPlanCandidates/2 {
		t.Fatalf("the clause answered %.0f activities, want the %d linked to the caller's contacts", plan.ActualRows, linkPlanCandidates/2)
	}
	assertLinkStepsPerCandidate(t, plan, linkPlanCandidates, "activity_link", "worked")
}

// linkedNotes names the seeded caller, the candidates and one candidate the
// caller may not change.
type linkedNotes struct {
	rep        ids.UUID
	candidates []ids.UUID
	colleagues ids.UUID
}

// linkPlanRep is a full seat at own scope that may change every linked record type.
func linkPlanRep(rep ids.UUID) principal.Principal {
	change := principal.ObjectGrant{Read: true, Update: true}
	return principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + rep.String(), UserID: rep, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RowScope: principal.RowScopeOwn,
			Objects: map[string]principal.ObjectGrant{
				"activity": change, "contact": change, "company": change, "deal": change, "lead": change, "project": change,
			},
		},
	}
}

// linkPlanTx opens a transaction on the test database that is rolled back
// when the test ends, statistics included.
func linkPlanTx(t *testing.T) pgx.Tx {
	t.Helper()
	db := testdb.New(t)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, db.OwnerDSN)
	if err != nil {
		t.Fatalf("connecting to the test database: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(ctx); err != nil {
			t.Errorf("closing the test connection: %v", err)
		}
	})
	if err := testdb.CapStatements(ctx, conn); err != nil {
		t.Fatalf("capping the test connection's statements: %v", err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("opening the test transaction: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back the seeded notes: %v", err)
		}
	})
	return tx
}

// seedLinkedNotes logs chat recaps nobody on the seat wrote. Each is linked to a
// contact and to a colleague's deal. It then leaves the links looking empty to
// the planner. Every other candidate's contact is the caller's. The gates derive
// nothing from what the triggers stamp, so the seed skips them.
func seedLinkedNotes(ctx context.Context, t *testing.T, tx pgx.Tx) linkedNotes {
	t.Helper()
	seed := linkedNotes{rep: ids.NewV7()}
	colleague := ids.NewV7()
	if _, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name)
	  VALUES ($1, 'rep-'||$1::uuid::text||'@scope.test', 'Rep'), ($2, 'colleague-'||$2::uuid::text||'@scope.test', 'Colleague')`,
		seed.rep, colleague); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE linked_note ON COMMIT DROP AS
	  SELECT gen_random_uuid() id, gen_random_uuid() contact, gen_random_uuid() deal, g, $2::uuid colleague, $5::text source,
	         CASE WHEN g <= $3::int AND g % 2 = 0 THEN $1::uuid ELSE $2::uuid END owner
	    FROM generate_series(1, $3::int + $4::int) g`,
		seed.rep, colleague, linkPlanCandidates, linkPlanOtherNotes, provenance.ChatSummarySource); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica;
	INSERT INTO contact (id, full_name, source, captured_by, owner_id)
	  SELECT contact, 'Contact '||g, 'manual', 'human:seed', owner FROM linked_note;
	INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
	  SELECT deal, 'Deal '||g, 'open', colleague, deal, deal, 'manual', 'human:seed' FROM linked_note;
	INSERT INTO activity (id, kind, subject, occurred_at, source, source_system, captured_by)
	  SELECT id, 'note', 'Recap '||g, now(), 'manual', source, 'human:seed' FROM linked_note;
	INSERT INTO activity_link (activity_id, entity_type, contact_id) SELECT id, 'contact', contact FROM linked_note;
	INSERT INTO activity_link (activity_id, entity_type, deal_id) SELECT id, 'deal', deal FROM linked_note;
	SET LOCAL session_replication_role = origin`); err != nil {
		t.Fatalf("seeding the notes: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT array_agg(id ORDER BY g) FILTER (WHERE g <= $1),
	         (array_agg(id ORDER BY g) FILTER (WHERE g = 1))[1] FROM linked_note`,
		linkPlanCandidates).Scan(&seed.candidates, &seed.colleagues); err != nil {
		t.Fatal(err)
	}
	spreadLinkPages(ctx, t, tx)
	if _, err := tx.Exec(ctx, `SET LOCAL jit = off; ANALYZE contact, deal, activity, activity_link, activity_participant;
	UPDATE pg_class SET reltuples = 0, relpages = greatest(1, pg_relation_size(oid) / current_setting('block_size')::int)
	 WHERE relnamespace = 'public'::regnamespace AND relname IN ('contact', 'activity_link', 'activity_participant')`); err != nil {
		t.Fatalf("leaving the links looking empty: %v", err)
	}
	return seed
}

// linkSpreadPages are the pages a working installation's tables span. A table
// of a few pages, planned as empty, makes a walk of every row look as cheap as
// a lookup by key.
var linkSpreadPages = map[string]int{"contact": 800, "activity_link": 500}

// spreadLinkPages grows each table to its linkSpreadPages with rows it rolls
// back, so the plan does not depend on what earlier tests left behind.
func spreadLinkPages(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	spread := map[string]string{
		"contact": `INSERT INTO contact (id, full_name, source, captured_by)
		  SELECT gen_random_uuid(), 'Spread', 'manual', 'human:seed' FROM generate_series(1, 5000)`,
		"activity_link": `INSERT INTO activity_link (activity_id, entity_type, contact_id)
		  SELECT gen_random_uuid(), 'contact', gen_random_uuid() FROM generate_series(1, 5000)`,
	}
	for table, pages := range linkSpreadPages {
		for tablePages(ctx, t, tx, table) < pages {
			if _, err := tx.Exec(ctx, "SAVEPOINT link_spread; SET LOCAL session_replication_role = replica;\n"+spread[table]); err != nil {
				t.Fatalf("spreading %s: %v", table, err)
			}
			if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT link_spread"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func tablePages(ctx context.Context, t *testing.T, tx pgx.Tx, table string) int {
	t.Helper()
	var pages int
	if err := tx.QueryRow(ctx, `SELECT pg_relation_size($1::regclass) / current_setting('block_size')::int`, table).Scan(&pages); err != nil {
		t.Fatal(err)
	}
	return pages
}

func explainLinkPlan(ctx context.Context, t *testing.T, tx pgx.Tx, statement string, args []any) linkPlanNode {
	t.Helper()
	var raw string
	if err := tx.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+statement, args...).Scan(&raw); err != nil {
		t.Fatalf("explaining the gate: %v", err)
	}
	var plans []struct {
		Plan linkPlanNode `json:"Plan"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	}
	if err := json.Unmarshal([]byte(raw), &plans); err != nil || len(plans) != 1 {
		t.Fatalf("reading the plan (%v): %s", err, raw)
	}
	return plans[0].Plan
}

// assertLinkStepsPerCandidate holds every step to a few runs and a few rows
// read per candidate. The gate's link test reads relation as alias, so a plan
// that never runs the test fails.
func assertLinkStepsPerCandidate(t *testing.T, plan linkPlanNode, candidates int, relation, alias string) {
	t.Helper()
	bound := float64(linkPlanStepsPerCandidate * candidates)
	probed := 0.0
	plan.walk(func(n linkPlanNode) {
		if n.ActualLoops > bound {
			t.Errorf("%s %s %s ran %.0f times for %d candidates, more than %d a candidate",
				n.NodeType, n.RelationName, n.Alias, n.ActualLoops, candidates, linkPlanStepsPerCandidate)
		}
		if read := (n.ActualRows + n.RemovedByFilter) * n.ActualLoops; n.RelationName != "" && read > bound {
			t.Errorf("%s %s %s read %.0f rows for %d candidates, more than %d a candidate",
				n.NodeType, n.RelationName, n.Alias, read, candidates, linkPlanStepsPerCandidate)
		}
		if n.RelationName == relation && n.Alias == alias {
			probed += n.ActualLoops
		}
	})
	if probed == 0 {
		t.Fatalf("the plan never reads %s as %s, so this test checks nothing", relation, alias)
	}
}
