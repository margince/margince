// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// waitForLoggedThreadTx queues an email log behind a hide of its thread, before
// it locks a row. A caller's own transaction may hold rows, so it never waits.
// An accepted suggestion is serializable: only a retry gives it a new snapshot.
func waitForLoggedThreadTx(ctx context.Context, tx pgx.Tx, in LogActivityInput) error {
	if in.Kind != kindEmail || in.Recommendation != nil || database.InTransaction(ctx) {
		return nil
	}
	if in.InReplyTo != nil {
		return storekit.WaitActivityThreadTx(ctx, tx, *in.InReplyTo)
	}
	return storekit.WaitThreadKeysTx(ctx, tx, []string{in.ThreadKey})
}

// inheritHiddenThread hides a message that arrives on a hidden thread. A reply
// then cannot bring the conversation back into the team's view or the AI.
// It copies no hider: that colleague may not be able to read the new message.
func inheritHiddenThread(ctx context.Context, tx pgx.Tx, id ids.ActivityID, in LogActivityInput) error {
	actor, ok := principal.Actor(ctx)
	if in.Kind != kindEmail || in.ThreadKey == "" || !ok || actor.UserID == ids.Nil {
		return nil
	}
	// A hide by this seat carries over, and so does a hide of mail through this
	// seat's mailbox. Another colleague's hide of a shared key stays theirs.
	// A fault fails the log and rolls it back: the reply is never left visible.
	tag, err := tx.Exec(ctx, `UPDATE activity n SET hidden_at = h.hidden_at, hidden_by = NULL
	  FROM (SELECT hidden_at FROM activity s
	         WHERE s.thread_key = $2 AND s.kind = 'email' AND s.hidden_at IS NOT NULL
	           AND (s.hidden_by = $3 OR `+mailOwnerSQL("s", "$3")+`)
	         ORDER BY s.hidden_at LIMIT 1) h
	 WHERE n.id = $1 AND n.archived_at IS NULL
	   AND NOT EXISTS (SELECT 1 FROM activity p WHERE p.thread_key = $2 AND p.id <> $1
	                      AND `+provenance.MailKeepsThreadShownSQL("p", mailOwnerSQL("p", "$3"))+`)`, id, in.ThreadKey, actor.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		slog.DebugContext(ctx, "activities: a reply joined a hidden thread and is hidden", "thread", in.ThreadKey)
	}
	return nil
}
