// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	businessReplySourceArg = "reply_source"
	businessChatLinkArg    = "chat_link"
	businessChatKeysArg    = "customer_keys"
	businessReplyActor     = "system:business-chat-reply"
)

type businessChatMessage struct {
	link, id  ids.UUID
	keys      []string
	direction string
	at        time.Time
}

type businessChatTask struct {
	ID, Source      ids.UUID
	At              time.Time
	ClosedAt        *time.Time
	Version         int64
	Done, Protected bool
}

func (s *Store) SettleBusinessChat(ctx context.Context, link, message ids.UUID) error {
	return s.recordBusinessReply(ctx, &link, message, time.Time{})
}

// SettleSentBusinessReply answers only questions already visible when it was written.
// Its delivery timestamp records when the answer actually went out.
func (s *Store) SettleSentBusinessReply(ctx context.Context, reply ids.ActivityID, sentAt time.Time) error {
	return s.recordBusinessReply(ctx, nil, reply.UUID, sentAt)
}

func (s *Store) recordBusinessReply(ctx context.Context, link *ids.UUID, message ids.UUID, sentAt time.Time) error {
	ctx = principal.SystemActing(ctx, businessReplyActor)
	return s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		bounced, _, err := lockDeliveryTx(ctx, tx, ids.From[ids.ActivityKind](message))
		if err != nil || bounced {
			return err
		}
		_, err = s.settleBusinessChatTx(ctx, tx, link, message, sentAt, false)
		return err
	})
}

