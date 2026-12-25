// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The short answer a member is owed for each message to a company chat account.
// The ingest notes it when the message is used up, and the sweep sends it.

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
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
	// noticePick: the answer named none of several sets. The follow-up lists them.
	noticePick chatNoticeKind = "pick"
)

// An app may reply to these by itself, and WhatsApp marks no such message. So a
// member on one account is owed at most repeatLimit of each kind in repeatWindow.
const (
	repeatLimit  = 3
	repeatWindow = time.Hour
)

var repeatableNotices = []chatNoticeKind{noticeGuide, noticeSettled, noticePick}

// owedNotice is the answer one message earned. forward is the message it is
// about, zero for one that names no record.
type owedNotice struct {
	member  ids.UUID
	kind    chatNoticeKind
	forward ids.UUID
}

// noteNoticeTx records the answer owed for msg, once however often it arrives. An
// automatic message is owed none. It reports whether an answer was recorded.
func noteNoticeTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, owed owedNotice) (bool, error) {
	if owed.member.IsZero() || msg.SentAutomatically || msg.Direction != connector.DirectionInbound || binding.Ownership != connector.ChatOwnedByWorkspace {
		return false, nil
	}
	keys := chatKeys(binding, msg)
	// A pick is claimed at once: the follow-up carries it, never the notice sweep.
	tag, err := tx.Exec(ctx, `
		INSERT INTO capture_chat_notice (member_id, connection_id, channel_provider, kind, activity_id, chat_hash, event_hash, written_at, claimed_at)
		SELECT @member::uuid, @connection::uuid, @provider::text, @kind::text, @forward::uuid, @chat::bytea, @event::bytea, @written::timestamptz,
		       CASE WHEN @kind::text = @pick::text THEN now() END
		 WHERE NOT @repeatable::boolean OR @repeat_limit > (SELECT count(*) FROM capture_chat_notice told
		       WHERE told.member_id = @member AND told.connection_id IS NOT DISTINCT FROM @connection AND told.kind = @kind
		         AND told.created_at > now() - make_interval(secs => @repeat_window))
		ON CONFLICT (connection_id, event_hash) DO NOTHING`, pgx.StrictNamedArgs{
		"member": owed.member, sqlArgConnection: nullable(binding.Connection), sqlArgProvider: binding.Provider, auditKeyKind: owed.kind,
		"forward": nullable(owed.forward), sqlArgChat: hashChatKey(keys.ThreadKey), "event": hashChatKey(binding.Provider + ":" + keys.SourceID),
		"written": msg.OccurredAt, "pick": noticePick, "repeatable": slices.Contains(repeatableNotices, owed.kind),
		"repeat_limit": repeatLimit, "repeat_window": repeatWindow.Seconds(),
	})
	if err != nil {
		return false, fmt.Errorf("capture: noting the answer a member is owed: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// hashChatKey stands for a chat or message key where only equality is asked. The
// key holds the member's own account number, so its hash is still personal data.
func hashChatKey(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

// isNoticeTx says a message id in this chat is one of the account's own answers.
func isNoticeTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, messageID string) (bool, error) {
	var notice bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM capture_chat_notice
		WHERE connection_id IS NOT DISTINCT FROM @connection AND chat_hash = @chat AND message_id = @notice_id)`, pgx.StrictNamedArgs{
		sqlArgConnection: nullable(binding.Connection), sqlArgChat: hashChatKey(chatKeys(binding, msg).ThreadKey), "notice_id": chatMessageID(binding.Provider, messageID),
	}).Scan(&notice); err != nil {
		return false, fmt.Errorf("capture: looking for the answer a message copies or quotes: %w", err)
	}
	return notice, nil
}

// answerOwnTextTx decides what a member's own words get. A waiting question gets
// its hint. Words before a question still to come get nothing: it is the answer.
func answerOwnTextTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID) error {
	var asked, askable bool
	closed := pastReplyWindowSQL(binding.Provider, "a.occurred_at") // occurred_at raw: a reply window runs from the message's own instant
	if err := tx.QueryRow(ctx, `SELECT coalesce(bool_or(r.ask_sent_at IS NOT NULL OR r.ask_claimed_at IS NOT NULL), false),
		       coalesce(bool_or(r.ask_attempts < $3 AND NOT `+closed+`), false)
		  FROM raw_capture r JOIN activity a ON a.raw_capture_id = r.id
		 WHERE r.held_by = $1 AND r.held_connection IS NOT DISTINCT FROM $2 AND `+pendingforward.Predicate("a"),
		member, nullable(binding.Connection), clarifyMaxAttempts).Scan(&asked, &askable); err != nil {
		return fmt.Errorf("capture: asking which forwards of a member wait: %w", err)
	}
	if asked {
		_, err := noteHintOwedTx(ctx, tx, member, binding.Connection)
		return err
	}
	if askable {
		return nil
	}
	_, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeGuide})
	return err
}

// noteUnusableAnswerTx answers a card or number no record may be made for. The
// set's one hint goes first, and the guide once that hint is spent.
func noteUnusableAnswerTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID) error {
	hinted, err := noteHintOwedTx(ctx, tx, member, binding.Connection)
	if err != nil || hinted {
		return err
	}
	_, err = noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeGuide})
	return err
}

// noteAnswerTx records what became of an answer meant for batch. One that names
// someone no record may be made for leaves ensured unfiled.
func noteAnswerTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID, batch []askedMessage, ensured []ids.UUID) error {
	owed := owedNotice{member: member, kind: noticeSettled, forward: batch[0].activity}
	if len(ensured) > 0 {
		var filed *ids.UUID
		if err := tx.QueryRow(ctx, `SELECT (SELECT l.activity_id FROM activity_link l WHERE l.activity_id = ANY($1) ORDER BY l.activity_id LIMIT 1)`,
			ensured).Scan(&filed); err != nil {
			return fmt.Errorf("capture: reading whether an answer filed its messages: %w", err)
		}
		if filed == nil {
			return noteUnusableAnswerTx(ctx, tx, binding, msg, member)
		}
		owed.kind, owed.forward = noticeFiled, *filed
	}
	_, err := noteNoticeTx(ctx, tx, binding, msg, owed)
	return err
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
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := noteNoticeTx(ctx, tx, binding, msg, owed)
		return err
	})
}
