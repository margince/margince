// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type entryAttendees struct{ linked, participating, colleagues []ids.UUID }

func (e *sendEnv) seedColleague(t *testing.T) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Colleague')`, id, "colleague-"+id.String()+"@send.test")
	return id
}

func userIDs(list ...ids.UUID) *[]ids.UserID {
	out := make([]ids.UserID, 0, len(list))
	for _, id := range list {
		out = append(out, ids.From[ids.UserKind](id))
	}
	return &out
}

func contactIDs(list ...ids.UUID) *[]ids.UUID {
	out := slices.Clone(list)
	if out == nil {
		out = []ids.UUID{}
	}
	return &out
}

func (e *sendEnv) logEntry(t *testing.T, kind string, deal ids.UUID, contacts []ids.UUID, colleagues ...ids.UUID) ids.ActivityID {
	t.Helper()
	return e.logEntryAs(e.asDealOwner(), t, kind, deal, contacts, colleagues...)
}

func (e *sendEnv) logEntryAs(ctx context.Context, t *testing.T, kind string, deal ids.UUID, contacts []ids.UUID, colleagues ...ids.UUID) ids.ActivityID {
	t.Helper()
	return e.logDirected(ctx, t, kind, nil, deal, contacts, colleagues...)
}

func (e *sendEnv) logDirected(ctx context.Context, t *testing.T, kind string, direction *string, deal ids.UUID, contacts []ids.UUID, colleagues ...ids.UUID) ids.ActivityID {
	t.Helper()
	subject := "Attendees " + kind
	in, err := LogActivityInputFrom(activitiesapi.CreateActivityRequest{Kind: activitiesapi.CreateActivityRequestKind(kind), Subject: &subject, Source: "manual"})
	if err != nil {
		t.Fatalf("LogActivityInputFrom: %v", err)
	}
	in.Direction = direction
	in.Links = []ActivityLinkInput{{EntityType: "deal", EntityID: deal}}
	for _, contact := range contacts {
		in.Links = append(in.Links, ActivityLinkInput{EntityType: "contact", EntityID: contact})
	}
	in.LinksFromRequest = true
	in.AttendeeUserIDs = *userIDs(colleagues...)
	logged, _, err := e.store(nil).LogActivity(ctx, in)
	if err != nil {
		t.Fatalf("logging the %s: %v", kind, err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(logged.Id))
}

func (e *sendEnv) attendeesOf(t *testing.T, id ids.ActivityID) entryAttendees {
	t.Helper()
	read := func(sql string) []ids.UUID {
		rows, err := e.owner.Query(context.Background(), sql, id)
		if err != nil {
			t.Fatal(err)
		}
		list, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		if err != nil {
			t.Fatal(err)
		}
		return sortedUnique(list)
	}
	return entryAttendees{
		linked:        read(`SELECT contact_id FROM activity_link WHERE activity_id = $1 AND entity_type = 'contact'`),
		participating: read(`SELECT contact_id FROM activity_participant WHERE activity_id = $1 AND contact_id IS NOT NULL`),
		colleagues:    read(`SELECT user_id FROM activity_participant WHERE activity_id = $1 AND user_id IS NOT NULL`),
	}
}

func (e *sendEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *sendEnv) auditedUpdates(t *testing.T, id ids.ActivityID) int {
	return e.count(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'activity' AND entity_id = $1 AND action = 'update'`, id)
}

func (e *sendEnv) attendeeEvents(t *testing.T, id ids.ActivityID) int {
	return e.count(t, `SELECT count(*) FROM event_outbox WHERE envelope->>'type' = 'activity.updated'
		AND envelope->'entity'->>'id' = $1 AND envelope->'payload'->'changed_fields' ? 'participants_changed'`, id.String())
}

func sameIDs(got []ids.UUID, want ...ids.UUID) bool {
	return slices.Equal(got, sortedUnique(want))
}

// A meeting and a call logged by hand take and lose contacts and colleagues.
// Both halves of a contact move together, the logger stays, and the write
// leaves a version, one audit row and one event.
func TestWhoTookPartInALoggedEntryCanBeChanged(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	for _, kind := range []string{"call", "meeting"} {
		t.Run(kind, func(t *testing.T) {
			deal := e.ownedDeal(t, "Deal "+kind)
			a := e.seedColleagueContact(t, "First "+kind, "workspace")
			b := e.seedColleagueContact(t, "Second "+kind, "workspace")
			first, second := e.seedColleague(t), e.seedColleague(t)
			id := e.logEntry(t, kind, deal, []ids.UUID{a}, first)
			ctx := e.asDealOwner()
			before := e.attendeesOf(t, id)
			if !sameIDs(before.colleagues, e.rep, first) {
				t.Fatalf("colleagues after logging = %v, want the logger and the colleague named", before.colleagues)
			}

			saved, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{
				AttendeeContactIDs: contactIDs(a, b), AttendeeUserIDs: userIDs(second),
			})
			if err != nil {
				t.Fatalf("changing the attendees: %v", err)
			}
			now := e.attendeesOf(t, id)
			if !sameIDs(now.linked, a, b) || !sameIDs(now.participating, a, b) {
				t.Fatalf("contacts after the change: linked %v, participating %v, want both on both", now.linked, now.participating)
			}
			if !sameIDs(now.colleagues, e.rep, second) {
				t.Fatalf("colleagues after the change = %v, want the logger and the one added", now.colleagues)
			}
			if saved.Version == nil || e.auditedUpdates(t, id) != 1 || e.attendeeEvents(t, id) != 1 {
				t.Fatalf("version %v, audit rows %d, events %d, want a version and one of each", saved.Version, e.auditedUpdates(t, id), e.attendeeEvents(t, id))
			}
			if e.count(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = 'update'
				AND after ? 'attendee_contact_ids' AND before ? 'attendee_user_ids'`, id) != 1 {
				t.Fatal("the audit row does not carry the lists before and after")
			}

			if _, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{
				AttendeeContactIDs: contactIDs(a), AttendeeUserIDs: userIDs(),
			}); err != nil {
				t.Fatalf("removing attendees: %v", err)
			}
			gone := e.attendeesOf(t, id)
			if !sameIDs(gone.linked, a) || !sameIDs(gone.participating, a) || !sameIDs(gone.colleagues, e.rep) {
				t.Fatalf("after removing: %+v, want one contact and only the logger", gone)
			}
		})
	}
}

