// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// siblingSettings binds one check a mail or a thread, with the mail queue on.
func siblingSettings(t *testing.T, separateChecks string) context.Context {
	t.Helper()
	return mailSettings(t, separateChecks, "true")
}

func mailSettings(t *testing.T, separateChecks, queueMail string) context.Context {
	t.Helper()
	reg, err := config.NewRegistry([]config.Any{RequireMailRevision, QueueMail})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{
		RequireMailRevision.Env() + "=" + separateChecks, QueueMail.Env() + "=" + queueMail,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return config.WithBound(t.Context(), cfg)
}

func (h *hiddenQuestions) verdictOn(mail ids.UUID) (status string) {
	h.t.Helper()
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT coalesce(verdict_status, '') FROM capture_import
			WHERE activity_id = $1 AND user_id = $2`, mail, h.seat).Scan(&status)
	})
	return status
}

func TestAnOpeningAnswerSkipsHiddenMailAndAHoldingOneTakesIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, separate, answer, visible, hidden string
	}{
		{"opening, one check a thread", "false", VerdictCleared, VerdictCleared, ""},
		{"opening, one check a mail", "true", VerdictCleared, "", ""},
		{"shared by the owner, one check a thread", "false", VerdictSharedByOwner, VerdictSharedByOwner, ""},
		{"holding, one check a thread", "false", VerdictHeld, VerdictHeld, VerdictHeld},
		{"holding, one check a mail", "true", VerdictHeld, VerdictHeld, VerdictHeld},
		{"unsure, one check a thread", "false", VerdictUnsure, VerdictUnsure, VerdictUnsure},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			hidden := h.mail(hiddenThread, "Hidden", h.seat)
			h.hide(hidden)
			visible := h.mail(hiddenThread, "Visible", h.seat)
			h.exec(`DELETE FROM attachment`)
			ctx := siblingSettings(t, c.separate)
			h.tx(func(_ context.Context, tx pgx.Tx) error {
				_, err := h.store.RecordOutcomeOnWholeThreadTx(ctx, tx, hiddenThread, h.seat, c.answer, "", []string{"buyer@counterparty.example"})
				return err
			})
			if got := h.verdictOn(visible); got != c.visible {
				t.Errorf("the visible mail carries %q, want %q", got, c.visible)
			}
			if got := h.verdictOn(hidden); got != c.hidden {
				t.Errorf("the hidden mail carries %q, want %q", got, c.hidden)
			}
		})
	}
}

// answer clears the claimed mail and applies that answer to its thread.
func (h *hiddenQuestions) answer(ctx context.Context, claimed PendingThread) {
	h.t.Helper()
	seen := []string{"buyer@counterparty.example"}
	h.tx(func(_ context.Context, tx pgx.Tx) error {
		if won, err := h.store.ResolveAs(ctx, tx, claimed, VerdictCleared, "ordinary", 0.9, seen, ""); err != nil || !won {
			return errors.Join(err, fmt.Errorf("resolved = %v", won))
		}
		_, err := h.store.RecordOutcomeOnRowTx(ctx, tx, claimed, VerdictCleared, "ordinary", seen)
		return err
	})
}

// queueLater puts the mail in the reader's queue an hour from now.
func (h *hiddenQuestions) queueLater(mail ids.UUID) {
	h.t.Helper()
	h.exec(`UPDATE capture_import SET mail_due_at = now() + interval '1 hour' WHERE activity_id = $1`, mail)
}

func (h *hiddenQuestions) queuedNow(mail ids.UUID) (due bool) {
	h.t.Helper()
	return h.queuedNowFor(mail, h.seat)
}

func (h *hiddenQuestions) queuedNowFor(mail, reader ids.UUID) (due bool) {
	h.t.Helper()
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT mail_due_at <= now() FROM capture_import WHERE activity_id = $1 AND user_id = $2`,
			mail, reader).Scan(&due)
	})
	return due
}

func TestAnOpenedThreadAsksAboutEligibleMailBeforeMailAboutARestrictedContact(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	ctx := siblingSettings(t, "true")
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	restricted := h.mail(hiddenThread, "Restricted", h.seat)
	h.restrictContactOf(restricted)
	eligible := h.mail(hiddenThread, "Eligible", h.seat)
	h.queueLater(first)

	h.answer(ctx, h.wantAsked("the first mail", first))
	if about, _ := h.question(hiddenThread); about != eligible {
		t.Fatalf("the question is about %s, want the eligible mail %s", about, eligible)
	}
	if h.queuedNow(first) {
		t.Fatal("the reader's mail was refreshed while eligible mail waits")
	}
	h.at = h.at.Add(2 * time.Minute)
	h.answer(ctx, h.wantAsked("the eligible mail", eligible))
	if !h.queuedNow(first) {
		t.Fatal("mail about a restricted contact held back the refresh")
	}
	h.at = h.at.Add(2 * time.Minute)
	h.wantNoneAsked("only mail about a restricted contact is left")
}

