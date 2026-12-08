// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package comms

// The undelivered lane for a seat that has left. A send parked for a departed
// sender shows to whoever now owns its contact, and to nobody else.
// The real writer stages each send and the dispatcher's own seat check parks it.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const leftSeatReason = "the sender's seat was deactivated"

// member inserts one more seat and answers its id.
func (e *storeEnv) member(t *testing.T, name string) ids.UserID {
	t.Helper()
	id := ids.New[ids.UserKind]()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, $3)`,
		id, strings.ToLower(name)+"-"+id.String()+"@comms.test", name); err != nil {
		t.Fatal(err)
	}
	return id
}

// contactOwnedBy files the suite's activity under a new contact owned by owner.
func (e *storeEnv) contactOwnedBy(t *testing.T, activity ids.ActivityID, owner ids.UserID) ids.UUID {
	t.Helper()
	contact := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact (id, full_name, source, captured_by, owner_id) VALUES ($1, 'Anna Weber', 'test', 'human:x', $2)`,
		contact, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO activity_link (id, activity_id, entity_type, contact_id) VALUES ($1, $2, 'contact', $3)`,
		ids.NewV7(), activity, contact); err != nil {
		t.Fatal(err)
	}
	return contact
}

// parkForLeftSender stages a send as e.user. The dispatcher parks it because the seat
// gate says the sender is gone. Then the seat is marked left.
func (e *storeEnv) parkForLeftSender(t *testing.T, activity ids.ActivityID, messageID string) ids.UUID {
	t.Helper()
	id := e.stage(t, e.baseInput(activity, messageID))
	d := NewDispatcher(e.store, fakeResolver{sender: &fakeSender{}, granted: []string{sendScope}},
		stubSeats{active: false, reason: leftSeatReason}, nil, &stubConsent{}, nil,
		func() time.Time { return e.clockValue }, time.Hour, testMaxAttempts)
	if _, _, err := d.DispatchWithWait(e.ctx, id); err != nil {
		t.Fatalf("dispatching for a sender who left: %v", err)
	}
	e.setSeatStatus(t, e.user, "deactivated")
	return id
}

func (e *storeEnv) setSeatStatus(t *testing.T, user ids.UserID, status string) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `UPDATE app_user SET status = $2 WHERE id = $1`, user, status); err != nil {
		t.Fatal(err)
	}
}

func (e *storeEnv) parkedFor(reader context.Context, t *testing.T) map[ids.UUID]ParkedSend {
	t.Helper()
	parked, err := e.store.ParkedSendsFor(reader, e.clockValue.Add(-7*24*time.Hour), 8)
	if err != nil {
		t.Fatalf("ParkedSendsFor: %v", err)
	}
	out := map[ids.UUID]ParkedSend{}
	for _, send := range parked {
		out[send.ID] = send
	}
	return out
}

// ownScope is a rep who reads only what they own.
func ownScope(user ids.UserID, contactGrant bool) context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user.UUID,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{"activity": {Read: true}, "contact": {Read: contactGrant}},
			RowScope: principal.RowScopeOwn,
		},
	})
}

func TestParkedMailOfALeftSenderShowsToTheContactOwnerOnly(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	successor, bystander := e.member(t, "B"), e.member(t, "C")
	contact := e.contactOwnedBy(t, e.activity, successor)
	id := e.parkForLeftSender(t, e.activity, "left-sender@example.com")

	got, onLane := e.parkedFor(ownScope(successor, true), t)[id]
	if !onLane {
		t.Fatal("the contact's owner does not see the send parked for the sender who left")
	}
	if got.Reason != leftSeatReason || got.ContactID != contact || got.Subject != "Re: pricing" {
		t.Errorf("card = %+v, want the park reason, the contact and the subject line", got)
	}
	if _, onLane := e.parkedFor(ownScope(bystander, true), t)[id]; onLane {
		t.Error("a colleague who owns nothing of it sees the send")
	}
	if _, onLane := e.parkedFor(readerCtx(e.ws, e.user), t)[id]; !onLane {
		t.Error("the sender's own lane lost the send")
	}
}

func TestParkedMailOfAnActiveSenderNeverShowsToTheContactOwner(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	successor := e.member(t, "B")
	e.contactOwnedBy(t, e.activity, successor)
	id := e.stage(t, e.baseInput(e.activity, "active-sender@example.com"))
	if err := e.store.Park(e.ctx, id, "the mailbox is no longer send-capable"); err != nil {
		t.Fatal(err)
	}

	if _, onLane := e.parkedFor(ownScope(successor, true), t)[id]; onLane {
		t.Fatal("an active colleague's parked mail reached the owner of its contact")
	}
	if _, onLane := e.parkedFor(readerCtx(e.ws, e.user), t)[id]; !onLane {
		t.Error("the active sender no longer sees their own send")
	}
}

func TestParkedMailOfALeftSenderStaysHiddenWhereTheContactIsNotTheCallers(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	successor, owner := e.member(t, "B"), e.member(t, "C")
	e.contactOwnedBy(t, e.activity, owner)
	filed := e.parkForLeftSender(t, e.activity, "filed-elsewhere@example.com")
	e.setSeatStatus(t, e.user, "active")
	unfiled := e.parkForLeftSender(t, e.activity2, "no-contact@example.com")

	view := e.parkedFor(ownScope(successor, true), t)
	if _, onLane := view[filed]; onLane {
		t.Error("a send filed under another member's contact reached a colleague who does not own it")
	}
	if _, onLane := view[unfiled]; onLane {
		t.Error("a send with no contact reached a colleague other than its sender")
	}
}

func TestParkedMailOfALeftSenderNeedsTheContactToBeReadable(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	successor := e.member(t, "B")
	e.contactOwnedBy(t, e.activity, successor)
	id := e.parkForLeftSender(t, e.activity, "unreadable@example.com")

	if _, onLane := e.parkedFor(ownScope(successor, false), t)[id]; onLane {
		t.Error("a reader without the contact grant was shown a send through the contact they cannot read")
	}
}

func (e *storeEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestParkedMailOfALeftSenderKeepsTheActivityAudience(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		limit func(t *testing.T, e *storeEnv, successor ids.UserID)
		shown bool
	}{
		{"participants only", func(t *testing.T, e *storeEnv, _ ids.UserID) {
			e.exec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, e.activity)
		}, false},
		{"selected audience without the successor", func(t *testing.T, e *storeEnv, _ ids.UserID) {
			other := e.member(t, "D")
			e.exec(t, `UPDATE activity SET audience = 'selected' WHERE id = $1`, e.activity)
			e.exec(t, `INSERT INTO activity_audience_member (activity_id, subject_type, subject_id, created_by) VALUES ($1, 'user', $2, 'human:x')`, e.activity, other)
		}, false},
		{"selected audience naming the successor", func(t *testing.T, e *storeEnv, successor ids.UserID) {
			e.exec(t, `UPDATE activity SET audience = 'selected' WHERE id = $1`, e.activity)
			e.exec(t, `INSERT INTO activity_audience_member (activity_id, subject_type, subject_id, created_by) VALUES ($1, 'user', $2, 'human:x')`, e.activity, successor)
		}, true},
		{"restricted activity", func(t *testing.T, e *storeEnv, _ ids.UserID) {
			e.exec(t, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
				VALUES ($1, 'controller_pin', now(), 'Controller', 'hold')`, e.activity)
			e.exec(t, `UPDATE activity SET archived_at = now(), retention_class = 'commercial_correspondence', retention_class_at = now(),
				restricted_at = now(), restricted_reason = 'hold', restricted_until = now() + interval '1 year' WHERE id = $1`, e.activity)
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := setupStore(t)
			successor := e.member(t, "B")
			e.contactOwnedBy(t, e.activity, successor)
			id := e.parkForLeftSender(t, e.activity, "audience@example.com")
			c.limit(t, e, successor)
			if _, onLane := e.parkedFor(ownScope(successor, true), t)[id]; onLane != c.shown {
				t.Errorf("successor sees the send = %v, want %v", onLane, c.shown)
			}
		})
	}
}