func TestAnUnchangedAttendeeListWritesNothing(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	deal := e.ownedDeal(t, "Unchanged")
	a := e.seedColleagueContact(t, "Unchanged", "workspace")
	colleague := e.seedColleague(t)
	id := e.logEntry(t, "call", deal, []ids.UUID{a}, colleague)
	read, err := e.store(nil).GetActivity(e.asDealOwner(), id, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	audits := e.auditedUpdates(t, id)
	saved, err := e.store(nil).UpdateActivity(e.asDealOwner(), id, UpdateActivityInput{
		AttendeeContactIDs: contactIDs(a), AttendeeUserIDs: userIDs(colleague, e.rep),
	})
	if err != nil {
		t.Fatalf("saving the same attendees: %v", err)
	}
	if *saved.Version != *read.Version || e.auditedUpdates(t, id) != audits || e.attendeeEvents(t, id) != 0 {
		t.Fatalf("the same list moved the version to %d from %d, or wrote an audit row or event", *saved.Version, *read.Version)
	}
}

func TestAttendeeEditsAreRefusedWhereTheyMust(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	deal := e.ownedDeal(t, "Refusals")
	a := e.seedColleagueContact(t, "Refusal", "workspace")
	hidden := e.seedColleagueContact(t, "Hidden", "owner")
	id := e.logEntry(t, "call", deal, []ids.UUID{a})
	ctx := e.asDealOwner()
	update := func(ctx context.Context, in UpdateActivityInput) error {
		_, err := e.store(nil).UpdateActivity(ctx, id, in)
		return err
	}

	stale := int64(999999)
	if err := update(ctx, UpdateActivityInput{AttendeeUserIDs: userIDs(e.seedColleague(t)), IfVersion: &stale}); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Fatalf("a stale version → %v, want a version conflict", err)
	}
	if err := update(e.readOnly(), UpdateActivityInput{AttendeeUserIDs: userIDs(e.seedColleague(t))}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a caller who may only read → %v, want permission denied", err)
	}
	hiddenErr := update(ctx, UpdateActivityInput{AttendeeContactIDs: contactIDs(a, hidden)})
	missingErr := update(ctx, UpdateActivityInput{AttendeeContactIDs: contactIDs(a, ids.NewV7())})
	if !errors.Is(hiddenErr, apperrors.ErrNotFound) {
		t.Fatalf("a contact the caller cannot see → %v, want not found", hiddenErr)
	}
	var hiddenRef, missingRef *auth.ReferenceNotFoundError
	if !errors.As(hiddenErr, &hiddenRef) || !errors.As(missingErr, &missingRef) || hiddenRef.Field != missingRef.Field || hiddenErr.Error() != missingErr.Error() {
		t.Fatalf("a hidden contact answers %v, a missing one %v, want the same refusal", hiddenErr, missingErr)
	}
	if err := update(ctx, UpdateActivityInput{AttendeeUserIDs: userIDs(ids.NewV7())}); err == nil {
		t.Fatal("somebody who is no colleague was added")
	}
	note := e.logNote(t, deal)
	var kindFault *KindFieldError
	if _, err := e.store(nil).UpdateActivity(ctx, note, UpdateActivityInput{AttendeeUserIDs: userIDs(e.rep)}); !errors.As(err, &kindFault) {
		t.Fatalf("attendees on a note → %v, want field_not_valid_for_kind", err)
	}
	if got := e.attendeesOf(t, id); !sameIDs(got.linked, a) || !sameIDs(got.colleagues, e.rep) {
		t.Fatalf("refused edits changed the entry: %+v", got)
	}
}

