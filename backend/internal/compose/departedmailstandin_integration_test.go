// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Handing over a deactivated colleague's work also hands over the right to read
// and share their held business mail. Rep1 is the member who leaves, Rep2 takes
// the work over, Rep3 owns the contact the mail is filed under.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// heldMail is one held thread of the member who leaves, in the state a class of
// mail is in.
type heldMail struct {
	thread string
	// status and kind are the member's ledger row. An empty status writes none.
	status, kind string
	attempts     int
	// reasons are the holds the import row remembers. posture is the mailbox
	// setting at import, "classified" when empty.
	reasons []string
	posture string
	// unlinked leaves the message filed under no record.
	unlinked bool
}

// seedDepartedMail writes one message of Rep1's, filed under a contact Rep3 owns.
func seedDepartedMail(t *testing.T, e *integration.Env, contact ids.UUID, mail heldMail) ids.UUID {
	t.Helper()
	id := seedHeldThreadOn(t, e, mail.thread, "kunde@example.test", e.Rep1)
	posture := mail.posture
	if posture == "" {
		posture = "classified"
	}
	importStatus := mail.status
	if importStatus == "" && posture != "held" {
		importStatus = "pending"
	}
	e.WsExec(t, `UPDATE capture_import SET posture_at_import = $2, verdict_status = NULLIF($3, ''), verdict_reasons = $4
		WHERE activity_id = $1`, id, posture, importStatus, mail.reasons)
	if !mail.unlinked {
		e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, id, contact)
	}
	if mail.status != "" {
		e.WsExec(t, `INSERT INTO capture_thread_verdict (thread_key, user_id, status, kind, attempts, first_activity_id)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6)`, mail.thread, e.Rep1, mail.status, mail.kind, mail.attempts, id)
	}
	return id
}

func standInContact(t *testing.T, e *integration.Env) ids.UUID {
	t.Helper()
	return e.SeedContact(t, "Kunde Kundig", &e.Rep3)
}

// readsMail answers whether the seat reads the message's content, through the
// real read path. A seat's record scope is wide open here, so what decides is
// the message's own audience.
func readsMail(t *testing.T, e *integration.Env, seat, activity ids.UUID) bool {
	t.Helper()
	got, err := e.Activities.GetActivity(purgeCtx(e, seat), ids.From[ids.ActivityKind](activity), storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("reading the message as %s: %v", seat, err)
	}
	return got.ContentState != nil && *got.ContentState == commonapi.ActivityContentStateAvailable
}

func handOverTo(t *testing.T, e *integration.Env, member, receiver ids.UUID) identityapi.UserHandoverResult {
	t.Helper()
	out, err := handoverSeamFor(e).HandOver(adminWithWebhooks(e), member, receiver)
	if err != nil {
		t.Fatalf("handing over the work of %s: %v", member, err)
	}
	return out
}

func standInOf(t *testing.T, e *integration.Env, member ids.UUID) string {
	t.Helper()
	return e.WsScalar(t, `SELECT coalesce(mail_standin_user_id::text, '') FROM app_user WHERE id = $1`, member)
}

func TestAStandInReadsAndSharesAHeldThreadFiledUnderAThirdColleaguesContact(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-legal", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	if readsMail(t, e, e.Rep2, id) {
		t.Fatal("the fixture lets the receiver read the mail before the handover, so the checks below prove nothing")
	}

	handOverTo(t, e, e.Rep1, e.Rep2)

	if !readsMail(t, e, e.Rep2, id) {
		t.Fatal("the receiver cannot read the departed member's held thread after the handover")
	}
	if readsMail(t, e, e.Rep3, id) {
		t.Fatal("the contact's owner reads the thread before the stand-in shared it")
	}
	outcome, err := NewThreadAudienceSetter(e.Pool).DecideFor(purgeCtx(e, e.Rep2), "held-legal", true, e.Rep1)
	if err != nil {
		t.Fatalf("the stand-in sharing the thread: %v", err)
	}
	if !outcome.Shared || outcome.Messages != 1 {
		t.Fatalf("outcome = %+v, want one message shared", outcome)
	}
	if !readsMail(t, e, e.Rep3, id) {
		t.Fatal("the contact's owner still cannot read the thread after the stand-in shared it")
	}
}

