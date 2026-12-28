// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5"

	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ownedPromise is the looks-kept promise. The tests here stand in for the rule
// that names an owner; the sweep's own tests drive the real one.
func ownedPromise(t *testing.T) looksKeptFixture {
	t.Helper()
	return looksKeptPromise(t)
}

// ownerIs names the rep as the owner of every promise and lets them read as
// the fixture's own context.
type ownerIs struct{ f looksKeptFixture }

func (o ownerIs) Owner(context.Context, pgx.Tx, ids.UUID, *ids.UUID) (ids.UUID, error) {
	return o.f.e.rep, nil
}

func (o ownerIs) Reader(context.Context, pgx.Tx, ids.UUID) (context.Context, error) {
	return o.f.ctx, nil
}

// sweep runs one pass the way the job does, one transaction per promise: the
// system writes, the owner reads.
func (f looksKeptFixture) sweep(t *testing.T) {
	t.Helper()
	f.sweepWith(t, ownerIs{f})
}

func (f looksKeptFixture) sweepWith(t *testing.T, seats KeptSeats) {
	t.Helper()
	writer := principal.SystemActing(context.Background(), PromiseKeptActor)
	var claims []ids.UUID
	if err := f.e.store.tx(writer, func(tx pgx.Tx) error {
		var err error
		claims, err = f.e.store.KeptPromiseCandidatesTx(writer, tx)
		return err
	}); err != nil {
		t.Fatalf("list candidates: %v", err)
	}
	for _, claim := range claims {
		if err := f.e.store.tx(writer, func(tx pgx.Tx) error {
			return f.e.store.ReconcileKeptPromiseTx(writer, tx, claim, seats)
		}); err != nil {
			t.Fatalf("reconcile %s: %v", claim, err)
		}
	}
}

func (f looksKeptFixture) status(t *testing.T) string {
	t.Helper()
	var status string
	if err := f.e.store.tx(f.ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx, `SELECT status FROM conversation_claim WHERE id = $1`, f.claim).Scan(&status)
	}); err != nil {
		t.Fatal(err)
	}
	return status
}

