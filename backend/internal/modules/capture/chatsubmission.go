// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// quotesClarification says a member's message quotes the account's own words, a
// question about their forwards or an answer to them, and so is no submission.
func (s *Sink) quotesClarification(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	if msg.ReplyToID == "" {
		return false, nil
	}
	var asked []askedMessage
	var notice bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		member, found, err := s.members.MemberOf(ctx, tx, binding.Provider, binding.AccountScope, msg.Counterparty.UserID)
		if err != nil || !found {
			return err
		}
		if asked, err = askedMessagesTx(ctx, tx, member, binding, msg); err != nil {
			return err
		}
		notice, err = isNoticeTx(ctx, tx, binding, msg, msg.ReplyToID)
		return err
	})
	if err != nil {
		return false, err
	}
	quoted := clarifyMessageKey(binding.Provider, chatKeys(binding, msg).ThreadKey, msg.ReplyToID)
	_, known, _ := answeredBatch(asked, quoted, msg.ReplyToID)
	return known || notice, nil
}

// A known refusal may be retried after repair. An uncertain send keeps its
// claim, because repeating it could deliver the same question twice.
func rearmClarificationQuestionsTx(ctx context.Context, tx pgx.Tx, connection ids.UUID) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE raw_capture r SET ask_attempts=0, ask_next_at=greatest(coalesce(ask_next_at, now()), now())
 FROM activity a WHERE a.raw_capture_id=r.id AND r.held_connection IN
 (SELECT id FROM channel_connection WHERE (id=@connection OR parent_connection_id=@connection) AND status='connected' AND archived_at IS NULL)
 AND r.ask_sent_at IS NULL AND r.ask_claimed_at IS NULL AND r.ask_attempts>0 AND `+pendingforward.Predicate("a"), pgx.NamedArgs{sqlArgConnection: connection})
	return tag.RowsAffected(), err
}
