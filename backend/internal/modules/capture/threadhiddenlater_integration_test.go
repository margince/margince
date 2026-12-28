// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// answeredWhileAnotherWaits clears the first mail of a thread while a second
// visible mail still waits, so the reader's mail is not assessed again yet.
func (h *hiddenQuestions) answeredWhileAnotherWaits(ctx context.Context, thread string) (answered, waiting ids.UUID) {
	h.t.Helper()
	answered = h.mail(thread, "First", h.seat)
	h.ask(thread, answered)
	waiting = h.mail(thread, "Second", h.seat)
	h.queueLater(answered)
	h.answer(ctx, h.wantAsked("the first mail", answered))
	if h.queuedNow(answered) {
		h.t.Fatal("the reader's mail was refreshed while visible mail waits")
	}
	return answered, waiting
}

// pass runs one claim two minutes after the last one.
func (h *hiddenQuestions) pass(ctx context.Context, limit int) []PendingThread {
	h.t.Helper()
	h.at = h.at.Add(2 * time.Minute)
	claimed, err := h.store.ClaimDue(ctx, limit)
	if err != nil {
		h.t.Fatal(err)
	}
	return claimed
}

// wantWoken runs a pass and reports whether it queued the mail, then puts the
// mail back an hour from now so the next pass starts equal.
func (h *hiddenQuestions) wantWoken(ctx context.Context, step string, mail ids.UUID, want bool) {
	h.t.Helper()
	if claimed := h.pass(ctx, 10); len(claimed) != 0 {
		h.t.Fatalf("%s: %d questions were claimed, want none", step, len(claimed))
	}
	if got := h.queuedNow(mail); got != want {
		h.t.Fatalf("%s: the answered mail was queued = %v, want %v", step, got, want)
	}
	h.queueLater(mail)
}

func TestAnsweredMailIsAssessedAgainOnceWhenTheLastWaitingMailIsBarred(t *testing.T) {
	t.Parallel()
	for name, bar := range map[string]func(*hiddenQuestions, ids.UUID){
		"hidden":                     (*hiddenQuestions).hide,
		"about a restricted contact": (*hiddenQuestions).restrictContactOf,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			ctx := siblingSettings(t, "true")
			answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
			bar(h, waiting)

			h.wantWoken(ctx, "the last waiting mail is barred", answered, true)
			h.wantWoken(ctx, "a later pass", answered, false)
			if about, attempts := h.question(hiddenThread); about != waiting || attempts != 0 {
				t.Fatalf("the question is about %s with %d tries, want %s with none", about, attempts, waiting)
			}
		})
	}
}

// hold places the mail under a statutory hold, as a controller's pin leaves it.
func (h *hiddenQuestions) hold(mail ids.UUID) {
	h.t.Helper()
	h.exec(`INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
		VALUES ($1, 'controller_pin', now(), 'Records', 'litigation hold')`, mail)
	h.exec(`UPDATE activity SET archived_at = now(), restricted_at = now(), restricted_reason = 'litigation hold',
		restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence',
		retention_class_at = now(), raw = NULL, counterparty_email = NULL WHERE id = $1`, mail)
}

func (h *hiddenQuestions) erase(mail ids.UUID) {
	h.t.Helper()
	h.exec(`DELETE FROM activity WHERE id = $1`, mail)
}

// retire ends the questions nothing can answer, past the grace a new mail has.
func (h *hiddenQuestions) retire(ctx context.Context) int64 {
	h.t.Helper()
	h.exec(`UPDATE capture_thread_verdict SET updated_at = now() - interval '1 hour'`)
	retired, err := h.store.RetireExhausted(ctx, ReasonThreadAttemptsExhausted)
	if err != nil {
		h.t.Fatal(err)
	}
	return retired
}

