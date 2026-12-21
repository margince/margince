// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// inheritHiddenThread hides a captured email that joins a thread this seat
// hid, or hid through its own mailbox. A reply then cannot bring the
// conversation back into the team's view or the AI. It runs once the final
// thread key is known, copies no hider, and fails the capture on any fault so
// a visible reply is never committed.
func inheritHiddenThread(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	seat := actorUserID(ctx)
	if seat == ids.Nil {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE activity n SET hidden_at = h.hidden_at, hidden_by = NULL
	  FROM (SELECT s.hidden_at FROM activity s
	         WHERE s.thread_key = (SELECT thread_key FROM activity WHERE id = $1)
	           AND s.id <> $1 AND s.kind = 'email' AND s.hidden_at IS NOT NULL
	           AND (s.hidden_by = $2 OR EXISTS (SELECT 1 FROM capture_import ci
	                WHERE ci.activity_id = s.id AND ci.user_id = $2))
	         ORDER BY s.hidden_at LIMIT 1) h
	 WHERE n.id = $1 AND n.kind = 'email' AND n.archived_at IS NULL AND n.hidden_at IS NULL`,
		id, seat)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		slog.DebugContext(ctx, "capture: a reply joined a hidden thread and is hidden")
	}
	return nil
}
