// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// hiddenSiblingSQL is the hidden message a reply may copy its state from, for
// the importer named by $2: a seat, or a shared mailbox connection.
// A seat copies from what it hid or imported. A shared mailbox copies from
// what it imported, whoever hid it, because an admin hides shared mail.
// A message a standing rule hid is never a source: the rule is a choice about
// one sender, not about the conversation.
func hiddenSiblingSQL(shared bool) string {
	notRule := ` AND NOT ` + provenance.MailHiddenByRuleSQL("s")
	if shared {
		return importedMailSQL("s", shared) + notRule
	}
	return `(s.hidden_by = $2 OR ` + importedMailSQL("s", shared) + `)` + notRule
}

// currentImporter is the seat, or the shared mailbox connection, whose capture
// this is. Nil when neither stands behind it.
func currentImporter(ctx context.Context) (importer ids.UUID, shared bool) {
	if connection, onShared := sharedMailboxOf(ctx); onShared {
		return connection, true
	}
	return actorUserID(ctx), false
}

// importerSQL is "the importer named by $2 wrote the import row ci".
func importerSQL(shared bool) string {
	if shared {
		return `ci.connection_id = $2 AND ci.user_id IS NULL`
	}
	return `ci.user_id = $2`
}

func importedMailSQL(alias string, shared bool) string {
	return `EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = ` + alias + `.id AND ` + importerSQL(shared) + `)`
}

// inheritHiddenThread hides a captured email that joins a thread this importer
// hid, unless the thread still shows protected mail of theirs. A created message
// needs its final thread key first. It copies no hider. Any fault fails the
// capture, so none commits a visible reply.
func inheritHiddenThread(ctx context.Context, tx pgx.Tx, id ids.ActivityID, created bool) error {
	importer, shared := currentImporter(ctx)
	if importer == ids.Nil {
		return nil
	}
	// Mail stored before inherits only when this importer first imports it in this
	// transaction. A replay then keeps a colleague's restore.
	gate := ""
	if !created {
		gate = ` AND EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = n.id
	           AND ` + importerSQL(shared) + ` AND ci.imported_at = now())`
	}
	tag, err := tx.Exec(ctx, `UPDATE activity n SET hidden_at = h.hidden_at, hidden_by = NULL
	  FROM (SELECT s.hidden_at FROM activity s
	         WHERE s.thread_key = (SELECT thread_key FROM activity WHERE id = $1)
	           AND s.id <> $1 AND s.kind = 'email' AND s.hidden_at IS NOT NULL
	           AND `+hiddenSiblingSQL(shared)+`
	         ORDER BY s.hidden_at LIMIT 1) h
	 WHERE n.id = $1 AND n.kind = 'email' AND n.archived_at IS NULL AND n.hidden_at IS NULL
	   AND NOT EXISTS (SELECT 1 FROM activity p WHERE p.thread_key = n.thread_key
	                      AND `+provenance.MailKeepsThreadShownSQL("p", importerSQL(shared))+`)`+gate,
		id, importer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		slog.DebugContext(ctx, "capture: a reply joined a hidden thread and is hidden")
	}
	return nil
}
