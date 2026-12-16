// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// What an approval of a mail share still stands on when the holder answers.
// The share, the approval and the notices commit as one.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/mailshare"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func askedOnce(t *testing.T, e *integration.Env, thread string) (ids.UUID, string) {
	t.Helper()
	id := heldFor(t, e, thread)
	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil {
		t.Fatalf("asking: %v", err)
	}
	pending := pendingShares(t, e)
	if len(pending) != 1 {
		t.Fatalf("open requests = %d, want 1", len(pending))
	}
	return id, pending[0]
}

func threadVerdict(t *testing.T, e *integration.Env, thread string) string {
	t.Helper()
	return e.WsScalar(t, `SELECT status FROM capture_thread_verdict WHERE thread_key = $1 AND user_id = $2`, thread, e.Rep1)
}

// assertNothingShared holds what every changed-evidence case must show.
func assertNothingShared(t *testing.T, e *integration.Env, id ids.UUID, thread, approval string) {
	t.Helper()
	if got := threadVerdict(t, e, thread); got == "shared_by_owner" {
		t.Error("the approval shared the conversation, want nothing shared")
	}
	if readsMail(t, e, e.Rep3, id) {
		t.Error("the colleague who asked reads the email, want it still closed")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'mail_share_shared'`); n != 0 {
		t.Errorf("shared notices = %d, want none", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'mail_share_closed'`, e.Rep3); n != 1 {
		t.Errorf("still-closed notices to the colleague who asked = %d, want 1", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE id = $1 AND consumed_at IS NOT NULL`, approval); n != 1 {
		t.Error("the request was not consumed, want it closed")
	}
}

func TestApprovingAfterTheHolderReleasedTheirHoldSharesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id, approval := askedOnce(t, e, "released-hold")
	e.WsExec(t, `UPDATE capture_thread_verdict SET status = 'cleared', kind = NULL WHERE thread_key = 'released-hold' AND user_id = $1`, e.Rep1)
	e.WsExec(t, `UPDATE capture_import SET verdict_status = 'cleared', verdict_reasons = '{}' WHERE activity_id = $1 AND user_id = $2`, id, e.Rep1)

	decideShare(t, e, e.Rep1, approval, true)
	assertNothingShared(t, e, id, "released-hold", approval)
}

func TestApprovingAfterTheMessageWasRefiledSharesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id, approval := askedOnce(t, e, "refiled")
	other := e.SeedContact(t, "Anderer Kunde", &e.Rep3)
	e.WsExec(t, `DELETE FROM activity_link WHERE activity_id = $1`, id)
	e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, id, other)

	decideShare(t, e, e.Rep1, approval, true)
	assertNothingShared(t, e, id, "refiled", approval)
}

func TestApprovingAfterTheConversationChangedSharesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id, approval := askedOnce(t, e, "changed-thread")
	e.WsExec(t, `UPDATE activity SET thread_key = 'another-conversation' WHERE id = $1`, id)

	decideShare(t, e, e.Rep1, approval, true)
	assertNothingShared(t, e, id, "changed-thread", approval)
}

// failingSharer does the real share and then fails, as a write after the
// domain change would.
type failingSharer struct{ mailshare.ThreadSharer }

func (f failingSharer) ShareInTx(ctx context.Context, tx pgx.Tx, key string, seat ids.UUID) (bool, error) {
	if _, err := f.ThreadSharer.ShareInTx(ctx, tx, key, seat); err != nil {
		return false, err
	}
	return false, errors.New("injected failure after the thread decision")
}

func TestAFailureAfterTheShareLeavesNothingSharedAndTheApprovalPending(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id, approval := askedOnce(t, e, "atomic")
	svc := NewApprovalsService(InstallationDB(e.Pool))
	mailshare.Register(svc, InstallationDB(e.Pool), failingSharer{shareThreadWith(e.Pool, nil)})
	parsed, err := ids.Parse(approval)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Decide(purgeCtx(e, e.Rep1), ids.From[ids.ApprovalKind](parsed), true, nil); err == nil {
		t.Fatal("deciding succeeded, want the injected failure")
	}
	if got := threadVerdict(t, e, "atomic"); got != "held" {
		t.Errorf("the holder's thread verdict = %q, want it still held", got)
	}
	if readsMail(t, e, e.Rep3, id) {
		t.Error("the email opened although the decision failed")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind LIKE 'mail_share_%' AND kind <> 'mail_share_asked'`); n != 0 {
		t.Errorf("answer notices = %d, want none", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE id = $1 AND consumed_at IS NULL`, approval); n != 1 {
		t.Error("the approval was consumed, want it unconsumed so the holder can approve again")
	}
}

func TestTwoFirstAskersAtOnceLeaveOneRequestWithBothNames(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	const rounds = 4
	messages := make([]ids.UUID, rounds)
	for i := range messages {
		messages[i] = heldFor(t, e, "race-"+string(rune('a'+i)))
	}
	var wg sync.WaitGroup
	for _, id := range messages {
		for _, asker := range []ids.UUID{e.Rep3, e.AdminUser} {
			wg.Go(func() {
				if _, err := mailShares(e).Ask(purgeCtx(e, asker), id, mailshare.Source{}); err != nil {
					t.Errorf("%s asking: %v", asker, err)
				}
			})
		}
	}
	wg.Wait()

	pending := pendingShares(t, e)
	if len(pending) != rounds {
		t.Fatalf("open requests = %d, want one per email (%d)", len(pending), rounds)
	}
	for _, approval := range pending {
		if n := e.WsCount(t, `SELECT jsonb_array_length(proposed_change->'requesters') FROM approval WHERE id = $1`, approval); n != 2 {
			t.Errorf("names on request %s = %d, want both colleagues", approval, n)
		}
	}
}

func TestTheHoldersCardNamesNoRecordTheHolderCannotRead(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contact := standInContact(t, e)
	private := "owner"
	if _, err := e.Contacts.UpdateContact(e.Admin(), ids.From[ids.ContactKind](contact), contacts.UpdateContactInput{Visibility: &private}); err != nil {
		t.Fatalf("making the contact private to its owner: %v", err)
	}
	id := seedDepartedMail(t, e, contact, heldMail{thread: "private-record", status: "held", kind: "legal"})

	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil {
		t.Fatalf("asking from a record only the colleague who asks can read: %v", err)
	}
	summary := e.WsScalar(t, `SELECT summary FROM approval WHERE kind = 'mail_share'`)
	if strings.Contains(summary, "Kunde Kundig") {
		t.Errorf("the holder's card says %q, want no record name the holder cannot read", summary)
	}
}

func TestAnAskNobodyCanAnswerFilesNothingAndSaysSo(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "nobody")
	e.WsExec(t, `UPDATE app_user SET is_agent = true WHERE id = $1`, e.Rep1)

	_, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{})
	if shareRefusalCode(err) != "owner_unavailable" {
		t.Fatalf("asking a holder who cannot be asked: %v, want owner_unavailable", err)
	}
	if got := pendingShares(t, e); len(got) != 0 {
		t.Errorf("open requests = %d, want none", len(got))
	}
}

func TestAnAskWithoutTheActivityGrantIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "no-grant")
	seat := integration.OnSeat(e.As(e.Rep3, nil, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"activity": {Read: true}, "contact": {Read: true}},
		RowScope: principal.RowScopeAll,
	}), principal.SeatFull)

	if _, err := mailShares(e).Ask(seat, id, mailshare.Source{}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("asking without the activity update grant: %v, want permission denied", err)
	}
	if err := mailShares(e).Withdraw(seat, id); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("withdrawing without the activity update grant: %v, want permission denied", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE kind = 'mail_share'`); n != 0 {
		t.Errorf("requests = %d, want none", n)
	}
}

func TestAnAskIsAuditedAndPublishedAsTheColleagueWhoAsked(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	_, approval := askedOnce(t, e, "audited")

	actor := "human:" + e.Rep3.String()
	if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'approval' AND entity_id = $1 AND actor_id = $2`, approval, actor); n == 0 {
		t.Error("no audit row for the request, written as the colleague who asked")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM event_outbox WHERE envelope::text LIKE '%' || $1 || '%'`, approval); n == 0 {
		t.Error("no outbox row for the request")
	}

	decideShare(t, e, e.Rep1, approval, true)
	holder := "human:" + e.Rep1.String()
	if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND entity_type IN ('approval', 'activity')`, holder); n == 0 {
		t.Error("no audit row for the approval, written as the holder")
	}
}

func TestAskingAboutAnArchivedEmailIsRefusedAsArchivedAndFilesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "archived-email")
	if _, err := e.Activities.ArchiveActivity(machineCtx(e), ids.From[ids.ActivityKind](id), nil); err != nil {
		t.Fatalf("archiving the email: %v", err)
	}

	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); !errors.Is(err, apperrors.ErrArchived) {
		t.Errorf("asking about an archived email: %v, want archived", err)
	}
	if err := mailShares(e).Withdraw(purgeCtx(e, e.Rep3), id); !errors.Is(err, apperrors.ErrArchived) {
		t.Errorf("withdrawing about an archived email: %v, want archived", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE kind = 'mail_share'`); n != 0 {
		t.Errorf("requests = %d, want none", n)
	}
}

