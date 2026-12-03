// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package meetingbrief

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ownerDSN is the owner database of the integration lane. An unset value would
// let pgx fall back to a local default and set up whatever database that is.
func ownerDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("MARGINCE_TEST_DSN")
	if dsn == "" {
		t.Fatal("MARGINCE_TEST_DSN not set: run `make db-up` (integration tests fail loudly, they never skip)")
	}
	return dsn
}

// The buyer's side is the room plus the colleagues at the deal's company, else
// at the lead attendee's. Only
// current colleagues the reader may see count, however many the company has.
func TestTheBuyersSideIsTheRoomAndItsColleagues(t *testing.T) {
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, ownerDSN(t))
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
	newgen, elsewhere := ids.NewV7(), ids.NewV7()
	reader, other := ids.NewV7(), ids.NewV7()
	daniel, nabil, advisor, advisorsCoworker, former, hidden := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}
	exec(`INSERT INTO app_user (id, email, display_name) VALUES ($1, $3, 'Reader'), ($2, $4, 'Other')`,
		reader, other, "reader-"+reader.String()+"@brief.test", "other-"+other.String()+"@brief.test")
	exec(`INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'newgen AG', 'manual', 'human:seed'), ($2, 'Elsewhere GmbH', 'manual', 'human:seed')`, newgen, elsewhere)
	for _, contact := range []ids.UUID{daniel, nabil, advisor, advisorsCoworker, former} {
		exec(`INSERT INTO contact (id, full_name, owner_id, source, captured_by) VALUES ($1, 'Someone', $2, 'manual', 'human:seed')`, contact, reader)
	}
	exec(`INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by) VALUES ($1, 'Private', $2, 'owner', 'manual', 'human:seed')`, hidden, other)
	job := func(contact, company ids.UUID, ended bool) {
		t.Helper()
		end := "NULL"
		if ended {
			end = "now() - interval '30 days'"
		}
		exec(`INSERT INTO relationship (id, kind, contact_id, company_id, ended_at, source, captured_by)
			VALUES ($1, 'employment', $2, $3, `+end+`, 'manual', 'human:seed')`, ids.NewV7(), contact, company)
	}
	job(daniel, newgen, false)
	job(nabil, newgen, false)
	job(former, newgen, true)
	job(hidden, newgen, false)
	job(advisor, elsewhere, false)
	job(advisorsCoworker, elsewhere, false)
	// More colleagues than the company history reads, all sorting before Nabil.
	for range companyColleagueCap {
		early := ids.NewV7()
		exec(`INSERT INTO contact (id, full_name, owner_id, source, captured_by) VALUES ($1, 'Aaron', $2, 'manual', 'human:seed')`, early, reader)
		job(early, newgen, false)
	}

	// Daniel leads; an advisor from another company sits in the same room.
	room := meeting{
		Room:      []ids.UUID{daniel, advisor},
		Attendees: []attendeeRow{{ContactID: daniel}, {ContactID: advisor}},
	}
	as := func(scope principal.RowScope) context.Context {
		return principal.WithActor(ctx, principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:" + reader.String(), UserID: reader,
			Permissions: principal.Permissions{RowScope: scope, Objects: map[string]principal.ObjectGrant{
				"contact": {Read: true}, "company": {Read: true}, "relationship": {Read: true},
			}},
		})
	}
	s := &Service{}
	got, err := s.buyerSide(as(principal.RowScopeAll), tx, room)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		contact ids.UUID
		want    bool
	}{
		"the lead attendee":          {daniel, true},
		"the lead's colleague":       {nabil, true},
		"an attendee from elsewhere": {advisor, true},
		"the advisor's coworker":     {advisorsCoworker, false},
		"someone who has left":       {former, false},
	} {
		if got[c.contact] != c.want {
			t.Errorf("%s speaks for the buyer = %v, want %v", name, got[c.contact], c.want)
		}
	}
	// The deal names the buyer's company, so the advisor's coworkers stay out
	// even when the advisor leads the room.
	onDeal := meeting{
		Room:      []ids.UUID{advisor, daniel},
		Attendees: []attendeeRow{{ContactID: advisor}, {ContactID: daniel}},
		Deal:      &dealRow{CompanyID: &newgen},
	}
	dealSide, err := s.buyerSide(as(principal.RowScopeAll), tx, onDeal)
	if err != nil {
		t.Fatal(err)
	}
	if !dealSide[nabil] || dealSide[advisorsCoworker] {
		t.Errorf("with the deal at newgen, Nabil speaks = %v and the advisor's coworker = %v; want true and false",
			dealSide[nabil], dealSide[advisorsCoworker])
	}
	own, err := s.buyerSide(as(principal.RowScopeOwn), tx, room)
	if err != nil {
		t.Fatal(err)
	}
	if own[hidden] {
		t.Error("a colleague the reader may not see was taken as the buyer's side")
	}
}
