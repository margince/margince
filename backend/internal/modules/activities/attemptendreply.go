// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A buyer's reply ends the waiting state a call outcome set. After "No answer"
// the seller has a next try planned for 14:00. When the buyer writes at 11:00
// the planned try is no longer the plan, so it is closed with the mail as its
// evidence. A new attempt later starts a new task, and the attempt count, which
// counts the calls of one task, starts again at zero.
//
// It runs in the transaction of the capture, through the ordinary task update,
// so the version, the audit row and the event come with it. It is best effort
// inside a savepoint: a refusal here must never fail the capture of the mail.

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// endAttemptsOnReplyTx closes the planned attempts of the people and records an
// inbound buyer mail is filed on.
func (s *Store) endAttemptsOnReplyTx(ctx context.Context, tx pgx.Tx, mail crmcontracts.Activity) {
	if mail.Kind != crmcontracts.ActivityKindEmail && mail.Kind != crmcontracts.ActivityKindMessage {
		return
	}
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return
	}
	if err := s.endAttemptsOnReply(ctx, savepoint, ids.From[ids.ActivityKind](ids.UUID(mail.Id))); err != nil {
		slog.WarnContext(ctx, "a buyer's reply could not end the planned call attempts", "mail", mail.Id, "error", err)
		if rollback := savepoint.Rollback(ctx); rollback != nil {
			slog.WarnContext(ctx, "the savepoint of a reply could not be rolled back", "error", rollback)
		}
		return
	}
	if err := savepoint.Commit(ctx); err != nil {
		slog.WarnContext(ctx, "the planned attempts a reply ended could not be kept", "error", err)
	}
}

func (s *Store) endAttemptsOnReply(ctx context.Context, tx pgx.Tx, mail ids.ActivityID) error {
	var tasks []ids.UUID
	rows, err := tx.Query(ctx, `
		SELECT t.id FROM activity t
		  JOIN activity m ON m.id = $1 AND `+relstrength.BuyerReplySQL("m", "$2::timestamptz")+`
		 WHERE t.kind = 'task' AND NOT t.is_done AND t.archived_at IS NULL AND t.restricted_at IS NULL
		   AND EXISTS (SELECT 1 FROM activity c
		        WHERE c.kind = 'call' AND c.source_activity_id = t.id AND c.archived_at IS NULL
		          AND c.call_outcome IN ('not_reached', 'voicemail', 'call_back_later')
		          AND c.occurred_at < m.occurred_at)
		   AND EXISTS (SELECT 1 FROM activity_link tl JOIN activity_link ml ON ml.activity_id = m.id
		        WHERE tl.activity_id = t.id
		          AND ((tl.deal_id IS NOT NULL AND tl.deal_id = ml.deal_id)
		            OR (tl.lead_id IS NOT NULL AND tl.lead_id = ml.lead_id)
		            OR (tl.contact_id IS NOT NULL AND tl.contact_id = ml.contact_id)))
		   AND NOT `+reopenedAfterAnswerSQL("t")+`
		 ORDER BY t.id FOR UPDATE OF t`, mail, s.now())
	if err != nil {
		return err
	}
	if tasks, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID]); err != nil {
		return err
	}
	_, err = s.closeAnsweredTasksTx(ctx, tx, mail, tasks, map[string]any{"ended_by": "buyer_reply"})
	return err
}