func (s *Store) settleBusinessChatTx(ctx context.Context, tx pgx.Tx, link *ids.UUID, message ids.UUID, sentAt time.Time, bounced bool) (int, error) {
	msg := businessChatMessage{id: message}
	// A disconnect closes the account's work. Don't reopen it behind the disconnect.
	err := tx.QueryRow(ctx, `SELECT msg.business_chat_link_id, msg.business_chat_customer_keys, msg.direction, msg.occurred_at
 FROM activity msg JOIN channel_connection account ON account.id=msg.business_chat_link_id
 WHERE msg.id=@id AND msg.kind='message' AND cardinality(msg.business_chat_customer_keys)>0 AND (@chat_link::uuid IS NULL OR account.id=@chat_link)
 AND msg.created_at>=coalesce(account.approved_at,account.created_at)
 AND msg.archived_at IS NULL AND msg.restricted_at IS NULL
 AND ((msg.direction='inbound' AND @chat_link::uuid IS NOT NULL AND NOT msg.sender_is_machine) OR @bounce OR (`+deliveredOutreachSQL("msg")+`))
 AND account.archived_at IS NULL AND account.status IN ('connected','reauth_required') FOR SHARE OF account`,
		pgx.StrictNamedArgs{"id": message, businessChatLinkArg: link, "bounce": bounced}).Scan(&msg.link, &msg.keys, &msg.direction, &msg.at)
	if errors.Is(err, pgx.ErrNoRows) {
		slog.DebugContext(ctx, "Reply work unchanged", "reason", "no live conversation or verified delivery")
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if err := storekit.WaitThreadKeysTx(ctx, tx, []string{businessReplyLockKey(msg.link)}); err != nil {
		return 0, err
	}
	tasks, err := loadBusinessChatTasks(ctx, tx, &msg)
	if err != nil {
		return 0, err
	}
	var task businessChatTask
	if len(tasks) > 0 {
		task = tasks[0]
		if (len(tasks) > 1 && !tasks[1].Done) || task.Protected {
			slog.DebugContext(ctx, "Reply work unchanged", "reason", "competing tasks or a manual reopen")
			return 0, nil
		}
	}
	return s.advanceBusinessChatTx(ctx, tx, msg, task, sentAt, bounced)
}

func (s *Store) advanceBusinessChatTx(ctx context.Context, tx pgx.Tx, msg businessChatMessage, task businessChatTask, sentAt time.Time, bounced bool) (int, error) {
	message := msg.id
	switch {
	case bounced:
		if !task.Done {
			return 0, nil
		}
		msg.id, msg.at = task.Source, task.At
	case !task.ID.IsZero() && !msg.advances(task):
		return 0, nil
	case msg.direction == connector.DirectionOutbound:
		if task.ID.IsZero() || task.Done {
			return 0, nil
		}
		if sentAt.IsZero() {
			sentAt = msg.at
		}
		return s.completeAnswerTx(ctx, tx, ids.From[ids.ActivityKind](message), task.ID, UpdateActivityInput{doneAt: &sentAt, IfVersion: &task.Version})
	}
	answered, err := businessChatAnswered(ctx, tx, msg)
	if err != nil || answered {
		return 0, err
	}
	if bounced {
		return s.reopenTasksTx(ctx, tx, ids.From[ids.ActivityKind](message), func(args *schedulingArgs, proof ids.ActivityID) string {
			return answeredLastSQL("said.id=" + args.add(proof) + " AND task.id=" + args.add(task.ID))
		})
	}
	if task.ID.IsZero() || task.Done {
		return 0, s.openBusinessChatTask(ctx, tx, msg)
	}
	return 0, moveBusinessChatEvidence(ctx, tx, task, msg.id)
}

func (msg businessChatMessage) advances(task businessChatTask) bool {
	if task.ClosedAt != nil && msg.at.Before(*task.ClosedAt) {
		return false
	}
	return msg.at.After(task.At) || msg.at.Equal(task.At) && bytes.Compare(msg.id[:], task.Source[:]) > 0
}

func readBusinessCustomerAliases(ctx context.Context, tx pgx.Tx, msg *businessChatMessage) error {
	return tx.QueryRow(ctx, `SELECT coalesce(array_agg(DISTINCT key), @customer_keys::text[])
		FROM activity proof JOIN channel_connection account ON account.id=proof.business_chat_link_id
        CROSS JOIN LATERAL unnest(proof.business_chat_customer_keys) AS key
		WHERE proof.business_chat_link_id = @chat_link AND proof.kind = 'message'
		  AND proof.created_at>=coalesce(account.approved_at,account.created_at)
          AND proof.archived_at IS NULL AND proof.restricted_at IS NULL
		  AND proof.business_chat_customer_keys && @customer_keys`,
		pgx.StrictNamedArgs{businessChatLinkArg: msg.link, businessChatKeysArg: msg.keys}).Scan(&msg.keys)
}

// Two open tasks are enough to detect ambiguity. Otherwise the newest closed
// task is the watermark for delayed customer messages and bounced replies.
func loadBusinessChatTasks(ctx context.Context, tx pgx.Tx, msg *businessChatMessage) ([]businessChatTask, error) {
	if err := readBusinessCustomerAliases(ctx, tx, msg); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT task.id, task.source_activity_id, source.occurred_at,
 task.done_at, task.version, task.is_done, NOT task.is_done AND `+humanReopenedTaskSQL("task")+`
 FROM activity task JOIN activity source ON source.id=task.source_activity_id
 JOIN channel_connection account ON account.id=task.business_chat_link_id
 WHERE task.business_chat_link_id=@chat_link AND source.business_chat_link_id=account.id
 AND source.kind='message' AND source.direction='inbound' AND source.business_chat_customer_keys && @customer_keys
 AND source.created_at>=coalesce(account.approved_at,account.created_at)
 AND source.archived_at IS NULL AND source.restricted_at IS NULL
 AND task.kind='task' AND task.source_system=@reply_source AND task.archived_at IS NULL AND task.restricted_at IS NULL
 ORDER BY task.is_done,source.occurred_at DESC,source.id DESC LIMIT 2 FOR UPDATE OF task`,
		pgx.StrictNamedArgs{businessChatLinkArg: msg.link, businessChatKeysArg: msg.keys, businessReplySourceArg: provenance.BusinessReplyTaskSource})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[businessChatTask])
}

// replyWentSQL is "the customer has this message", for a chat reply and a mail
// answer alike. A message sent from Margince has it once the provider took it,
// even with the receipt lost. One captured from elsewhere has no delivery.
func replyWentSQL(response string) string {
	return `NOT EXISTS (SELECT 1 FROM comms_outbound delivery WHERE delivery.activity_id = ` + response + `.id
		AND (delivery.bounced_at IS NOT NULL OR (delivery.status <> 'sent' AND delivery.provider_message_id IS NULL)))`
}

func businessChatAnswered(ctx context.Context, tx pgx.Tx, msg businessChatMessage) (bool, error) {
	var answered bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM activity response JOIN channel_connection account ON account.id = response.business_chat_link_id
		WHERE response.business_chat_link_id = @chat_link AND response.business_chat_customer_keys && @customer_keys
		  AND response.kind = 'message' AND `+deliveredOutreachSQL("response")+`
		  AND response.archived_at IS NULL AND response.restricted_at IS NULL
		  AND response.created_at >= coalesce(account.approved_at, account.created_at)
		  AND (response.occurred_at, response.id) > (@at, @inbound))`,
		pgx.StrictNamedArgs{businessChatLinkArg: msg.link, businessChatKeysArg: msg.keys, "at": msg.at, "inbound": msg.id}).Scan(&answered)
	return answered, err
}

