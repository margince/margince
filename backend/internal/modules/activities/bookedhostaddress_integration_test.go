// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// echoOf answers the meeting a calendar event with this id resolves to when
// the seat acting as ctx syncs it.
func (f *invitationFixture) echoOf(t *testing.T, ctx context.Context, event string) (ids.ActivityID, bool) {
	t.Helper()
	var meeting ids.ActivityID
	var found bool
	if err := f.store.tx(ctx, func(tx pgx.Tx) error {
		var err error
		meeting, found, err = ResolveCalendarInvitation(ctx, tx, "gcal", event, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return meeting, found
}

// organizerAddress is the address and folded domain on the meeting's organizer row.
func (f *invitationFixture) organizerAddress(t *testing.T, meeting ids.UUID) (address, domain *string) {
	t.Helper()
	if err := f.env.owner.QueryRow(f.ctx, `SELECT address, address_domain_folded FROM activity_participant
		WHERE activity_id = $1 AND role = 'organizer'`, meeting).Scan(&address, &domain); err != nil {
		t.Fatal(err)
	}
	return address, domain
}

// The host's calendar brings back the event a booking delivered, and its sync
// lands on the booked meeting. The same event synced by another seat's
// calendar does not.
func TestOnlyTheHostsCalendarReachesAMeetingBookedWithThem(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)
	if err := f.store.DeliverInvitations(f.ctx); err != nil {
		t.Fatal(err)
	}
	var event string
	if err := f.env.owner.QueryRow(f.ctx, `SELECT receipt->>'event_id' FROM meeting_invitation WHERE activity_id = $1`, meeting).Scan(&event); err != nil {
		t.Fatalf("reading the delivered event: %v", err)
	}

	if got, found := f.echoOf(t, f.ctx, event); !found || got.UUID != meeting {
		t.Errorf("the host's calendar resolves the delivered event to %v (found %v), want the booked meeting", got, found)
	}
	colleague := principal.WithActor(f.ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + f.env.other.String(), UserID: f.env.other,
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"activity": {Read: true}}},
	})
	if _, found := f.echoOf(t, colleague, event); found {
		t.Error("another seat's calendar reaches a meeting booked with a different host")
	}
}

// An arrival with no human behind it matches no captured_by stamp, not even
// another stamp that names nobody.
func TestAnArrivalWithNoHumanBindsToNothing(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)
	var bindable bool
	if err := f.store.tx(f.systemCtx(), func(tx pgx.Tx) error {
		var err error
		bindable, err = BindableTo(f.systemCtx(), tx, ids.From[ids.ActivityKind](meeting))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if bindable {
		t.Error("a system arrival binds to the meeting the booking page filed as the system")
	}
}

// A booking writes its host as organizer under the host's sign-in address, so
// the organizer stands on the host's domain.
func TestABookedMeetingsOrganizerCarriesTheHostsAddress(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)

	address, domain := f.organizerAddress(t, meeting)
	want := "rep-" + f.env.rep.String() + "@send.test"
	if address == nil || *address != want || domain == nil || *domain != "send.test" {
		t.Errorf("organizer row holds address %v and domain %v, want %s on send.test", address, domain, want)
	}
}

// A meeting booked before the booking wrote the host's address gets it from the
// data task, once. A replay inspects nothing.
func TestTheDataTaskAddressesAnOrganizerBookedWithoutOne(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)
	if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity_participant SET address = NULL, address_domain_folded = NULL
		WHERE activity_id = $1 AND role = 'organizer'`, meeting); err != nil {
		t.Fatalf("restoring the row an older booking wrote: %v", err)
	}

	address := func() (inspected, changed int) {
		t.Helper()
		if err := f.store.tx(f.systemCtx(), func(tx pgx.Tx) error {
			rows, n, err := AddressBookedOrganizersTx(f.systemCtx(), tx, ids.Nil, 10)
			inspected, changed = len(rows), n
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return inspected, changed
	}
	if inspected, changed := address(); inspected != 1 || changed != 1 {
		t.Fatalf("the first pass inspected %d rows and changed %d, want 1 and 1", inspected, changed)
	}
	if got, domain := f.organizerAddress(t, meeting); got == nil || *got != "rep-"+f.env.rep.String()+"@send.test" || domain == nil || *domain != "send.test" {
		t.Errorf("organizer row holds address %v and domain %v after the task, want the host's on send.test", got, domain)
	}
	if inspected, changed := address(); inspected != 0 || changed != 0 {
		t.Errorf("a replay inspected %d rows and changed %d, want none", inspected, changed)
	}
}
