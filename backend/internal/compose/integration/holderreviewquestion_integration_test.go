// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The question to a holder is one per conversation and deal, and each answer
// closes it for every mail of the conversation.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTwoMailsOfOneConversationOpenOneReview(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", 2*time.Hour, h.e.Rep2)
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	if got := h.tasks(t, "open"); got != 1 {
		t.Errorf("one conversation opened %d reviews, want one", got)
	}
}

func (h *holderReviewEnv) holder() context.Context {
	return h.e.As(h.e.Rep2, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
}

func (h *holderReviewEnv) decide(t *testing.T, thread string, share bool) {
	t.Helper()
	if _, err := compose.NewThreadAudienceSetter(h.e.Pool).Decide(integration.OnSeat(h.holder(), principal.SeatFull), thread, share); err != nil {
		t.Fatalf("the holder deciding the conversation: %v", err)
	}
}

func TestTwoConversationsAndTwoHoldersGetSeparateReviews(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", 2*time.Hour, h.e.Rep2)
	h.capture(t, "thread-b", time.Hour, h.e.Rep3)
	h.recompute(t)
	if got := h.tasks(t, "open"); got != 2 {
		t.Errorf("two conversations of two holders opened %d reviews, want two", got)
	}
}

func TestSharingTheConversationClosesTheReviewInTheSameTransaction(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", 2*time.Hour, h.e.Rep2)
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	h.decide(t, "thread-a", true)
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the share %d reviews are open and %d settled, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
	h.recompute(t)
	if got := h.tasks(t, "all"); got != 1 {
		t.Errorf("a recompute after the share left %d reviews, want the settled one only", got)
	}
}

func TestKeepingTheConversationPrivateClosesTheReviewAndAsksNoMore(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", 2*time.Hour, h.e.Rep2)
	h.recompute(t)
	h.decide(t, "thread-a", false)
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after keeping it private %d reviews are open and %d settled, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
	h.capture(t, "thread-a", time.Minute, h.e.Rep2)
	h.recompute(t)
	if got := h.tasks(t, "all"); got != 1 {
		t.Errorf("a reply to a conversation kept private left %d reviews, want the settled one only", got)
	}
}

func TestSayingTheConversationIsNotAboutTheDealMarksEveryMailAndClosesTheReview(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	first := h.capture(t, "thread-a", 2*time.Hour, h.e.Rep2)
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.e.WsExec(t, `UPDATE activity SET counterparty_email = $1, captured_by = 'connector:gmail', inbound_sender_authenticated = true
		WHERE thread_key = 'thread-a'`, hiddenSender)
	h.recompute(t)
	if _, err := h.e.Activities.DeclineConversationDeal(h.holder(), first, h.deal); err != nil {
		t.Fatalf("the holder saying the conversation is not about the deal: %v", err)
	}
	if got := h.e.WsCount(t, `SELECT count(*) FROM activity_link WHERE deal_id = $1 AND deal_relevance = 'unrelated'`, h.deal); got != 2 {
		t.Errorf("%d mails of the conversation are marked unrelated, want both", got)
	}
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the decline %d reviews are open and %d settled, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
}

func TestAReviewUnderTheOldKeyIsSettledAndTheConversationAskedOnce(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	h.e.WsExec(t, `UPDATE activity SET source_id = $1 || ':' || $2 WHERE source_system = $3`, mail.String(), h.e.Rep2.String(), reviewSource)
	h.recompute(t)
	if h.tasks(t, "open") != 1 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the old review was folded %d are open and %d settled, want 1 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
	if got := h.e.WsCount(t, `SELECT count(*) FROM activity WHERE source_system = $1 AND NOT is_done AND array_length(string_to_array(source_id, ':'), 1) = 4`, reviewSource); got != 1 {
		t.Errorf("%d open reviews carry the per-conversation key, want one", got)
	}
}

// captureShared files a mail the way a shared mailbox's import does: no seat
// imported it, and the mailbox's backup owner is the colleague who works it.
func (h *holderReviewEnv) captureShared(t *testing.T, thread string, ago time.Duration, box ids.UUID) ids.ActivityID {
	t.Helper()
	mail := h.capture(t, thread, ago)
	h.e.WsExec(t, `INSERT INTO capture_import (activity_id, connection_id, posture_at_import) VALUES ($1, $2, 'held')`, mail, box)
	if err := database.WithTx(h.system, h.e.Pool, func(tx pgx.Tx) error {
		return activities.RecomputeAudienceTx(h.system, tx, mail)
	}); err != nil {
		t.Fatalf("deriving the audience: %v", err)
	}
	return mail
}

func (h *holderReviewEnv) sharedMailbox(t *testing.T) ids.UUID {
	t.Helper()
	box := integration.ConnectSharedMailbox(t, integration.SharedMailboxRegistry(t, h.e.Pool, "imap"), h.e.WS, integration.SharedMailbox{
		Provider: "imap", Address: "desk-" + ids.NewV7().String() + "@fable.test", ReaderTeam: h.e.Team2, ConnectedBy: h.e.AdminUser, Posture: "held",
	})
	h.e.WsExec(t, `INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, h.e.Team2, h.e.Rep2)
	h.e.WsExec(t, `UPDATE capture_connection SET backup_owner_id = $2 WHERE id = $1`, box, h.e.Rep2)
	return box
}

func TestTwoMailsOfOneSharedMailboxConversationOpenOneReview(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	box := h.sharedMailbox(t)
	h.captureShared(t, "thread-shared", 2*time.Hour, box)
	h.captureShared(t, "thread-shared", time.Hour, box)
	h.recompute(t)
	if got := h.tasks(t, "open"); got != 1 {
		t.Errorf("one shared-mailbox conversation opened %d reviews, want one", got)
	}
}

func TestAnAnswerForOneDealLeavesTheQuestionOfAnotherDealOpen(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	other := h.e.SeedDeal(t, "Second renewal", h.pipeline, h.open, &h.e.Rep1)
	if _, err := h.e.Activities.RelinkActivity(h.e.Admin(), mail, activities.RelinkActivityInput{EntityType: "deal", EntityID: other}); err != nil {
		t.Fatalf("filing the mail on a second deal: %v", err)
	}
	if _, err := h.passes.Recompute(h.system, []ids.UUID{h.deal, other}); err != nil {
		t.Fatalf("recomputing the deals: %v", err)
	}
	if got := h.tasks(t, "open"); got != 2 {
		t.Fatalf("one conversation on two deals opened %d reviews, want one per deal", got)
	}
	if _, err := h.e.Activities.DeclineConversationDeal(h.holder(), mail, h.deal); err != nil {
		t.Fatalf("declining the conversation for the first deal: %v", err)
	}
	if got := h.e.WsCount(t, `SELECT count(*) FROM activity t JOIN activity_link l ON l.activity_id = t.id AND l.deal_id = $1
		WHERE t.source_system = $2 AND NOT t.is_done`, other, reviewSource); got != 1 {
		t.Errorf("the second deal has %d open reviews after the first was answered, want 1", got)
	}
}

func TestADeclinedConversationIsRecordedWhateverTheMessagesWereBefore(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	if _, err := h.e.Activities.DeclineDeal(h.holder(), mail, &h.deal); err != nil {
		t.Fatalf("declining the one message: %v", err)
	}
	if _, err := h.e.Activities.DeclineConversationDeal(h.holder(), mail, h.deal); err != nil {
		t.Fatalf("declining the conversation: %v", err)
	}
	if got := h.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND after->>'declined_conversation' = 'true'`, mail); got == 0 {
		t.Error("the conversation decline left no audit row that says it covered the conversation")
	}
}

func TestOnlyTheHolderMayDeclineTheConversationOfItsQuestion(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	_, err := h.e.Activities.DeclineConversationDeal(h.e.Admin(), mail, h.deal)
	if !errors.Is(err, apperrors.ErrPermissionDenied) && !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("someone who is not the holder declining the conversation got %v, want a refusal", err)
	}
	if got := h.tasks(t, "open"); got != 1 {
		t.Errorf("the holder's question has %d open copies after a stranger's decline, want 1", got)
	}
}

func TestAHolderReviewCannotBeCompletedWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	task, err := ids.Parse(h.e.WsScalar(t, `SELECT id::text FROM activity WHERE source_system = $1`, reviewSource))
	if err != nil {
		t.Fatal(err)
	}
	version := h.e.WsCount(t, `SELECT version FROM activity WHERE id = $1`, task)
	done := true
	in := activities.UpdateActivityInput{IsDone: &done}
	if version > 0 {
		v := int64(version)
		in.IfVersion = &v
	}
	if _, err := h.e.Activities.UpdateActivity(h.holder(), ids.From[ids.ActivityKind](task), in); err == nil {
		t.Error("marking the question done succeeded, want a refusal that names the three answers")
	}
	if got := h.tasks(t, "open"); got != 1 {
		t.Errorf("%d questions are open after a Done, want 1", got)
	}
}

func TestAnAnsweredQuestionIsNotAskedAgainWhenAnOlderHiddenMailLeavesTheEvidence(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	first := h.capture(t, "thread-a", 2*time.Hour, h.e.Rep2)
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	h.e.WsExec(t, `UPDATE activity SET is_done = true, done_at = now() WHERE source_system = $1`, reviewSource)
	if _, err := h.e.Activities.DeclineDeal(h.holder(), first, &h.deal); err != nil {
		t.Fatalf("taking the older mail off the deal: %v", err)
	}
	h.recompute(t)
	if got := h.tasks(t, "all"); got != 1 {
		t.Errorf("an answered conversation was asked %d times, want once", got)
	}
}

