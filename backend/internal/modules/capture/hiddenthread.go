// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// hiddenSiblingSQL is the hidden message a reply may copy its state from, for
// the importer named by $2: a seat, or a shared mailbox connection.
// A seat copies from what it hid or imported. A shared mailbox copies from
// what it imported, whoever hid it, because an admin hides shared mail.
func hiddenSiblingSQL(shared bool) string {
	if shared {
		return `EXISTS (SELECT 1 FROM capture_import ci
	                WHERE ci.activity_id = s.id AND ci.connection_id = $2 AND ci.user_id IS NULL)`
	}
	return `(s.hidden_by = $2 OR EXISTS (SELECT 1 FROM capture_import ci
	                WHERE ci.activity_id = s.id AND ci.user_id = $2))`
}

// inheritHiddenThread hides a captured email that joins a thread this seat or
// shared mailbox hid. A reply then cannot bring the conversation back into the
// team's view or the AI. It runs once the final thread key is known and copies
// no hider. Any fault fails the capture, so a visible reply is never committed.
func inheritHiddenThread(ctx context.Context, tx pgx.Tx, id ids.ActivityID, always bool) error {
	importer := actorUserID(ctx)
	connection, shared := sharedMailboxOf(ctx)
	if shared {
		importer = connection
	}
	if importer == ids.Nil {
		return nil
	}
	// Unless the join is certain to be new, only a message this importer first
	// stored in this transaction inherits, so a replay keeps a colleague's restore.
	column, gate := "user_id", ""
	if shared {
		column = detailConnectionID
	}
	if !always {
		gate = ` AND EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = n.id
	           AND ci.` + column + ` = $2 AND ci.imported_at = now())`
	}
	tag, err := tx.Exec(ctx, `UPDATE activity n SET hidden_at = h.hidden_at, hidden_by = NULL
	  FROM (SELECT s.hidden_at FROM activity s
	         WHERE s.thread_key = (SELECT thread_key FROM activity WHERE id = $1)
	           AND s.id <> $1 AND s.kind = 'email' AND s.hidden_at IS NOT NULL
	           AND `+hiddenSiblingSQL(shared)+`
	         ORDER BY s.hidden_at LIMIT 1) h
	 WHERE n.id = $1 AND n.kind = 'email' AND n.archived_at IS NULL AND n.hidden_at IS NULL`+gate,
		id, importer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		slog.DebugContext(ctx, "capture: a reply joined a hidden thread and is hidden")
	}
	return nil
}