func TestANamedArchivedRecordIsRefusedAsArchivedUnlessTheColleagueCannotSeeIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "archived-source")
	link := func(contact ids.UUID) {
		e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, id, contact)
		if _, err := e.Contacts.ArchiveContact(machineCtx(e), ids.From[ids.ContactKind](contact), nil); err != nil {
			t.Fatalf("archiving the contact: %v", err)
		}
	}
	seen := e.SeedContact(t, "Zweiter Kunde", &e.Rep3)
	link(seen)
	hidden := e.SeedContact(t, "Privat Kunde", &e.Rep1)
	ownerOnly := "owner"
	if _, err := e.Contacts.UpdateContact(e.Admin(), ids.From[ids.ContactKind](hidden), contacts.UpdateContactInput{Visibility: &ownerOnly}); err != nil {
		t.Fatalf("making the contact private: %v", err)
	}
	link(hidden)
	ownRecords := integration.OnSeat(e.As(e.Rep3, nil, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}, "contact": {Read: true}},
		RowScope: principal.RowScopeOwn,
	}), principal.SeatFull)

	if _, err := mailShares(e).Ask(ownRecords, id, mailshare.Source{RecordType: "contact", RecordID: seen}); !errors.Is(err, apperrors.ErrArchived) {
		t.Errorf("asking from an archived contact the colleague owns: %v, want archived", err)
	}
	if _, err := mailShares(e).Ask(ownRecords, id, mailshare.Source{RecordType: "contact", RecordID: hidden}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("asking from an archived contact the colleague cannot see: %v, want not found", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE kind = 'mail_share'`); n != 0 {
		t.Errorf("requests = %d, want none", n)
	}
}