func TestMailOfEachClassStaysClosedToTheStandIn(t *testing.T) {
	t.Parallel()
	closed := []heldMail{
		{thread: "kept-private", status: "held_by_owner"},
		{thread: "private-correspondence", status: "held", kind: "legal", reasons: []string{"counterparty", "posture"}},
		{thread: "personal", status: "held", kind: "personal"},
		{thread: "about-staff", status: "held", kind: "personnel"},
		{thread: "a-kind-nobody-decided", status: "held", kind: "tax_authority_new"},
		{thread: "no-record", status: "held", kind: "legal", unlinked: true},
		{thread: "always-held-unjudged", posture: "held"},
		{thread: "waiting-for-its-check", status: "pending", attempts: 0},
		{thread: "between-tries", status: "pending", attempts: 3},
	}
	for _, mail := range closed {
		t.Run(mail.thread, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			id := seedDepartedMail(t, e, standInContact(t, e), mail)
			deactivate(t, e, e.Rep1)
			handOverTo(t, e, e.Rep1, e.Rep2)

			if readsMail(t, e, e.Rep2, id) {
				t.Fatal("the stand-in reads mail of a class that stays closed to them")
			}
			_, err := NewThreadAudienceSetter(e.Pool).DecideFor(purgeCtx(e, e.Rep2), mail.thread, true, e.Rep1)
			if !errors.Is(err, apperrors.ErrNotFound) {
				t.Fatalf("the stand-in deciding about closed mail: %v, want not found", err)
			}
		})
	}
}

func TestMailWhoseCheckEndedWithoutAnAnswerIsOpenToTheStandIn(t *testing.T) {
	t.Parallel()
	open := []heldMail{
		{thread: "unsure", status: "unsure"},
		{thread: "given-up", status: "pending", attempts: capture.ThreadVerdictMaxAttempts},
		{thread: "always-held-then-judged", posture: "held", status: "held", kind: "financial_corporate"},
	}
	for _, mail := range open {
		t.Run(mail.thread, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			id := seedDepartedMail(t, e, standInContact(t, e), mail)
			deactivate(t, e, e.Rep1)
			handOverTo(t, e, e.Rep1, e.Rep2)

			if !readsMail(t, e, e.Rep2, id) {
				t.Fatal("the stand-in cannot read mail whose check gave no answer")
			}
		})
	}
}

func TestAMessageAnActiveColleagueAlsoHoldsStaysWithheldAfterTheStandInShares(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-by-two", status: "held", kind: "legal"})
	addImportRowFor(t, e, id, e.AdminUser)
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)

	outcome, err := NewThreadAudienceSetter(e.Pool).DecideFor(purgeCtx(e, e.Rep2), "held-by-two", true, e.Rep1)
	if err != nil {
		t.Fatalf("the stand-in sharing the thread: %v", err)
	}
	if outcome.Shared || outcome.HeldByOthers != 1 {
		t.Fatalf("outcome = %+v, want the thread still held by one other colleague", outcome)
	}
	if readsMail(t, e, e.Rep3, id) {
		t.Fatal("sharing for the departed member published a message an active colleague still holds")
	}
}

func TestHandingOverAnActiveMembersWorkGivesNoAccessToTheirMail(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-active", status: "held", kind: "legal"})

	handOverTo(t, e, e.Rep1, e.Rep2)

	if readsMail(t, e, e.Rep2, id) {
		t.Fatal("handing over an active member's work opened their mail to the receiver")
	}
	if got := standInOf(t, e, e.Rep1); got != "" {
		t.Fatalf("an active member names %s as their mail stand-in", got)
	}
}

func TestReactivatingTheMemberEndsTheStandInsAccess(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-back", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)
	if !readsMail(t, e, e.Rep2, id) {
		t.Fatal("the fixture never granted the stand-in, so reactivation proves nothing")
	}

	if err := identity.NewService(e.Pool).ReactivateUser(e.Admin(), adminIdentity(e), ids.From[ids.UserKind](e.Rep1)); err != nil {
		t.Fatalf("reactivating the member: %v", err)
	}

	if readsMail(t, e, e.Rep2, id) {
		t.Fatal("the stand-in still reads after the member came back")
	}
	if got := standInOf(t, e, e.Rep1); got != "" {
		t.Fatalf("reactivation left %s as the mail stand-in", got)
	}
}