func TestAnsweredMailIsAssessedAgainOnceWhenTheWaitingMailLeavesUnanswered(t *testing.T) {
	t.Parallel()
	for name, remove := range map[string]func(*hiddenQuestions, ids.UUID){
		"erased":                 (*hiddenQuestions).erase,
		"under a statutory hold": (*hiddenQuestions).hold,
		"archived with every try spent": func(h *hiddenQuestions, mail ids.UUID) {
			h.exec(`UPDATE activity SET archived_at = now() WHERE id = $1`, mail)
			h.exec(`UPDATE capture_thread_verdict SET attempts = $1`, ThreadVerdictMaxAttempts)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			ctx, paused := siblingSettings(t, "true"), mailSettings(t, "true", "false")
			answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
			if claimed := h.pass(ctx, 10); len(claimed) != 1 || claimed[0].ActivityID != waiting {
				t.Fatalf("claimed %+v, want the waiting mail", claimed)
			}
			remove(h, waiting)
			if retired := h.retire(ctx); retired != 0 {
				t.Fatalf("%d questions were retired under a live claim, want none", retired)
			}
			h.wantWoken(ctx, "a worker still holds the question", answered, false)

			h.exec(`UPDATE capture_thread_verdict SET claimed_until = now()`)
			if retired := h.retire(ctx); retired != 1 {
				t.Fatalf("%d questions were retired, want one", retired)
			}
			if left, err := h.store.ThreadsWithUndecidedMessages(ctx, 10); err != nil || len(left) != 0 {
				t.Fatalf("the settled-thread pass takes %d threads (%v), want none", len(left), err)
			}
			h.wantWoken(paused, "the queue is paused", answered, false)
			h.wantWoken(ctx, "the question was retired", answered, true)
			h.wantWoken(ctx, "a later pass", answered, false)
		})
	}
}

func TestARetiredQuestionWakesOnlyItsOwnSeat(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	h.exec(`INSERT INTO capture_import (activity_id, user_id, posture_at_import, verdict_status, mail_due_at)
		VALUES ($1, $2, 'classified', 'cleared', now() + interval '1 hour')`, answered, h.colleague)
	h.erase(waiting)
	h.retire(ctx)

	h.pass(ctx, 10)
	if !h.queuedNow(answered) || h.queuedNowFor(answered, h.colleague) {
		t.Fatalf("queued for the seat = %v, for the colleague = %v, want only the seat",
			h.queuedNow(answered), h.queuedNowFor(answered, h.colleague))
	}
}

func TestARetiredThreadWithUndecidedMailLeavesTheRefreshToThatMailsAnswer(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	h.hide(h.mail(hiddenThread, "Third", h.seat))
	h.erase(waiting)
	h.retire(ctx)
	h.wantWoken(ctx, "hidden mail has no answer yet", answered, false)

	left, err := h.store.ThreadsWithUndecidedMessages(ctx, 10)
	if err != nil || len(left) != 1 {
		t.Fatalf("the settled-thread pass takes %d threads (%v), want one", len(left), err)
	}
	h.tx(func(_ context.Context, tx pgx.Tx) error {
		_, err := h.store.RecordOutcomeOnWholeThreadTx(ctx, tx, left[0].ThreadKey, left[0].UserID, left[0].Status, left[0].Kind, left[0].Seen)
		return err
	})
	if !h.queuedNow(answered) {
		t.Fatal("the retired thread's answer did not refresh the reader's mail")
	}
	h.queueLater(answered)
	h.wantWoken(ctx, "a later pass", answered, false)
}

func TestMailRefreshedByAnAnswerIsNotRefreshedAgainByAPass(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	h.hide(h.mail(hiddenThread, "Second", h.seat))
	h.queueLater(first)
	h.answer(ctx, h.wantAsked("the first mail", first))
	if !h.queuedNow(first) {
		t.Fatal("the answer did not refresh the reader's mail")
	}
	h.queueLater(first)

	h.wantWoken(ctx, "a pass after the answer", first, false)
}

func TestHidingAndRestoringInTurnWakesAThreadOnlyAfterANewAnswer(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	h.hide(waiting)
	h.wantWoken(ctx, "hidden once", answered, true)
	for range 3 {
		h.restore(waiting)
		h.hide(waiting)
		h.wantWoken(ctx, "hidden again with no answer in between", answered, false)
	}

	h.restore(waiting)
	third := h.mail(hiddenThread, "Third", h.seat)
	claimed := h.pass(ctx, 10)
	if len(claimed) != 1 || claimed[0].ActivityID != waiting {
		t.Fatalf("claimed %+v, want the restored mail", claimed)
	}
	h.answer(ctx, claimed[0])
	h.hide(third)
	h.wantWoken(ctx, "hidden after a new answer", answered, true)
	h.wantWoken(ctx, "a later pass", answered, false)
}

