// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package auth

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// A fresh database has no statistics until autovacuum reaches it, and Home
// reads the inquiry clauses for every lead it lists.
func TestALeadsInquiryClausesReadOnlyItsOwnMessagesWhenActivityLooksEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tx := linkPlanTx(t)
	leads := seedInquiringLeads(ctx, t, tx)

	// Each candidate is read by its key, so only the clauses' own steps can exceed the bound.
	statement := fmt.Sprintf(`SELECT inquiry.arrived, inquiry.unplanned FROM unnest($1::uuid[]) AS candidate(id)
	 CROSS JOIN LATERAL (SELECT %s AS arrived, %s AS unplanned FROM lead WHERE lead.id = candidate.id AND %s OFFSET 0) inquiry`,
		LeadArrivedAtSQL("lead"), UnplannedWebsiteInquiryClause("lead"), LiveLeadInquiryClause("lead"))
	plan := explainLinkPlan(ctx, t, tx, statement, []any{leads})
	if plan.ActualRows != linkPlanCandidates {
		t.Fatalf("%.0f leads wrote in, want all %d", plan.ActualRows, linkPlanCandidates)
	}
	assertLinkStepsPerCandidate(t, plan, linkPlanCandidates, "activity_link", "incoming")
}

// seedInquiringLeads writes leads that each sent one website form, and ten times
// as many forms from leads outside the read. The activity table then looks empty
// and unanalyzed to the planner, as it does in a fresh database.
func seedInquiringLeads(ctx context.Context, t *testing.T, tx pgx.Tx) []ids.UUID {
	t.Helper()
	seed := []struct {
		sql  string
		args []any
	}{
		{`SET LOCAL session_replication_role = replica; SET LOCAL jit = off`, nil},
		{`CREATE TEMP TABLE inquiring_lead ON COMMIT DROP AS SELECT gen_random_uuid() id, gen_random_uuid() post, g
		   FROM generate_series(1, $1::int + $2::int) g`, []any{linkPlanCandidates, linkPlanOtherNotes}},
		{`INSERT INTO lead (id, full_name, email, status, source, captured_by)
		   SELECT id, 'Lead '||g, 'lead-'||g||'@inquiry.test', 'new', 'webform', 'human:seed' FROM inquiring_lead`, nil},
		{`INSERT INTO activity (id, kind, subject, occurred_at, source, source_system, source_id, captured_by)
		   SELECT post, 'note', 'Form '||g, now(), 'manual', $1::text, post::text, 'human:seed' FROM inquiring_lead`, []any{provenance.WebFormSource}},
		{`INSERT INTO activity_link (activity_id, entity_type, lead_id) SELECT post, 'lead', id FROM inquiring_lead`, nil},
		{`SET LOCAL session_replication_role = origin`, nil},
		{`DELETE FROM pg_statistic WHERE starelid IN ('activity'::regclass, 'activity_link'::regclass, 'lead'::regclass)`, nil},
		{`UPDATE pg_class SET reltuples = -1, relpages = 0
		   WHERE oid IN ('activity'::regclass, 'activity_link'::regclass, 'lead'::regclass)
		      OR oid IN (SELECT indexrelid FROM pg_index WHERE indrelid IN ('activity'::regclass, 'activity_link'::regclass, 'lead'::regclass))`, nil},
	}
	for _, step := range seed {
		if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatalf("seeding the leads (%s): %v", step.sql, err)
		}
	}
	rows, err := tx.Query(ctx, `SELECT id FROM inquiring_lead WHERE g <= $1 ORDER BY g`, linkPlanCandidates)
	if err != nil {
		t.Fatal(err)
	}
	leads, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		t.Fatalf("reading the seeded leads: %v", err)
	}
	return leads
}
