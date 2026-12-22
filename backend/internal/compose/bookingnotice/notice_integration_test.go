// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package bookingnotice_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/bookingnotice"
	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ownContactsRole reads contacts the seat owns, so a colleague is refused a
// guest kept private to its owner.
const ownContactsRole = `{"objects":{"contact":{"read":true}},"row_scope":"own"}`

type sentNotice struct {
	id      ids.UUID
	subject string
	target  *ids.UUID
}

func TestATeamColleagueWhoMayNotOpenTheGuestHearsOfTheMeetingOnly(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	e.WsExec(t, `INSERT INTO role (key, name, permissions) VALUES ('own_contacts', 'Own contacts', $1::jsonb)`, ownContactsRole)
	e.WsExec(t, `INSERT INTO role_assignment (role_id, user_id) SELECT id, unnest($1::uuid[]) FROM role WHERE key = 'own_contacts'`,
		[]ids.UUID{e.Rep1, e.Rep3})
	guest := e.SeedContact(t, "Ada Lovelace", &e.Rep1)
	e.MakeCapturePrivate(t, "contact", guest, e.Rep1)

	var mailed []ids.UUID
	notice := bookingnotice.Notice{StageMail: func(_ context.Context, _ pgx.Tx, written ids.UUID) error {
		mailed = append(mailed, written)
		return nil
	}}
	ctx := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:booking-page",
	}), ids.NewV7())
	change := activities.GuestBookingChange{
		Meeting: ids.NewV7(), Change: activities.GuestBooked, Version: 1,
		Host: ids.From[ids.UserKind](e.Rep1), Team: []ids.UUID{e.Rep3},
		Start: clocktest.Now(t).Add(48 * time.Hour), Subject: "Ada Lovelace / Intro call",
		Guest: connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeContact, ID: guest, Name: "Ada Lovelace"},
	}
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error { return notice.GuestBookingTx(ctx, tx, change) }); err != nil {
		t.Fatalf("telling the host and the team: %v", err)
	}

	host, colleague := readNotice(t, e.Rep1), readNotice(t, e.Rep3)
	if host.subject != "Ada Lovelace booked “Ada Lovelace / Intro call” with you" || host.target == nil || *host.target != guest {
		t.Errorf("the host's notice is %q opening %v, want the guest named and linked", host.subject, host.target)
	}
	if colleague.subject != "A guest booked a meeting with you" || colleague.target != nil {
		t.Errorf("the colleague's notice is %q opening %v, want neither guest nor meeting title", colleague.subject, colleague.target)
	}
	if len(mailed) != 1 || mailed[0] != host.id {
		t.Errorf("mail staged for %v, want the host's notice only", mailed)
	}
}

func TestTheMailWaitsForAGuestItsReaderMayStillOpen(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	guest := e.SeedContact(t, "Ada Lovelace", &e.Rep1)
	e.MakeCapturePrivate(t, "contact", guest, e.Rep1)
	own := principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"contact": {Read: true}, "lead": {Read: true}},
		RowScope: principal.RowScopeOwn,
	}
	host, colleague := e.As(e.Rep1, nil, own), e.As(e.Rep3, nil, own)
	about := notices.Target{Type: "contact", ID: guest}

	mayMail := func(ctx context.Context, about notices.Target) bool {
		t.Helper()
		readable, err := bookingnotice.GuestReadable(ctx, e.DB(), about)
		if err != nil {
			t.Fatalf("reading the guest: %v", err)
		}
		return readable
	}
	if !mayMail(host, about) {
		t.Error("the host may not be mailed about their own guest")
	}
	if mayMail(colleague, about) {
		t.Error("a colleague refused the guest would be mailed their name")
	}
	if mayMail(host, notices.Target{Type: "lead", ID: ids.NewV7()}) {
		t.Error("a lead that does not exist would be mailed about")
	}
	if mayMail(host, notices.Target{}) {
		t.Error("a notice that names no guest would be mailed on its own")
	}
	owner := e.As(e.Rep1, nil, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"contact": {Read: true, Update: true, Delete: true}},
		RowScope: principal.RowScopeOwn,
	})
	if _, err := e.Contacts.ArchiveContact(owner, ids.From[ids.ContactKind](guest), nil); err != nil {
		t.Fatalf("archiving the guest: %v", err)
	}
	if mayMail(host, about) {
		t.Error("an archived guest would still be mailed about")
	}
}

func readNotice(t *testing.T, recipient ids.UUID) sentNotice {
	t.Helper()
	var got sentNotice
	if err := testworkspace.OwnerConn(t).QueryRow(context.Background(),
		`SELECT id, subject, target_id FROM notice WHERE recipient_user_id = $1 AND kind = 'booking_made'`, recipient).
		Scan(&got.id, &got.subject, &got.target); err != nil {
		t.Fatalf("reading the notice for %s: %v", recipient, err)
	}
	return got
}