func TestAnOwnersDecisionCountsAsANewAnswer(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	h.hide(waiting)
	h.wantWoken(ctx, "hidden once", answered, true)

	owner := principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, UserID: h.seat})
	h.tx(func(_ context.Context, tx pgx.Tx) error {
		if err := h.store.DecideAsOwner(owner, tx, hiddenThread, true); err != nil {
			return err
		}
		return reopenClearedThreadTx(owner, tx, hiddenThread)
	})
	later := h.mail(hiddenThread, "Later", h.seat)
	h.ask(hiddenThread, later)
	h.hide(later)
	h.wantWoken(ctx, "hidden after the owner decided", answered, true)
	h.wantWoken(ctx, "a later pass", answered, false)
}

func TestNoMailIsRefreshedWhileOtherVisibleMailWaits(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	third := h.mail(hiddenThread, "Third", h.seat)
	h.hide(waiting)

	claimed := h.pass(ctx, 10)
	if len(claimed) != 1 || claimed[0].ActivityID != third {
		t.Fatalf("claimed %+v, want the visible mail", claimed)
	}
	if h.queuedNow(answered) {
		t.Fatal("the reader's mail was refreshed while visible mail waits")
	}
}

func TestAThreadWithNoAnsweredMailIsNotWoken(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	h.restrictContactOf(first)
	h.hide(h.mail(hiddenThread, "Second", h.seat))
	h.queueLater(first)

	h.wantWoken(ctx, "nothing was ever answered", first, false)
}

func TestAPausedMailQueueWakesTheThreadOnceItRuns(t *testing.T) {
	t.Parallel()
	for name, answerQueue := range map[string]string{"answered while it ran": "true", "answered while paused": "false"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			running, paused := siblingSettings(t, "true"), mailSettings(t, "true", "false")
			answered, waiting := h.answeredWhileAnotherWaits(mailSettings(t, "true", answerQueue), hiddenThread)
			h.hide(waiting)

			h.wantWoken(paused, "the queue is paused", answered, false)
			h.wantWoken(running, "the queue runs", answered, true)
			h.wantWoken(running, "a later pass", answered, false)
		})
	}
}

func TestAThreadIsNotWokenUnderALiveClaim(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	if claimed := h.pass(ctx, 10); len(claimed) != 1 || claimed[0].ActivityID != waiting {
		t.Fatalf("claimed %+v, want the waiting mail", claimed)
	}
	h.hide(waiting)

	h.wantWoken(ctx, "a worker still holds the question", answered, false)
	h.at = h.at.Add(threadVerdictLease)
	h.wantWoken(ctx, "the lease ended", answered, true)
}

func TestAFailedWakeIsRetriedAndLeavesTheOtherThreadsToBeWoken(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	failing, first := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	other, second := h.answeredWhileAnotherWaits(ctx, "other@thread.example")
	h.hide(first)
	h.hide(second)
	owner := ownerConn(t)
	if _, err := owner.Exec(ctx, `ALTER TABLE capture_thread_verdict ADD CONSTRAINT test_refuses_the_wake
		CHECK (thread_key <> '`+hiddenThread+`' OR reader_refreshed_at IS NULL)`); err != nil {
		t.Fatal(err)
	}

	h.wantWoken(ctx, "a wake that fails", failing, false)
	if !h.queuedNow(other) {
		t.Fatal("a failed wake kept another thread from being woken")
	}
	if _, err := owner.Exec(ctx, `ALTER TABLE capture_thread_verdict DROP CONSTRAINT test_refuses_the_wake`); err != nil {
		t.Fatal(err)
	}
	h.wantWoken(ctx, "the next pass", failing, true)
}

