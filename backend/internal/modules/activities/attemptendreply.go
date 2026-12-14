// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A buyer's reply ends the waiting state a call outcome set. The planned try is
// closed with the mail as its evidence. A later attempt starts a new task, so
// the attempt count, which counts the calls of one task, starts at zero.
//
// Only a reply that answers mail we sent closes anything. It must share the
// thread of that mail and come from the address it went to. The attempt must
// belong to the seller who sent it, for that buyer and that deal or lead.
// It runs in the capture's transaction and is best effort inside a savepoint.

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// endAttemptsOnReplyTx closes the planned attempts of the buyers and records an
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

// answersOurMailSQL admits an inbound mail m that answers the mail of ours o. It
// shares the thread of o, comes from the address o was sent to, and is later.
// One definition for the attempt a reply ends and the "replied" line of Home.
func answersOurMailSQL(m, o string) string {
	return o + `.kind = 'email' AND ` + relstrength.WeWroteSQL(o) + ` AND ` + o + `.archived_at IS NULL
		   AND ` + m + `.thread_key IS NOT NULL AND ` + o + `.thread_key = ` + m + `.thread_key
		   AND ` + o + `.counterparty_email = ` + m + `.counterparty_email
		   AND ` + fmt.Sprintf("%[1]s.occurred_at < %[2]s.occurred_at -- occurred_at raw: an instant comparison of two logged mails\n", o, m)
}

func (s *Store) endAttemptsOnReply(ctx context.Context, tx pgx.Tx, mail ids.ActivityID) error {
	var counterparty *string
	if err := tx.QueryRow(ctx, `SELECT counterparty_email FROM activity WHERE id = $1`, mail).Scan(&counterparty); err != nil {
		return err
	}
	if counterparty == nil || *counterparty == "" {
		return nil
	}
	lead, _, err := storekit.LiveLeadByEmail(ctx, tx, *counterparty, nil)
	if err != nil {
		return err
	}
	var tasks []ids.UUID
	rows, err := tx.Query(ctx, `
		SELECT t.id FROM activity t
		  JOIN activity m ON m.id = $1 AND `+relstrength.BuyerReplySQL("m", "$2::timestamptz")+`
		  JOIN activity o ON `+answersOurMailSQL("m", "o")+`
		  JOIN comms_outbound co ON co.activity_id = o.id AND co.user_id = t.assignee_id
		 WHERE t.kind = 'task' AND NOT t.is_done AND t.archived_at IS NULL AND t.restricted_at IS NULL
		   AND EXISTS (SELECT 1 FROM activity c
		        WHERE c.kind = 'call' AND c.source_activity_id = t.id AND c.archived_at IS NULL
		          AND c.call_outcome IN ('not_reached', 'voicemail', 'call_back_later')
		          AND c.occurred_at < m.occurred_at) -- occurred_at raw: an instant comparison of two logged events
		   AND EXISTS (SELECT 1 FROM activity_link tl JOIN activity_link ol ON ol.activity_id = o.id
		        WHERE tl.activity_id = t.id
		          AND ((tl.deal_id IS NOT NULL AND tl.deal_id = ol.deal_id)
		            OR (tl.lead_id IS NOT NULL AND tl.lead_id = ol.lead_id)
		            OR (tl.contact_id IS NOT NULL AND tl.contact_id = ol.contact_id
		                AND NOT EXISTS (SELECT 1 FROM activity_link x WHERE x.activity_id = o.id
		                                  AND (x.deal_id IS NOT NULL OR x.lead_id IS NOT NULL)))))
		   AND EXISTS (SELECT 1 FROM activity_link bl
		        WHERE bl.activity_id = t.id
		          AND (bl.lead_id = $3 OR bl.contact_id IN (SELECT ce.contact_id FROM contact_email ce
		                  WHERE ce.email = ANY($4) AND ce.archived_at IS NULL)))
		   AND NOT `+reopenedAfterAnswerSQL("t")+`
		 ORDER BY t.id FOR UPDATE OF t`, mail, s.now(), lead, storekit.EmailLookups(*counterparty))
	if err != nil {
		return err
	}
	if tasks, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID]); err != nil {
		return err
	}
	_, err = s.closeAnsweredTasksTx(ctx, tx, mail, tasks, map[string]any{"ended_by": "buyer_reply"})
	return err
}
