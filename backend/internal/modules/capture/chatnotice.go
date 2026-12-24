// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The short answer a member is owed for each message to a company chat account.
// The ingest notes it when the message is used up, and the sweep sends it.

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

type chatNoticeKind string

const (
	// noticeConfirmed: the member's code confirmed their account.
	noticeConfirmed chatNoticeKind = "confirmed"
	// noticeFiled: the message filed what it names.
	noticeFiled chatNoticeKind = "filed"
	// noticeSettled: the message answers a question that had its answer already.
	noticeSettled chatNoticeKind = "settled"
	// noticeGuide: the message did nothing, so the member is told how to file one.
	noticeGuide chatNoticeKind = "guide"
)

// A member's app may answer the guide by itself, and WhatsApp marks no such
// message. So one member on one account is owed at most guideLimit in guideWindow.
const (
	guideLimit  = 3
	guideWindow = time.Hour
)

// owedNotice is the answer one message earned. forward is the message it is
// about, zero for one that names no record.
type owedNotice struct {
	member  ids.UUID
	kind    chatNoticeKind
	forward ids.UUID
}

// noteNoticeTx records the answer owed for msg, once however often it arrives. An
// automatic message is owed none, or two such accounts would answer each other.
func noteNoticeTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, owed owedNotice) error {
	if owed.member.IsZero() || msg.SentAutomatically || msg.Direction != connector.DirectionInbound || binding.Ownership != connector.ChatOwnedByWorkspace {
		return nil
	}
	keys := chatKeys(binding, msg)
	if _, err := tx.Exec(ctx, `
		INSERT INTO capture_chat_notice (member_id, connection_id, channel_provider, kind, activity_id, chat_hash, event_hash, written_at)
		SELECT @member::uuid, @connection::uuid, @provider::text, @kind::text, @forward::uuid, @chat::bytea, @event::bytea, @written::timestamptz
		 WHERE @kind::text <> @guide::text OR @guide_limit > (SELECT count(*) FROM capture_chat_notice told
		       WHERE told.member_id = @member AND told.connection_id IS NOT DISTINCT FROM @connection AND told.kind = @guide
		         AND told.created_at > now() - make_interval(secs => @guide_window))
		ON CONFLICT (connection_id, event_hash) DO NOTHING`, pgx.StrictNamedArgs{
		"member": owed.member, sqlArgConnection: nullable(binding.Connection), "provider": binding.Provider, "kind": owed.kind,
		"forward": nullable(owed.forward), "chat": hashChatKey(keys.ThreadKey), "event": hashChatKey(binding.Provider + ":" + keys.SourceID),
		"written": msg.OccurredAt, "guide": noticeGuide, "guide_limit": guideLimit, "guide_window": guideWindow.Seconds(),
	}); err != nil {
		return fmt.Errorf("capture: noting the answer a member is owed: %w", err)
	}
	return nil
}

// hashChatKey stands for a chat or message key, which holds the member's own
// account number, where only equality is asked.
func hashChatKey(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

// isNoticeTx says a message id in this chat is one of the account's own answers.
func isNoticeTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, messageID string) (bool, error) {
	var notice bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM capture_chat_notice
		WHERE connection_id IS NOT DISTINCT FROM @connection AND chat_hash = @chat AND message_id = @message)`, pgx.StrictNamedArgs{
		sqlArgConnection: nullable(binding.Connection), "chat": hashChatKey(chatKeys(binding, msg).ThreadKey), "message": chatMessageID(binding.Provider, messageID),
	}).Scan(&notice); err != nil {
		return false, fmt.Errorf("capture: looking for the answer a message copies or quotes: %w", err)
	}
	return notice, nil
}

// answerOwnTextTx decides what a member's own words get: one hint when a question
// waits for their answer, or else a word on how to file a message.
func answerOwnTextTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID) error {
	var waits bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM raw_capture r JOIN activity a ON a.raw_capture_id = r.id
		 WHERE r.held_by = $1 AND r.held_connection IS NOT DISTINCT FROM $2
		   AND (r.ask_sent_at IS NOT NULL OR r.ask_claimed_at IS NOT NULL) AND `+pendingforward.Predicate("a")+`)`,
		member, nullable(binding.Connection)).Scan(&waits); err != nil {
		return fmt.Errorf("capture: asking whether a question waits for its answer: %w", err)
	}
	if waits {
		return noteHintOwedTx(ctx, tx, member, binding.Connection)
	}
	return noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeGuide})
}

// noteAnswerTx records what became of an answer meant for batch. One that names
// someone no record may be made for leaves ensured unfiled, and gets the hint.
func noteAnswerTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID, batch []askedMessage, ensured []ids.UUID) error {
	if len(ensured) == 0 {
		return noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeSettled, forward: batch[0].activity})
	}
	var filed *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT (SELECT l.activity_id FROM activity_link l WHERE l.activity_id = ANY($1) ORDER BY l.activity_id LIMIT 1)`,
		ensured).Scan(&filed); err != nil {
		return fmt.Errorf("capture: reading whether an answer filed its messages: %w", err)
	}
	if filed == nil {
		return noteHintOwedTx(ctx, tx, member, binding.Connection)
	}
	return noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeFiled, forward: *filed})
}

// forwardNoticer is implemented by a Sink that answers a member's forward that no
// question will be asked about.
type forwardNoticer interface {
	NoteForward(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member, forward ids.UUID, held bool) error
}

// NoteForward records the answer to a forward whose author the network named. One
// from a customer is filed. One from a colleague is no customer's message.
func (s *Sink) NoteForward(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member, forward ids.UUID, held bool) error {
	owed := owedNotice{member: member, kind: noticeFiled, forward: forward}
	if held {
		owed = owedNotice{member: member, kind: noticeGuide}
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error { return noteNoticeTx(ctx, tx, binding, msg, owed) })
}