func (f looksKeptFixture) claimRead(t *testing.T) contactsapi.ConversationClaim {
	t.Helper()
	var claims []contactsapi.ConversationClaim
	if err := f.e.store.tx(f.ctx, func(tx pgx.Tx) error {
		var err error
		claims, err = f.e.store.ClaimsForContact(f.ctx, tx, ids.From[ids.ContactKind](f.holder), nil, 10)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, claim := range claims {
		if ids.UUID(claim.Id) == f.claim {
			return claim
		}
	}
	t.Fatal("the claim is not on the contact")
	return contactsapi.ConversationClaim{}
}

func TestAnAcceptedLaterMeetingClosesTheOwnersPromiseAndNamesTheEvidence(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	f.sweep(t)
	if got := f.status(t); got != "done" {
		t.Fatalf("status = %q, want done", got)
	}
	claim := f.claimRead(t)
	if claim.AutoKept == nil || claim.AutoKept.Evidence == nil || claim.AutoKept.Evidence.GuestName != "Riley Reed" {
		t.Fatalf("auto_kept = %+v, want the evidence naming Riley Reed", claim.AutoKept)
	}
	if got := f.e.countAs(f.ctx, t, `SELECT count(*) FROM audit_log WHERE after->>'claim_id' = $1 AND actor_type = 'system' AND actor_id = $2`,
		f.claim.String(), PromiseKeptActor); got != 1 {
		t.Errorf("system audit rows = %d, want 1", got)
	}
	if got := f.e.countAs(f.ctx, t, `SELECT count(*) FROM event_outbox WHERE envelope->>'type' = 'conversation_claim.changed'
		AND envelope->'payload'->>'claim_id' = $1 AND envelope->'payload'->>'status' = 'done' AND envelope->'actor'->>'id' = $2`,
		f.claim.String(), PromiseKeptActor); got != 1 {
		t.Errorf("done events = %d, want 1", got)
	}
}

func TestTheAuditRowOfAnAutomaticCloseNamesNoMeetingOrGuest(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	f.sweep(t)
	for _, leak := range []string{"Riley", f.meeting.String(), "meeting"} {
		if got := f.e.countAs(f.ctx, t, `SELECT count(*) FROM audit_log WHERE after->>'claim_id' = $1 AND after::text ILIKE '%' || $2 || '%'`,
			f.claim.String(), leak); got != 0 {
			t.Errorf("the audit image carries %q", leak)
		}
	}
	f.e.execAs(f.ctx, t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, f.meeting)
	if claim := f.claimRead(t); claim.AutoKept == nil || claim.AutoKept.Evidence != nil {
		t.Errorf("a reader who cannot open the meeting sees %+v, want the close without detail", claim.AutoKept)
	}
}

type nobodyOwns struct{ ownerIs }

func (nobodyOwns) Owner(context.Context, pgx.Tx, ids.UUID, *ids.UUID) (ids.UUID, error) {
	return ids.UUID{}, nil
}

func TestAPromiseNobodyIsResponsibleForIsOnlyHinted(t *testing.T) {
	t.Parallel()
	f := looksKeptPromise(t)
	f.sweepWith(t, nobodyOwns{ownerIs{f}})
	if got := f.status(t); got != "open" {
		t.Errorf("status = %q, want open", got)
	}
	if f.hint(t) == nil {
		t.Error("the hint went away")
	}
}

func TestOnlyTheRightGuestAndMeetingClosesAPromise(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"a guest at no shared company":     `DELETE FROM relationship WHERE contact_id = $1 AND $2::uuid IS NOT NULL`,
		"a meeting before the promise":     `UPDATE activity SET occurred_at = now() - interval '10 days' WHERE id = $2 AND $1::uuid IS NOT NULL`,
		"a meeting the owner may not open": `UPDATE activity SET audience = 'participants' WHERE id = $2 AND $1::uuid IS NOT NULL`,
	} {
		t.Run(name, func(t *testing.T) {
			f := ownedPromise(t)
			f.e.execAs(f.ctx, t, change, f.guest, f.meeting)
			f.sweep(t)
			if got := f.status(t); got != "open" {
				t.Errorf("%s closed the promise: %q", name, got)
			}
		})
	}
}

func TestAnAutomaticCloseReopensWhenItsEvidenceGoes(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"declined":      `UPDATE activity_participant SET response = 'declined' WHERE activity_id = $1 AND response IS NOT NULL`,
		"guest removed": `DELETE FROM activity_participant WHERE activity_id = $1 AND response IS NOT NULL`,
		"called off":    `UPDATE activity SET meeting_status = 'canceled' WHERE id = $1`,
		"archived":      `UPDATE activity SET archived_at = now() WHERE id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			f := ownedPromise(t)
			f.sweep(t)
			f.e.execAs(f.ctx, t, change, f.meeting)
			f.sweep(t)
			if got := f.status(t); got != "open" {
				t.Errorf("after %s the promise is %q, want open", name, got)
			}
			if f.claimRead(t).AutoKept != nil {
				t.Error("a reopened promise still reads as closed by Margince")
			}
		})
	}
}

func TestAHumanCloseIsNotReopenedByADecline(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	if err := f.e.store.SettleConversationClaim(f.ctx, f.claim, "done"); err != nil {
		t.Fatal(err)
	}
	f.e.execAs(f.ctx, t, `UPDATE activity_participant SET response = 'declined' WHERE activity_id = $1 AND response IS NOT NULL`, f.meeting)
	f.sweep(t)
	if got := f.status(t); got != "done" {
		t.Errorf("a human's close became %q", got)
	}
}

func TestUndoReopensTheClaimAndChangesNothingElse(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	task := ids.NewV7()
	f.e.execAs(f.ctx, t, `INSERT INTO activity (id, kind, subject, source, captured_by, occurred_at, is_done, assignee_id)
		VALUES ($1, 'task', 'Invite Riley', 'manual', 'human:test', now(), false, $2)`, task, f.e.rep)
	f.e.execAs(f.ctx, t, `UPDATE conversation_claim SET task_activity_id = $2 WHERE id = $1`, f.claim, task)
	const snapshot = `SELECT (to_jsonb(c) - 'status' - 'version' - 'updated_at')::text FROM conversation_claim c WHERE c.id = $1`
	before := f.rowText(t, snapshot)
	f.sweep(t)
	if got := f.e.countAs(f.ctx, t, `SELECT count(*) FROM activity WHERE id = $1 AND NOT is_done AND archived_at IS NULL`, task); got != 1 {
		t.Fatalf("closing the promise touched its task")
	}
	if err := f.e.store.ReopenAutoKeptClaim(f.ctx, f.claim); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got := f.status(t); got != "open" {
		t.Fatalf("status = %q after undo", got)
	}
	if after := f.rowText(t, snapshot); after != before {
		t.Errorf("undo changed more than the status:\nbefore %s\nafter  %s", before, after)
	}
	f.sweep(t)
	if got := f.status(t); got != "open" {
		t.Errorf("the sweep closed a promise a human reopened: %q", got)
	}
	if err := f.e.store.ReopenAutoKeptClaim(f.ctx, f.claim); err != nil {
		t.Errorf("undoing an open promise = %v, want success", err)
	}
}

func (f looksKeptFixture) rowText(t *testing.T, sql string) string {
	t.Helper()
	var out string
	if err := f.e.store.tx(f.ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx, sql, f.claim).Scan(&out)
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestUndoRefusesAHumansCloseAndHidesAClaimOutsideTheReadersScope(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	f.sweep(t)
	f.e.execAs(f.ctx, t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, f.source)
	outsider := principal.WithActor(f.ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + f.e.rep.String(), UserID: f.e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				"contact":  {Read: true, Update: true},
				"activity": {Read: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
	if err := f.e.store.ReopenAutoKeptClaim(outsider, f.claim); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("undo outside the reader's scope = %v, want not found", err)
	}
	if got := f.status(t); got != "done" {
		t.Fatalf("a refused undo moved the claim to %q", got)
	}

	g := ownedPromise(t)
	if err := g.e.store.SettleConversationClaim(g.ctx, g.claim, "done"); err != nil {
		t.Fatal(err)
	}
	if err := g.e.store.ReopenAutoKeptClaim(g.ctx, g.claim); !errors.Is(err, apperrors.ErrConflict) {
		t.Errorf("undoing a human's close = %v, want conflict", err)
	}
}

// colleagueAtTheGuestsCompany adds one more contact of that name to the guest's company.
func (f looksKeptFixture) colleagueAtTheGuestsCompany(t *testing.T, name string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	f.e.execAs(f.ctx, t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, $2, 'manual', 'human:test')`, id, name)
	f.e.execAs(f.ctx, t, `INSERT INTO relationship (contact_id, company_id, kind, is_current_primary, source, captured_by)
		SELECT $1, company_id, 'employment', true, 'manual', 'human:test' FROM relationship WHERE contact_id = $2 AND kind = 'employment'`, id, f.guest)
	return id
}

