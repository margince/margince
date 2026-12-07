// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package meetingbrief

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Who works at the deal's company is an edge. A caller refused the edge learns
// it neither from the employment flag nor from the lead order. The advisor
// sorts first by name, so the buyer leads only through the edge.
func TestTheLeadOrderNeedsTheEdgeGrant(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, testdb.New(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing the owner connection: %v", err)
		}
	})
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back: %v", err)
		}
	}()
	now := clocktest.Now(t)
	company, advisor, buyer, meetingID := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}
	exec(`INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'Zenith Logistics', 'manual', 'human:seed')`, company)
	exec(`INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Aaron Advisor', 'manual', 'human:seed'), ($2, 'Zoe Buyer', 'manual', 'human:seed')`, advisor, buyer)
	exec(`INSERT INTO relationship (id, kind, contact_id, company_id, source, captured_by)
		VALUES ($1, 'employment', $2, $3, 'manual', 'human:seed')`, ids.NewV7(), buyer, company)
	exec(`INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Intro call', $2, 'manual', 'human:seed')`, meetingID, now.Add(24*time.Hour))
	exec(`WITH p AS (INSERT INTO pipeline (name) VALUES ('Lead order') RETURNING id),
		s AS (INSERT INTO stage (pipeline_id, name, position, semantic, win_probability)
		      SELECT id, 'Open', 1, 'open', 10 FROM p RETURNING id, pipeline_id),
		d AS (INSERT INTO deal (pipeline_id, stage_id, company_id, name, source, captured_by)
		      SELECT s.pipeline_id, s.id, $1, 'Zenith rollout', 'manual', 'human:seed' FROM s RETURNING id)
		INSERT INTO activity_link (activity_id, entity_type, deal_id)
		SELECT $2, 'deal', d.id FROM d`, company, meetingID)
	exec(`INSERT INTO activity_participant (activity_id, role, contact_id) VALUES ($1, 'attendee', $2), ($1, 'attendee', $3)`,
		meetingID, advisor, buyer)

	as := func(edge bool) context.Context {
		objects := map[string]principal.ObjectGrant{
			"activity": {Read: true}, "contact": {Read: true}, "company": {Read: true}, "deal": {Read: true},
		}
		if edge {
			objects["relationship"] = principal.ObjectGrant{Read: true}
		}
		return principal.WithActor(ctx, principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:test", UserID: ids.NewV7(),
			Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: objects},
		})
	}
	s := &Service{}
	read := func(edge bool) meeting {
		t.Helper()
		got, err := s.readMeeting(as(edge), tx, meetingID, nil, now, "en")
		if err != nil {
			t.Fatalf("readMeeting(edge grant %v): %v", edge, err)
		}
		if len(got.Attendees) != 2 {
			t.Fatalf("readMeeting(edge grant %v) lists %d attendees, want both", edge, len(got.Attendees))
		}
		return got
	}

	withEdge := read(true)
	if withEdge.Attendees[0].ContactID != buyer || !withEdge.Attendees[0].AtDealCompany {
		t.Errorf("with the edge grant the lead is %v (at the deal's company: %v), want the buyer who works there",
			withEdge.Attendees[0].ContactID, withEdge.Attendees[0].AtDealCompany)
	}
	refused := read(false)
	if refused.Attendees[0].ContactID != advisor {
		t.Errorf("without the edge grant the lead is %v, want the advisor first by name: "+
			"the order must not show who works at the deal's company", refused.Attendees[0].ContactID)
	}
	for _, attendee := range refused.Attendees {
		if attendee.AtDealCompany {
			t.Errorf("without the edge grant %v is flagged as working at the deal's company", attendee.ContactID)
		}
	}
}