// A settled-thread pass can stamp mail while other mail keeps the thread open.
func TestAStampThatLeavesVisibleMailWaitingCountsAsANewAnswer(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "false")
	first := h.mail(hiddenThread, "First", h.seat)
	h.exec(`DELETE FROM attachment`)
	h.ask(hiddenThread, first)
	h.queueLater(first)
	h.answer(ctx, h.wantAsked("the first mail", first))
	if !h.queuedNow(first) {
		t.Fatal("the answer did not refresh the reader's mail")
	}
	h.queueLater(first)
	stamped := h.mail(hiddenThread, "Second", h.seat)
	h.exec(`DELETE FROM attachment`)
	waiting := h.mail(hiddenThread, "With a document", h.seat)
	h.tx(func(_ context.Context, tx pgx.Tx) error {
		_, err := h.store.RecordOutcomeOnWholeThreadTx(ctx, tx, hiddenThread, h.seat, VerdictCleared, "ordinary",
			[]string{"buyer@counterparty.example"})
		return err
	})
	if got := h.verdictOn(stamped); got != VerdictCleared || h.queuedNow(first) {
		t.Fatalf("the second mail carries %q and the first was queued = %v, want a stamp and no refresh", got, h.queuedNow(first))
	}
	h.hide(waiting)

	h.wantWoken(ctx, "hidden after the stamp", first, true)
	h.wantWoken(ctx, "a later pass", first, false)
}

func TestAPassWakesNoMoreThreadsThanItsLimitAndReachesThemAll(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	var answered []ids.UUID
	for _, thread := range []string{"a@thread.example", "b@thread.example", "c@thread.example"} {
		first, waiting := h.answeredWhileAnotherWaits(ctx, thread)
		h.hide(waiting)
		answered = append(answered, first)
	}
	for want := 1; want <= len(answered); want++ {
		h.pass(ctx, 1)
		woken := 0
		for _, mail := range answered {
			if h.queuedNow(mail) {
				woken++
			}
		}
		if woken != want {
			t.Fatalf("%d threads were woken after %d passes of one, want %d", woken, want, want)
		}
	}
}

func TestTwoSeatsInOneThreadAreWokenApart(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
	h.exec(`INSERT INTO capture_import (activity_id, user_id, posture_at_import, mail_due_at)
		VALUES ($1, $2, 'classified', now() + interval '1 hour')`, answered, h.colleague)
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		return h.store.EnsureTx(ctx, tx, hiddenThread, h.colleague, answered, h.at)
	})
	h.hide(waiting)

	claimed := h.pass(ctx, 10)
	if len(claimed) != 1 || claimed[0].UserID != h.colleague {
		t.Fatalf("claimed %+v, want the colleague's question", claimed)
	}
	if !h.queuedNow(answered) || h.queuedNowFor(answered, h.colleague) {
		t.Fatalf("queued for the seat = %v, for the colleague = %v, want only the seat",
			h.queuedNow(answered), h.queuedNowFor(answered, h.colleague))
	}
	h.queueLater(answered)
	h.answer(ctx, claimed[0])
	if h.queuedNow(answered) || !h.queuedNowFor(answered, h.colleague) {
		t.Fatalf("after the colleague's answer, queued for the seat = %v, for the colleague = %v, want only the colleague",
			h.queuedNow(answered), h.queuedNowFor(answered, h.colleague))
	}
	h.wantWoken(ctx, "a pass after the colleague's answer", answered, false)
}

func TestAMergedThreadKeepsTheRefreshOneHalfStillWaitsFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ from, to string }{
		"the half that joins still waits":     {hiddenThread, "joined@thread.example"},
		"the half that is joined still waits": {"joined@thread.example", hiddenThread},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			ctx := siblingSettings(t, "true")
			refreshed, hidden := h.answeredWhileAnotherWaits(ctx, "joined@thread.example")
			h.hide(hidden)
			h.wantWoken(ctx, "the other half", refreshed, true)
			answered, waiting := h.answeredWhileAnotherWaits(ctx, hiddenThread)
			h.hide(waiting)
			h.tx(func(ctx context.Context, tx pgx.Tx) error {
				if err := ThreadVerdictMergeTx(ctx, tx, c.from, c.to); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `UPDATE activity SET thread_key = $1 WHERE thread_key = $2`, c.to, c.from)
				return err
			})

			h.wantWoken(ctx, "the merged thread", answered, true)
			h.wantWoken(ctx, "a later pass", answered, false)
		})
	}
}