func TestTwoContactsOfTheGuestsNameAtTheCompanyNameNobody(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	f.colleagueAtTheGuestsCompany(t, "Riley Reed")
	if got := f.hint(t); got != nil {
		t.Errorf("an ambiguous name suggested %q", *got)
	}
	f.sweep(t)
	if got := f.status(t); got != "open" {
		t.Errorf("an ambiguous name closed the promise: %q", got)
	}
}

func TestEveryInviteeTheClaimNamesMustHaveAcceptedTheSameMeeting(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	f.e.execAs(f.ctx, t, `UPDATE conversation_claim SET body = 'I will invite Riley Reed and Sam Lee to the demo' WHERE id = $1`, f.claim)
	sam := f.colleagueAtTheGuestsCompany(t, "Sam Lee")
	f.sweep(t)
	if got := f.status(t); got != "open" {
		t.Fatalf("one of two invitees accepting closed the promise: %q", got)
	}
	f.e.execAs(f.ctx, t, `INSERT INTO activity_participant (activity_id, contact_id, role, response) VALUES ($1, $2, 'attendee', 'accepted')`, f.meeting, sam)
	f.sweep(t)
	if got := f.status(t); got != "done" {
		t.Errorf("both invitees accepting left the promise %q", got)
	}
}

func TestAnotherLaterMeetingWithTheSameGuestLeavesTheEarliestAsEvidence(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	later := ids.NewV7()
	f.e.execAs(f.ctx, t, `INSERT INTO activity (id, kind, subject, source, captured_by, occurred_at, meeting_status)
		VALUES ($1, 'meeting', 'Follow-up', 'manual', 'human:test', now() + interval '9 days', 'booked')`, later)
	f.e.execAs(f.ctx, t, `INSERT INTO activity_participant (activity_id, contact_id, role, response) VALUES ($1, $2, 'attendee', 'accepted'), ($1, $3, 'attendee', NULL)`,
		later, f.guest, f.holder)
	f.sweep(t)
	claim := f.claimRead(t)
	if claim.AutoKept == nil || claim.AutoKept.Evidence == nil || ids.UUID(claim.AutoKept.Evidence.MeetingId) != f.meeting {
		t.Fatalf("auto_kept = %+v, want the earliest meeting %s", claim.AutoKept, f.meeting)
	}
	if got := f.e.countAs(f.ctx, t, `SELECT count(*) FROM audit_log WHERE after->>'claim_id' = $1 AND after ? 'auto_kept'`, f.claim.String()); got != 1 {
		t.Errorf("close audit rows = %d, want 1", got)
	}
}

