// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// choiceReply is what a member's reply meets. That is the forwards waiting for a
// choice, whether the reply was answered already, and a filed set it quotes.
type choiceReply struct {
	member, settled ids.UUID
	waiting         []choiceForward
	used            bool
}

// readChoiceReply reads what a reply meets. A sender who is no member meets no
// waiting forward.
func (s *Sink) readChoiceReply(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (in choiceReply, err error) {
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		member, isMember, err := s.members.MemberOf(ctx, tx, binding.Provider, binding.AccountScope, msg.Counterparty.UserID)
		if err != nil || !isMember {
			return err
		}
		in.member = member
		if in.waiting, err = waitingChoicesTx(ctx, tx, member, binding, msg); err != nil || len(in.waiting) == 0 {
			return err
		}
		if in.used, err = replyUsedTx(ctx, tx, binding, msg); err != nil || in.used || msg.ReplyToID == "" || anyQuoted(in.waiting) {
			return err
		}
		in.settled, err = settledChoiceQuotedTx(ctx, tx, member, binding, msg)
		return err
	})
	return in, err
}

// replyUsedTx says the member's message was answered already, so a provider
// that delivers it again reaches no second batch.
func replyUsedTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM capture_chat_notice WHERE connection_id IS NOT DISTINCT FROM $1 AND event_hash = $2)`,
		nullable(binding.Connection), replyEventHash(binding, msg)).Scan(&used); err != nil {
		return false, fmt.Errorf("capture: asking whether a reply was answered already: %w", err)
	}
	return used, nil
}

// settledChoiceQuotedTx is the forward whose choice question the reply quotes,
// when that question's set no longer waits for a choice; zero otherwise.
func settledChoiceQuotedTx(ctx context.Context, tx pgx.Tx, member ids.UUID, binding connector.ChatBinding, msg connector.ChatMessage) (ids.UUID, error) {
	var forward ids.UUID
	err := tx.QueryRow(ctx, `SELECT activity_id FROM capture_chat_notice
		 WHERE member_id = @member AND connection_id IS NOT DISTINCT FROM @connection AND chat_hash = @chat
		   AND message_id = @quoted AND kind IN ('choose', 'rechoose') AND activity_id IS NOT NULL LIMIT 1`, pgx.StrictNamedArgs{
		sqlArgMember: member, sqlArgConnection: nullable(binding.Connection), sqlArgChat: hashChatKey(chatKeys(binding, msg).ThreadKey),
		"quoted": chatMessageID(binding.Provider, msg.ReplyToID),
	}).Scan(&forward)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, nil
	}
	if err != nil {
		return ids.Nil, fmt.Errorf("capture: reading the choice question a reply quotes: %w", err)
	}
	return forward, nil
}

// useUpSettledReply deletes a reply that answers no waiting batch. One to a
// filed set is told so, as a late answer is.
func (s *Sink) useUpSettledReply(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member, settled ids.UUID) error {
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if !settled.IsZero() {
			if _, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeSettled, forward: settled}); err != nil {
				return err
			}
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
}
