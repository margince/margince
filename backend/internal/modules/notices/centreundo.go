// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// UndoMarkAllRead makes unread again what one MarkAllRead of the calling
// contact settled. A repeat finds nothing left to move and writes nothing.
func (s *Store) UndoMarkAllRead(ctx context.Context, press ids.UUID) error {
	seat, err := actingSeat(ctx, "undoing a settled notification centre")
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		pressedAt, err := pressInstant(ctx, tx, seat, press)
		if err != nil {
			return err
		}
		// One statement, so both counts read one snapshot. The second count is of
		// the rows as they stood before the update.
		var reopened, unreadBefore int
		if err := tx.QueryRow(ctx, `
			WITH reopened AS (
			       UPDATE notice SET read_at = NULL
			        WHERE recipient_user_id = $1 AND read_at = $2
			       RETURNING id)
			SELECT (SELECT count(*) FROM reopened),
			       (SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND read_at IS NULL)`,
			seat, pressedAt).Scan(&reopened, &unreadBefore); err != nil {
			return fmt.Errorf("notices: reopening the settled notices: %w", err)
		}
		if reopened == 0 {
			return nil
		}
		_, err = storekit.AuditWithEvidence(ctx, tx, "update", "user", seat,
			map[string]any{auditKeyUnread: unreadBefore},
			map[string]any{auditKeyUnread: unreadBefore + reopened, "count": reopened},
			map[string]any{storekit.EvidenceKeyUndidAuditLog: press.String()})
		return err
	})
}

// pressInstant is when the seat's own MarkAllRead ran. Its audit entry and the
// read_at it wrote take one transaction's now(), so this instant names its rows.
func pressInstant(ctx context.Context, tx pgx.Tx, seat, press ids.UUID) (time.Time, error) {
	var at time.Time
	err := tx.QueryRow(ctx, `
		SELECT occurred_at FROM audit_log
		 WHERE id = $1 AND entity_type = 'user' AND entity_id = $2 AND after->>$3 = 'true'`,
		press, seat, AuditKeyReadAll).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		// Bare, so the client reads one sentence for every id that is no press of theirs.
		return time.Time{}, apperrors.ErrNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("notices: finding the settle to undo: %w", err)
	}
	return at, nil
}
