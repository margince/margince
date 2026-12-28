// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// siblingSettings binds the two capture switches a thread's answer depends on.
func siblingSettings(t *testing.T, separateChecks string) context.Context {
	t.Helper()
	reg, err := config.NewRegistry([]config.Any{RequireMailRevision, QueueMail})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{
		RequireMailRevision.Env() + "=" + separateChecks, QueueMail.Env() + "=true",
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

// The settled-thread pass meets an owner-shared thread with hidden mail on
// every run, so a run that changed nothing must not wake the reader's queue.
func TestAnOwnerSharedThreadWithHiddenMailDoesNotWakeTheQueueOnEveryPass(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	h.hide(h.mail(hiddenThread, "Hidden", h.seat))
	shared := h.mail(hiddenThread, "Shared", h.seat)
	h.exec(`UPDATE capture_import SET verdict_status = 'shared_by_owner', mail_due_at = now() + interval '1 hour' WHERE activity_id = $1`, shared)
	ctx := siblingSettings(t, "true")
	h.tx(func(_ context.Context, tx pgx.Tx) error {
		_, err := h.store.RecordOutcomeOnWholeThreadTx(ctx, tx, hiddenThread, h.seat, VerdictSharedByOwner, "", nil)
		return err
	})
	var due bool
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT mail_due_at <= now() FROM capture_import WHERE activity_id = $1`, shared).Scan(&due)
	})
	if due {
		t.Fatal("the pass rescheduled mail it had not changed")
	}
}