func (e *sendEnv) logNote(t *testing.T, deal ids.UUID) ids.ActivityID {
	t.Helper()
	subject := "A note"
	in, err := LogActivityInputFrom(activitiesapi.CreateActivityRequest{Kind: activitiesapi.CreateActivityRequestKind("note"), Subject: &subject, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	in.Links = []ActivityLinkInput{{EntityType: "deal", EntityID: deal}}
	logged, _, err := e.store(nil).LogActivity(e.asDealOwner(), in)
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(logged.Id))
}

// A contact the editor may not see stays on the entry, unnamed, when the editor's own list is saved.
func TestAnEditNeverRemovesAContactTheCallerCannotSee(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	deal := e.ownedDeal(t, "Unseen")
	seen := e.seedColleagueContact(t, "Seen", "workspace")
	unseen := e.seedColleagueContact(t, "Unseen", "owner")
	id := e.logEntryAs(e.hiddenContactLogger(), t, "meeting", deal, []ids.UUID{seen, unseen})
	read, err := e.store(nil).GetActivity(e.asDealOwner(), id, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range *read.Links {
		if ids.UUID(link.EntityId) == unseen {
			t.Fatalf("the read named a contact the caller cannot see")
		}
	}
	if _, err := e.store(nil).UpdateActivity(e.asDealOwner(), id, UpdateActivityInput{AttendeeContactIDs: contactIDs()}); err != nil {
		t.Fatalf("removing every contact the caller sees: %v", err)
	}
	if got := e.attendeesOf(t, id); !sameIDs(got.linked, unseen) {
		t.Fatalf("contacts linked afterwards = %v, want only the one the caller cannot see", got.linked)
	}
}

// A colleague who has left survives a save, cannot be added, and can be removed.
func TestAColleagueWhoLeftStaysListedAndCanBeRemoved(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	deal := e.ownedDeal(t, "Departed")
	a := e.seedColleagueContact(t, "Departed", "workspace")
	leaver, newcomer := e.seedColleague(t), e.seedColleague(t)
	id := e.logEntry(t, "call", deal, []ids.UUID{a}, leaver)
	e.exec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, leaver)
	ctx := e.asDealOwner()

	if _, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{AttendeeUserIDs: userIDs(leaver, newcomer)}); err != nil {
		t.Fatalf("saving with the colleague who left still listed: %v", err)
	}
	if !sameIDs(e.attendeesOf(t, id).colleagues, e.rep, leaver, newcomer) {
		t.Fatal("the colleague who left was dropped, or the new one was not added")
	}
	other := e.seedColleague(t)
	e.exec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, other)
	var refused *AttendeeListError
	if _, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{AttendeeUserIDs: userIDs(leaver, other)}); !errors.As(err, &refused) || refused.Code != "not_a_colleague" {
		t.Fatalf("adding a colleague who left → %v, want not_a_colleague", err)
	}
	if _, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{AttendeeUserIDs: userIDs(newcomer)}); err != nil {
		t.Fatalf("removing the colleague who left: %v", err)
	}
	if !sameIDs(e.attendeesOf(t, id).colleagues, e.rep, newcomer) {
		t.Fatal("the colleague who left could not be removed")
	}
}

func TestACalendarMeetingKeepsItsGuestList(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	deal := e.ownedDeal(t, "Calendar")
	a := e.seedColleagueContact(t, "Calendar", "workspace")
	b := e.seedColleagueContact(t, "Calendar two", "workspace")
	id := e.logEntry(t, "meeting", deal, []ids.UUID{a})
	err := e.store(nil).tx(e.asDealOwner(), func(tx pgx.Tx) error {
		_, err := ClaimIdentity(e.asDealOwner(), tx, id, IdentityKindMeeting, "uid-guests@2026-01-02T10:00:00Z", "calendar_sync")
		return err
	})
	if err != nil {
		t.Fatalf("binding the meeting to a calendar event: %v", err)
	}
	var refusal *SchedulingArgumentError
	_, err = e.store(nil).UpdateActivity(e.asDealOwner(), id, UpdateActivityInput{AttendeeContactIDs: contactIDs(a, b)})
	if !errors.As(err, &refusal) || refusal.Code != "calendar_managed" {
		t.Fatalf("changing a calendar meeting's attendees → %v, want calendar_managed", err)
	}
}

func TestACallCannotLoseItsLastLink(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	a := e.seedColleagueContact(t, "Only", "workspace")
	subject := "Bare call"
	in, err := LogActivityInputFrom(activitiesapi.CreateActivityRequest{Kind: activitiesapi.CreateActivityRequestKind("call"), Subject: &subject, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	in.Links, in.LinksFromRequest = []ActivityLinkInput{{EntityType: "contact", EntityID: a}}, true
	logged, _, err := e.store(nil).LogActivity(e.as(principal.RowScopeAll), in)
	if err != nil {
		t.Fatalf("logging the call: %v", err)
	}
	var refused *AttendeeListError
	_, err = e.store(nil).UpdateActivity(e.as(principal.RowScopeAll), ids.From[ids.ActivityKind](ids.UUID(logged.Id)), UpdateActivityInput{AttendeeContactIDs: contactIDs()})
	if !errors.As(err, &refused) || refused.Code != "would_leave_unfiled" {
		t.Fatalf("removing the only link → %v, want would_leave_unfiled", err)
	}
}