func TestAnOpeningAnswerStillTakesMailAboutARestrictedContactWithOneCheckAThread(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	restricted := h.mail(hiddenThread, "Restricted", h.seat)
	h.restrictContactOf(restricted)
	h.exec(`DELETE FROM attachment`)

	h.answer(siblingSettings(t, "false"), h.wantAsked("the first mail", first))
	if got := h.verdictOn(restricted); got != VerdictCleared {
		t.Fatalf("the mail carries %q, want the thread's answer", got)
	}
}

// A settled-thread pass can meet an owner-shared thread again on every run, so
// only a run that stamped mail may wake the reader's queue.
func TestAnOwnerSharedThreadWakesTheQueueOnlyWhenAPassStampedMail(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		separate string
		waits    func(*hiddenQuestions, ids.UUID)
		stamps   bool
	}{
		"hidden mail, nothing stamped":          {"true", (*hiddenQuestions).hide, false},
		"restricted contact, nothing stamped":   {"true", (*hiddenQuestions).restrictContactOf, false},
		"hidden mail beside mail that is taken": {"false", (*hiddenQuestions).hide, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			c.waits(h, h.mail(hiddenThread, "Waits", h.seat))
			shared := h.mail(hiddenThread, "Shared", h.seat)
			h.exec(`UPDATE capture_import SET verdict_status = 'shared_by_owner' WHERE activity_id = $1`, shared)
			h.queueLater(shared)
			if c.stamps {
				h.mail(hiddenThread, "Undecided", h.seat)
				h.exec(`DELETE FROM attachment`)
			}
			ctx := siblingSettings(t, c.separate)
			h.tx(func(_ context.Context, tx pgx.Tx) error {
				_, err := h.store.RecordOutcomeOnWholeThreadTx(ctx, tx, hiddenThread, h.seat, VerdictSharedByOwner, "", []string{"buyer@counterparty.example"})
				return err
			})
			if got := h.queuedNow(shared); got != c.stamps {
				t.Fatalf("the reader's queue woke = %v, want %v", got, c.stamps)
			}
		})
	}
}

func TestTheSettledThreadPassSkipsAnOwnerSharedThreadWithOnlyHiddenMailUndecided(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status string
		hidden bool
		want   int
	}{
		"shared by the owner, hidden mail":  {VerdictSharedByOwner, true, 0},
		"shared by the owner, visible mail": {VerdictSharedByOwner, false, 1},
		"cleared, hidden mail":              {VerdictCleared, true, 1},
		"held, hidden mail":                 {VerdictHeld, true, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			mail := h.mail(hiddenThread, "Undecided", h.seat)
			h.ask(hiddenThread, mail)
			h.exec(`UPDATE capture_thread_verdict SET status = $1, next_attempt_at = NULL, resolved_at = now()`, c.status)
			if c.hidden {
				h.hide(mail)
			}
			got, err := h.store.ThreadsWithUndecidedMessages(t.Context(), 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != c.want {
				t.Fatalf("the pass takes %d threads, want %d", len(got), c.want)
			}
		})
	}
}

// Mail hidden while the model read it is not opened by the answer. The question
// stays at it, so nothing publishes it when it returns.
func TestAnOpeningAnswerLeavesMailHiddenWhileItWasRead(t *testing.T) {
	t.Parallel()
	for _, separate := range []string{"true", "false"} {
		t.Run("separate checks "+separate, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			mail := h.mail(hiddenThread, "Read", h.seat)
			h.ask(hiddenThread, mail)
			claimed := h.wantAsked("the mail", mail)
			h.hide(mail)
			h.answer(siblingSettings(t, separate), claimed)
			if got := h.verdictOn(mail); got == VerdictCleared {
				t.Errorf("the hidden mail carries %q", got)
			}
			h.at = h.at.Add(2 * time.Minute)
			h.wantNoneAsked("while the mail is hidden")
			h.restore(mail)
			h.wantAsked("once the mail is back", mail)
		})
	}
}