func TestARepeatedHandoverWithNothingLeftToMoveStillGrantsTheMail(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-again", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)
	e.WsExec(t, `UPDATE app_user SET mail_standin_user_id = NULL WHERE id = $1`, e.Rep1)
	if readsMail(t, e, e.Rep2, id) {
		t.Fatal("clearing the stand-in did not close the mail, so the repeat proves nothing")
	}

	again := handOverTo(t, e, e.Rep1, e.Rep2)

	again.Moved.HeldMail = 0
	if handoverWorkCount(again.Moved) != 0 {
		t.Fatalf("the repeat moved %+v, want no records", again.Moved)
	}
	if !readsMail(t, e, e.Rep2, id) {
		t.Fatal("a handover with no records left did not grant the mail")
	}
}

func TestAnAdministratorWhoIsNotTheReceiverReadsNoneOfIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-admin", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)

	if readsMail(t, e, e.AdminUser, id) {
		t.Fatal("an administrator who is not the receiver reads the departed member's held mail")
	}
	_, err := NewThreadAudienceSetter(e.Pool).DecideFor(purgeCtx(e, e.AdminUser), "held-admin", true, e.Rep1)
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("the administrator deciding for the member: %v, want not found", err)
	}
}

func TestWhenTheStandInLeavesTheirHandoverPassesTheMailOn(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-chain", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)
	deactivate(t, e, e.Rep2)

	handOverTo(t, e, e.Rep2, e.Rep3)

	if got := standInOf(t, e, e.Rep1); got != e.Rep3.String() {
		t.Fatalf("the mail stand-in is %q, want the colleague the stand-in handed over to", got)
	}
	if !readsMail(t, e, e.Rep3, id) {
		t.Fatal("the new stand-in cannot read the mail")
	}
}

func TestADecisionForTheMemberIsRecordedAsTheStandInActingForThem(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-audit", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)

	if _, err := NewThreadAudienceSetter(e.Pool).DecideFor(purgeCtx(e, e.Rep2), "held-audit", true, e.Rep1); err != nil {
		t.Fatalf("the stand-in sharing the thread: %v", err)
	}

	if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND actor_id = $2
		AND evidence->>'acting_for_user' = $3`, id, "human:"+e.Rep2.String(), e.Rep1.String()); n != 1 {
		t.Fatalf("%d audit rows name the stand-in acting for the member, want 1", n)
	}
	if got := e.WsScalar(t, `SELECT status FROM capture_thread_verdict WHERE thread_key = 'held-audit' AND user_id = $1`, e.Rep1); got != "shared_by_owner" {
		t.Fatalf("the member's own ledger row says %q, want shared_by_owner", got)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id = $1 AND user_id = $2`, id, e.Rep1); n != 1 {
		t.Fatal("the import row no longer belongs to the member")
	}
}

func TestTheHeldListNamesTheDepartedMemberAThreadBelongsTo(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-listed", status: "held", kind: "legal"})
	seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "personal-listed", status: "held", kind: "personal"})
	deactivate(t, e, e.Rep1)

	before, err := capture.HeldThreadsFor(purgeCtx(e, e.Rep2), e.DB(), capture.HeldThreadQuery{})
	if err != nil || len(before.Threads) != 0 {
		t.Fatalf("before the handover the receiver lists %d threads (%v), want none", len(before.Threads), err)
	}
	handOverTo(t, e, e.Rep1, e.Rep2)

	page, err := capture.HeldThreadsFor(purgeCtx(e, e.Rep2), e.DB(), capture.HeldThreadQuery{})
	if err != nil {
		t.Fatalf("listing the receiver's held threads: %v", err)
	}
	if len(page.Threads) != 1 || page.Threads[0].ThreadKey != "held-listed" {
		t.Fatalf("the receiver lists %+v, want only the legal thread", page.Threads)
	}
	if owner := page.Threads[0].OnBehalfOf; owner == nil || owner.UserID != e.Rep1 || owner.DisplayName == "" {
		t.Fatalf("the thread is marked %+v, want the departed member", owner)
	}
	if page.Counts.Held != 1 {
		t.Fatalf("the counts say %d held, want 1", page.Counts.Held)
	}
}

