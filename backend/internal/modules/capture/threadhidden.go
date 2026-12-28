// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// firstMailHidden reports whether the mail a claimed question was raised about
// has been hidden since the claim. A claim excludes mail hidden before it, so
// this closes the window between claiming and the model call.
func (s *ThreadVerdictStore) firstMailHidden(ctx context.Context, t PendingThread) (bool, error) {
	var hidden bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity
		  WHERE id = $1 AND (hidden_at IS NOT NULL OR restricted_at IS NOT NULL))`, t.ActivityID).Scan(&hidden)
	})
	if err != nil {
		return false, fmt.Errorf("capture: checking a thread's first mail is still shown: %w", err)
	}
	return hidden, nil
}

// ErrReleasedHidden says a claimed thread was released before any model call,
// because its first mail was hidden. It is a skip, not an attempt.
var ErrReleasedHidden = errors.New("capture: the thread's first mail is hidden")

// hiddenMailWait is how long a released question waits before it is claimed
// again. The claim skips it until the mail returns or the question moves to
// visible mail.
const hiddenMailWait = 10 * time.Minute

// ReleaseIfHidden stops a claimed thread whose first mail was hidden after the
// claim, before any model sees it. It refunds the attempt and returns true.
// A failed check also releases the thread, so a fault never sends hidden mail.
func (s *ThreadVerdictStore) ReleaseIfHidden(ctx context.Context, t PendingThread) bool {
	hidden, err := s.firstMailHidden(ctx, t)
	if err == nil && !hidden {
		return false
	}
	if err != nil {
		slog.WarnContext(ctx, "capture: checking a thread's first mail failed", "thread", t.ID.String(), "err", err)
	}
	if err := s.Defer(ctx, t, hiddenMailWait, "", true); err != nil {
		slog.WarnContext(ctx, "capture: releasing a hidden thread failed", "thread", t.ID.String(), "err", err)
	}
	return true
}
