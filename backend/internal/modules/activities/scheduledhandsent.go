// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HeldSentByHand holds a message whose author sent a copy from their own mailbox
// after it was scheduled. They decide whether this one goes too.
const HeldSentByHand = deliveryreason.SentByHand

// HandSentMatch is one message a captured copy repeats.
type HandSentMatch struct {
	ID ids.UUID
	// Waiting is false for a message already held, which goes nowhere until its author acts.
	Waiting bool
	// Settled is true once this copy, or one sent later, was noted or answered here.
	Settled bool
}

// The payload's recipients hold the Cc and Bcc addresses too (ToRecipients).
const scheduledToSQL = `(SELECT jsonb_agg(value) FROM jsonb_array_elements_text(jsonb_path_query_array(ss.payload, '$.recipients[*]')) AS value
   WHERE lower(btrim(value)) NOT IN (SELECT lower(btrim(copied)) FROM jsonb_array_elements_text(
     jsonb_path_query_array(ss.payload, '$.cc[*]') || jsonb_path_query_array(ss.payload, '$.bcc[*]')) AS copied))`

const settledByCopySQL = `coalesce(greatest(ss.sent_by_hand_at, ss.sent_by_hand_reviewed_at) >= @copy_sent_at, false)`

var repeatedScheduledSendsSQL = `
	SELECT ss.id, ss.status = 'scheduled', ` + settledByCopySQL + `
	  FROM scheduled_send ss
	 WHERE (ss.status IN ('scheduled','held') OR ` + settledByCopySQL + `)
	   AND ss.scheduled_by = @copy_seat AND ss.payload_version = @mail
	   AND coalesce(ss.payload->>'from_connection', '') IN ('', @copy_connection::uuid::text)
	   AND @copy_sent_at > ss.created_at
	   AND ` + handsent.Message{
	Subject: "ss.payload->>'subject'", To: scheduledToSQL, Cc: "ss.payload->'cc'", Bcc: "ss.payload->'bcc'",
}.RepeatsSQL() + `
	 ORDER BY ss.id FOR UPDATE OF ss`

// HandSentMatchesTx locks and names the author's messages the captured copy
// repeats: those that have not fired, and any it already settled.
func (s *Store) HandSentMatchesTx(ctx context.Context, tx pgx.Tx, sentCopy handsent.Copy) ([]HandSentMatch, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	args, err := sentCopy.Args()
	if err != nil {
		return nil, err
	}
	args["mail"] = payloadVersionCurrent
	rows, err := tx.Query(ctx, repeatedScheduledSendsSQL, args)
	if err != nil {
		return nil, fmt.Errorf("scheduled send: matching a hand-sent copy: %w", err)
	}
	matches, err := pgx.CollectRows(rows, pgx.RowToStructByPos[HandSentMatch])
	if err != nil {
		return nil, fmt.Errorf("scheduled send: reading hand-sent matches: %w", err)
	}
	return matches, nil
}

// HoldHandSentTx holds the waiting message a captured copy repeats. One already
// held is asked about when it next comes due; "Send anyway" sends without asking.
func (s *Store) HoldHandSentTx(ctx context.Context, tx pgx.Tx, match HandSentMatch, sentCopy handsent.Copy) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE scheduled_send
		   SET sent_by_hand_at = greatest(@sent_at::timestamptz, sent_by_hand_at)
		 WHERE id = @id AND status IN ('scheduled','held')`,
		pgx.NamedArgs{"id": match.ID, "sent_at": sentCopy.SentAt})
	if err != nil {
		return fmt.Errorf("scheduled send: noting a hand-sent copy: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("scheduled send: %s was no longer open when its hand-sent copy was noted", match.ID)
	}
	if !match.Waiting {
		return nil
	}
	return s.holdInTx(ctx, tx, match.ID, HeldSentByHand)
}