func TestTheHandoverDialogCountsTheHeldConversationsAndNamesNone(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contact := standInContact(t, e)
	seedDepartedMail(t, e, contact, heldMail{thread: "count-legal", status: "held", kind: "legal"})
	seedDepartedMail(t, e, contact, heldMail{thread: "count-unsure", status: "unsure"})
	seedDepartedMail(t, e, contact, heldMail{thread: "count-personal", status: "held", kind: "personal"})
	seam := handoverSeamFor(e)

	active, err := seam.Owned(adminWithWebhooks(e), e.Rep1)
	if err != nil || active.HeldMail != 0 {
		t.Fatalf("an active member counts %d held conversations (%v), want 0", active.HeldMail, err)
	}
	deactivate(t, e, e.Rep1)
	owned, err := seam.Owned(adminWithWebhooks(e), e.Rep1)
	if err != nil {
		t.Fatalf("counting the departed member's work: %v", err)
	}
	if owned.HeldMail != 2 {
		t.Fatalf("held conversations = %d, want 2: the legal and the unsure thread, not the personal one", owned.HeldMail)
	}
}

func TestTheOrphanRefusalCountsTheStandInAsAReader(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-orphan", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	limitedToMember := func() bool {
		var limited bool
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			var err error
			limited, err = auth.ActivityAudienceLimitedToTx(context.Background(), tx, id, e.Rep1)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return limited
	}
	if !limitedToMember() {
		t.Fatal("the fixture is readable by somebody besides the member before the handover")
	}

	handOverTo(t, e, e.Rep1, e.Rep2)

	if limitedToMember() {
		t.Fatal("the audience write believes only the member reads the mail, though the stand-in does")
	}
}

// Each arm of the stand-in rule has a fixture that trips it alone.
// Deleting one arm fails the case that needs it and no other.
func TestEachArmOfTheStandInRuleClosesMailTheOthersWouldOpen(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		mail  heldMail
		close func(*testing.T, *integration.Env, ids.UUID)
	}{
		{"the import row alone says held by owner", heldMail{status: "held", kind: "legal"}, func(t *testing.T, e *integration.Env, id ids.UUID) {
			e.WsExec(t, `UPDATE capture_import SET verdict_status = 'held_by_owner' WHERE activity_id = $1`, id)
		}},
		{"the ledger alone says held by owner", heldMail{status: "held_by_owner"}, func(t *testing.T, e *integration.Env, id ids.UUID) {
			e.WsExec(t, `UPDATE capture_import SET verdict_status = 'held' WHERE activity_id = $1`, id)
		}},
		{"the import row is pending and no ledger row exists", heldMail{}, func(*testing.T, *integration.Env, ids.UUID) {}},
		{"private correspondence sits only in the scalar reason", heldMail{status: "held", kind: "legal"}, func(t *testing.T, e *integration.Env, id ids.UUID) {
			e.WsExec(t, `UPDATE capture_import SET verdict_reason = 'counterparty' WHERE activity_id = $1`, id)
		}},
		{"the activity is not an email", heldMail{status: "held", kind: "legal"}, func(t *testing.T, e *integration.Env, id ids.UUID) {
			e.WsExec(t, `UPDATE activity SET kind = 'note', channel_provider = NULL WHERE id = $1`, id)
		}},
		{"the departed member was removed", heldMail{status: "held", kind: "legal"}, func(t *testing.T, e *integration.Env, _ ids.UUID) {
			e.WsExec(t, `UPDATE app_user SET removed_at = now() WHERE id = $1`, e.Rep1)
		}},
		{"the stand-in was removed", heldMail{status: "held", kind: "legal"}, func(t *testing.T, e *integration.Env, _ ids.UUID) {
			e.WsExec(t, `UPDATE app_user SET status = 'deactivated', removed_at = now() WHERE id = $1`, e.Rep2)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			c.mail.thread = "arm-" + ids.NewV7().String()
			id := seedDepartedMail(t, e, standInContact(t, e), c.mail)
			deactivate(t, e, e.Rep1)
			handOverTo(t, e, e.Rep1, e.Rep2)
			if c.mail.kind == "legal" && !readsMail(t, e, e.Rep2, id) {
				t.Fatal("the fixture is closed before the arm under test, so the case proves nothing")
			}
			c.close(t, e, id)
			if readsMail(t, e, e.Rep2, id) {
				t.Fatal("the stand-in reads mail that this one arm must keep closed")
			}
		})
	}
}

func TestAStaleStandInOnAMemberWhoIsActiveAgainReadsNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-stale", status: "held", kind: "legal"})
	e.WsExec(t, `UPDATE app_user SET mail_standin_user_id = $2 WHERE id = $1`, e.Rep1, e.Rep2)

	if readsMail(t, e, e.Rep2, id) {
		t.Fatal("a stand-in written on a member who is active reads the member's mail")
	}
}