func (s *Store) openBusinessChatTask(ctx context.Context, tx pgx.Tx, msg businessChatMessage) error {
	if err := auth.Require(ctx, linkEntityContact, principal.ActionRead); err != nil {
		return err
	}
	var contact ids.UUID
	err := tx.QueryRow(ctx, `SELECT filing.contact_id FROM activity_link filing
		JOIN contact c ON c.id = filing.contact_id
		WHERE filing.activity_id = @message AND c.archived_at IS NULL
		ORDER BY filing.created_at, filing.contact_id LIMIT 1`,
		pgx.StrictNamedArgs{"message": msg.id}).Scan(&contact)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var links []ActivityLinkInput
	if !contact.IsZero() {
		links = []ActivityLinkInput{{EntityType: linkEntityContact, EntityID: contact}}
	}
	subject := systemtext.Literal("task.reply_to_business_chat")
	source := provenance.BusinessReplyTaskSource
	taskType := commonapi.TaskTypeReply
	_, _, err = s.LogActivityTx(ctx, tx, LogActivityInput{
		Kind: "task", Subject: &subject, TaskType: &taskType, Origin: OriginSystemNotice,
		SystemText:   &systemtext.Message{Subject: systemtext.Sentence("task.reply_to_business_chat")},
		SourceSystem: &source, SourceID: new(msg.id.String()), Source: source,
		SourceActivityID: &msg.id, businessChatLink: &msg.link,
		Links: links,
	})
	return err
}

func moveBusinessChatEvidence(ctx context.Context, tx pgx.Tx, task businessChatTask, message ids.UUID) error {
	patch := storekit.NewPatch()
	patch.Set(filterSourceActivityID, task.Source, message)
	if patch.Empty() {
		return nil
	}
	if err := patch.ApplyGuarded(ctx, tx, "activity", task.ID, &task.Version); err != nil {
		return err
	}
	audit, err := storekit.Audit(ctx, tx, "update", "activity", task.ID, patch.Before(), patch.After())
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, audit, task.ID, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{SourceActivityId: new(openapi_types.UUID(message))},
	})
}

// lockReplyConversation takes the account lock SettleBusinessChat takes, before
// a reopen locks its task. Reopens and new reply tasks of one account then run
// one at a time, so refuseReopenBesideOpenReply sees every open task.
func (in UpdateActivityInput) lockReplyConversation(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	if !in.onlyReopensTask() {
		return nil
	}
	var link *ids.UUID
	err := tx.QueryRow(ctx, `SELECT business_chat_link_id FROM activity
		WHERE id = @reply_task AND archived_at IS NULL AND source_system = '`+provenance.BusinessReplyTaskSource+`'`,
		pgx.StrictNamedArgs{replyTaskArg: id.UUID}).Scan(&link)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && link == nil {
		return nil
	}
	if err != nil {
		return err
	}
	return storekit.WaitThreadKeysTx(ctx, tx, []string{businessReplyLockKey(*link)})
}

func businessReplyLockKey(link ids.UUID) string { return "business-reply:" + link.String() }

// refuseReopenBesideOpenReply keeps one open reply task per conversation: a
// completed task reopens only while no other task of its conversation is open.
func refuseReopenBesideOpenReply(ctx context.Context, tx pgx.Tx, task ids.UUID) error {
	var msg businessChatMessage
	err := tx.QueryRow(ctx, `SELECT task.business_chat_link_id, source.business_chat_customer_keys
		FROM activity task JOIN activity source ON source.id = task.source_activity_id
		WHERE task.id = @reply_task AND task.archived_at IS NULL AND task.business_chat_link_id IS NOT NULL
		  AND source.business_chat_customer_keys IS NOT NULL AND source.archived_at IS NULL`,
		pgx.StrictNamedArgs{replyTaskArg: task}).Scan(&msg.link, &msg.keys)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	open, err := loadBusinessChatTasks(ctx, tx, &msg)
	for _, other := range open {
		if !other.Done && other.ID != task {
			return errReplyTaskConversationOpen
		}
	}
	return err
}

// CloseBusinessReplyWorkTx marks done, as the system, every open reply task of
// a business account that is about to stop being live. It runs before the
// account's row changes: the reply-task gate hides an ended account's work,
// from the system too. A task already hidden by its source message's hold
// stays as it is.
func (s *Store) CloseBusinessReplyWorkTx(ctx context.Context, tx pgx.Tx, account ids.UUID) error {
	// The closes keep the correlation of the change that ends the account.
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: businessReplyActor})
	rows, err := tx.Query(ctx, `SELECT id, version FROM activity
		WHERE business_chat_link_id = @chat_link AND kind = 'task' AND source_system = @reply_source
		  AND NOT is_done AND archived_at IS NULL
		ORDER BY id FOR UPDATE`,
		pgx.StrictNamedArgs{businessChatLinkArg: account, businessReplySourceArg: provenance.BusinessReplyTaskSource})
	if err != nil {
		return fmt.Errorf("activities: reading a business account's open reply tasks: %w", err)
	}
	open, err := pgx.CollectRows(rows, pgx.RowToStructByPos[openReplyTask])
	if err != nil {
		return fmt.Errorf("activities: reading a business account's open reply tasks: %w", err)
	}
	for _, task := range open {
		_, err := s.SetTaskDoneTx(ctx, tx, ids.From[ids.ActivityKind](task.ID), true, task.Version)
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
			return fmt.Errorf("activities: closing reply task %s: %w", task.ID, err)
		}
	}
	return nil
}

type openReplyTask struct {
	ID      ids.UUID
	Version int64
}