func TestATaskLinkedAfterTheCloseDoesNotHideWhoClosedIt(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	f.sweep(t)
	task := ids.NewV7()
	f.e.execAs(f.ctx, t, `INSERT INTO activity (id, kind, subject, source, captured_by, occurred_at, is_done, done_at)
		VALUES ($1, 'task', 'Invite Riley', 'manual', 'human:test', now(), true, now())`, task)
	if err := f.e.store.tx(f.ctx, func(tx pgx.Tx) error { return f.e.store.SetClaimTaskTx(f.ctx, tx, f.claim, task) }); err != nil {
		t.Fatalf("link the task: %v", err)
	}
	if f.claimRead(t).AutoKept == nil {
		t.Fatal("a task link after the close hid that Margince closed it")
	}
	f.e.execAs(f.ctx, t, `UPDATE activity_participant SET response = 'declined' WHERE activity_id = $1 AND response IS NOT NULL`, f.meeting)
	f.sweep(t)
	if got := f.status(t); got != "open" {
		t.Errorf("the recheck skipped a close with a task link behind it: %q", got)
	}
}

func TestAMergedContactKeepsWhoClosedItsPromise(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	f.sweep(t)
	survivor := ids.NewV7()
	f.e.execAs(f.ctx, t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Casey C. Customer', 'manual', 'human:test')`, survivor)
	if _, err := f.e.store.MergeContact(f.ctx, ids.From[ids.ContactKind](f.holder), ids.From[ids.ContactKind](survivor), nil); err != nil {
		t.Fatalf("merge: %v", err)
	}
	assertRecordWriteReadsBack(t, f.e.store, "contact", f.holder, "contact.merged", "merge")
	var claims []contactsapi.ConversationClaim
	if err := f.e.store.tx(f.ctx, func(tx pgx.Tx) error {
		var err error
		claims, err = f.e.store.ClaimsForContact(f.ctx, tx, ids.From[ids.ContactKind](survivor), nil, 10)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(claims) != 1 || claims[0].AutoKept == nil {
		t.Fatalf("the survivor's claims = %+v, want the promise still marked as closed by Margince", claims)
	}
}

// A decline still uncommitted when the sweep reads the evidence holds the
// guests' rows. The close waits for it and sees the answer it left.
func TestADeclineCommittingDuringTheCloseIsSeen(t *testing.T) {
	t.Parallel()
	f := ownedPromise(t)
	declined, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- f.e.store.tx(f.ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(f.ctx, `UPDATE activity_participant SET response = 'declined' WHERE activity_id = $1 AND response IS NOT NULL`, f.meeting); err != nil {
				return err
			}
			close(declined)
			<-release
			return nil
		})
	}()
	<-declined
	swept := make(chan struct{})
	go func() {
		defer close(swept)
		f.sweep(t)
	}()
waiting:
	for f.e.countAs(f.ctx, t, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) == 0 {
		select {
		case <-swept:
			break waiting
		default:
			runtime.Gosched()
		}
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-swept
	if got := f.status(t); got != "open" {
		t.Errorf("a decline that committed during the close left the promise %q", got)
	}
}

// invitePromiseToTheContact is the fixture's promise reworded as one made to
// the claim's own contact, who is then the guest that answers it.
func invitePromiseToTheContact(t *testing.T, holderResponse string) looksKeptFixture {
	t.Helper()
	f := ownedPromise(t)
	f.e.execAs(f.ctx, t, `UPDATE conversation_claim SET body = 'Send a calendar invite for a call' WHERE id = $1`, f.claim)
	f.e.execAs(f.ctx, t, `UPDATE activity_participant SET response = $3 WHERE activity_id = $1 AND contact_id = $2`, f.meeting, f.holder, holderResponse)
	return f
}

func TestTheContactAcceptingTheMeetingKeepsThePromiseToInviteThem(t *testing.T) {
	t.Parallel()
	f := invitePromiseToTheContact(t, "accepted")
	f.sweep(t)
	if got := f.status(t); got != "done" {
		t.Fatalf("status = %q, want done", got)
	}
	if kept := f.claimRead(t).AutoKept; kept == nil || kept.Evidence == nil || kept.Evidence.GuestName != "Casey Customer" {
		t.Fatalf("auto_kept = %+v, want the evidence naming the contact", kept)
	}
}

func TestAContactWhoDeclinedOrDidNotAnswerLeavesThePromiseToInviteThemOpen(t *testing.T) {
	t.Parallel()
	for _, response := range []string{"declined", "needs_action", "tentative"} {
		t.Run(response, func(t *testing.T) {
			f := invitePromiseToTheContact(t, response)
			f.sweep(t)
			if got := f.status(t); got != "open" {
				t.Errorf("a %s contact closed the promise: %q", response, got)
			}
		})
	}
}

func TestAnotherGuestAcceptingDoesNotKeepAPromiseToInviteTheContact(t *testing.T) {
	t.Parallel()
	f := invitePromiseToTheContact(t, "needs_action")
	f.sweep(t)
	if got := f.status(t); got != "open" {
		t.Errorf("a guest the promise does not name closed it: %q", got)
	}
}

func TestAPromiseNamingAnotherGuestWaitsForThemAsWellAsTheContact(t *testing.T) {
	t.Parallel()
	for name, elsewhere := range map[string]bool{"at the contact's company": false, "at another company": true} {
		t.Run(name, func(t *testing.T) {
			f := invitePromiseToTheContact(t, "accepted")
			f.e.execAs(f.ctx, t, `UPDATE conversation_claim SET body = 'Send a calendar invite to Riley Reed' WHERE id = $1`, f.claim)
			f.e.execAs(f.ctx, t, `UPDATE activity_participant SET response = 'needs_action' WHERE activity_id = $1 AND contact_id = $2`, f.meeting, f.guest)
			if elsewhere {
				company := ids.NewV7()
				f.e.execAs(f.ctx, t, `INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'Elsewhere', 'manual', 'human:test')`, company)
				f.e.execAs(f.ctx, t, `UPDATE relationship SET company_id = $2 WHERE contact_id = $1 AND kind = 'employment'`, f.guest, company)
			}
			f.sweep(t)
			if got := f.status(t); got != "open" {
				t.Errorf("the contact alone closed a promise that names Riley as well: %q", got)
			}
		})
	}
}

func TestUnknownInviteeCannotBeReplacedByTheClaimContact(t *testing.T) {
	t.Parallel()
	f := invitePromiseToTheContact(t, "accepted")
	f.e.execAs(f.ctx, t, `UPDATE conversation_claim SET body='Send a calendar invite to Morgan Lake' WHERE id=@claim`, pgx.StrictNamedArgs{"claim": f.claim})
	f.sweep(t)
	if got := f.status(t); got != "open" {
		t.Fatalf("another guest's invitation was marked %s", got)
	}
}

func TestExtractedInviteesMustAllBeKnownAndAccept(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		contacts []string
		want     string
	}{
		{"known", []string{"Riley Reed"}, "done"},
		{"one unknown", []string{"Riley Reed", "Morgan Lake"}, "open"},
		{"unresolved", []string{""}, "open"},
		{"no invitation", []string{}, "open"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ownedPromise(t)
			f.e.execAs(f.ctx, t, `UPDATE conversation_claim SET invitees=@contacts,body='Send invitations' WHERE id=@id`, pgx.StrictNamedArgs{"contacts": tc.contacts, "id": f.claim})
			f.sweep(t)
			if got := f.status(t); got != tc.want {
				t.Errorf("status %s, want %s", got, tc.want)
			}
		})
	}
}
