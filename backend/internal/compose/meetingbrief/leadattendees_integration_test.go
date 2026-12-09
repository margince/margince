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

// A lead is in the room only for a reader who may read leads. The meeting
// itself stays readable to one who may not, with nobody named in it. A held
// meeting with the lead before is the room's prior meeting.
func TestALeadInTheRoomNeedsTheLeadGrant(t *testing.T) {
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
	lead, meetingID, earlier := ids.NewV7(), ids.NewV7(), ids.NewV7()
	for _, seed := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO lead (id, full_name, title, company_name, status, source, captured_by)
			VALUES ($1, 'Lena Lead', 'Head of Operations', 'Lumen Labs', 'new', 'manual', 'human:seed')`, []any{lead}},
		{`INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
			VALUES ($1, 'meeting', 'First meeting', $2, 'manual', 'human:seed')`, []any{meetingID, now.Add(24 * time.Hour)}},
		{`INSERT INTO activity (id, kind, subject, occurred_at, meeting_status, source, captured_by)
			VALUES ($1, 'meeting', 'Discovery', $2, 'held', 'manual', 'human:seed')`, []any{earlier, now.Add(-72 * time.Hour)}},
		{`INSERT INTO activity_link (activity_id, entity_type, lead_id) VALUES ($1, 'lead', $3), ($2, 'lead', $3)`, []any{meetingID, earlier, lead}},
	} {
		if _, err := tx.Exec(ctx, seed.sql, seed.args...); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}

	as := func(leadGrant bool) context.Context {
		objects := map[string]principal.ObjectGrant{"activity": {Read: true}, "contact": {Read: true}}
		if leadGrant {
			objects["lead"] = principal.ObjectGrant{Read: true}
		}
		return principal.WithActor(ctx, principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:test", UserID: ids.NewV7(),
			Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: objects},
		})
	}
	read := func(leadGrant bool) meeting {
		t.Helper()
		got, err := (&Service{}).readMeeting(as(leadGrant), tx, meetingID, nil, now, "en")
		if err != nil {
			t.Fatalf("readMeeting(lead grant %v): %v", leadGrant, err)
		}
		return got
	}

	granted := read(true)
	if len(granted.Attendees) != 1 || granted.Attendees[0].LeadID != lead {
		t.Fatalf("with the lead grant the room is %+v, want the lead alone", granted.Attendees)
	}
	if got := granted.Attendees[0]; got.FullName != "Lena Lead" || got.Title != "Head of Operations" || got.Employer != "Lumen Labs" {
		t.Errorf("the lead reads as %+v, want name, title and company from the lead record", got)
	}
	if len(granted.Room) != 0 || len(granted.Leads) != 1 {
		t.Errorf("Room %v and Leads %v: a lead belongs in Leads, never among the contact ids", granted.Room, granted.Leads)
	}
	granted.Opens = granted.StartsAt
	prior, err := (&Service{}).readPriorMeetings(as(true), tx, granted, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(prior) != 1 || prior[0].ID != earlier {
		t.Errorf("prior meetings %+v, want the held meeting with the lead", prior)
	}
	if refused := read(false); len(refused.Attendees) != 0 || len(refused.Leads) != 0 {
		t.Errorf("without the lead grant the room names %+v", refused.Attendees)
	}
}