func TestParkedMailWithSeveralContactsHasOneSuccessor(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	alice, bob := e.member(t, "Alice"), e.member(t, "Bob")
	first := e.contactOwnedBy(t, e.activity, alice)
	second := e.contactOwnedBy(t, e.activity, bob)
	lowestOwner, other := alice, bob
	if second.String() < first.String() {
		lowestOwner, other = bob, alice
	}
	id := e.parkForLeftSender(t, e.activity, "two-contacts@example.com")

	if _, onLane := e.parkedFor(ownScope(lowestOwner, true), t)[id]; !onLane {
		t.Error("the owner of the lowest-id contact does not see the send")
	}
	if _, onLane := e.parkedFor(ownScope(other, true), t)[id]; onLane {
		t.Error("the owner of a higher-id contact also sees the send, so it has two successors")
	}
}

func TestParkedMailOfAnArchivedSenderShowsToTheContactOwner(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	successor := e.member(t, "B")
	e.contactOwnedBy(t, e.activity, successor)
	id := e.parkForLeftSender(t, e.activity, "archived-seat@example.com")
	e.exec(t, `UPDATE app_user SET archived_at = now() WHERE id = $1`, e.user)

	if _, onLane := e.parkedFor(ownScope(successor, true), t)[id]; !onLane {
		t.Error("the contact owner does not see the send of an archived seat")
	}
}