func (h *holderReviewEnv) answersOf(t *testing.T, reader context.Context) []crmcontracts.ActivityHeldConversationAnswers {
	t.Helper()
	task, err := ids.Parse(h.e.WsScalar(t, `SELECT id::text FROM activity WHERE source_system = $1`, reviewSource))
	if err != nil {
		t.Fatal(err)
	}
	row, err := h.e.Activities.GetActivity(reader, ids.From[ids.ActivityKind](task), storekit.LiveOnly)
	if err != nil {
		return nil
	}
	if row.HeldConversationAnswers == nil {
		return nil
	}
	return *row.HeldConversationAnswers
}

func TestTheHolderIsOfferedTheAnswersTheyCanGiveAndNobodyElseIs(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	want := []crmcontracts.ActivityHeldConversationAnswers{
		crmcontracts.ActivityHeldConversationAnswersShare,
		crmcontracts.ActivityHeldConversationAnswersKeepPrivate,
		crmcontracts.ActivityHeldConversationAnswersNotAboutDeal,
	}
	if got := h.answersOf(t, integration.OnSeat(h.holder(), principal.SeatFull)); !slices.Equal(got, want) {
		t.Errorf("the holder is offered %v, want %v", got, want)
	}
	if got := h.answersOf(t, h.e.Admin()); len(got) != 0 {
		t.Errorf("someone who is not the holder is offered %v, want none", got)
	}
}

func TestTheColleagueWhoWorksASharedMailboxIsOfferedTheDeclineAndCanGiveIt(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	box := h.sharedMailbox(t)
	mail := h.captureShared(t, "thread-shared", time.Hour, box)
	h.recompute(t)
	want := []crmcontracts.ActivityHeldConversationAnswers{crmcontracts.ActivityHeldConversationAnswersNotAboutDeal}
	if got := h.answersOf(t, h.holder()); !slices.Equal(got, want) {
		t.Errorf("the shared mailbox's colleague is offered %v, want %v", got, want)
	}
	if _, err := h.e.Activities.DeclineConversationDeal(h.holder(), mail, h.deal); err != nil {
		t.Fatalf("the shared mailbox's colleague declining the conversation: %v", err)
	}
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the decline %d questions are open and %d settled, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
}
