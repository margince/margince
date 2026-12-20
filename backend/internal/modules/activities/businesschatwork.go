// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	businessChatLinkArg = "chat_link"
	businessChatKeysArg = "customer_keys"
	businessReplyActor  = "system:business-chat-reply"
)

type businessChatMessage struct {
	link, id  ids.UUID
	keys      []string
	direction string
	at        time.Time
	// automatic is a message the provider sent on its own, such as an away
	// message; it answers nobody, so it closes no reply work.
	automatic bool
}

type businessChatTask struct {
	id, source ids.UUID
	at         time.Time
	closedAt   *time.Time
	version    int64
	done       bool
}

// SettleBusinessChat files reply work using the transport's own conversation
// and timestamps. The message marker excludes imports from before this feature.
func (s *Store) SettleBusinessChat(ctx context.Context, link, message ids.UUID) error {
	return s.settleBusinessChatAsOf(ctx, link, message, time.Time{})
}

// settleBusinessChatAsOf settles as of the message's own time, or as of sentAt
// when that is set. A reply staged earlier answers the customer when it goes.
func (s *Store) settleBusinessChatAsOf(ctx context.Context, link, message ids.UUID, sentAt time.Time) error {
	ctx = principal.SystemActing(ctx, businessReplyActor)
	return s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		msg := businessChatMessage{link: link, id: message}
		// The share lock waits out a disconnect in flight, which closes the
		// account's work, so no task opens after it on an account that ended.
		err := tx.QueryRow(ctx, `SELECT msg.business_chat_customer_keys, msg.direction, msg.occurred_at, msg.sender_is_machine
			FROM activity msg JOIN channel_connection account ON account.id = msg.business_chat_link_id
			WHERE msg.id = @id AND msg.business_chat_link_id = @chat_link AND msg.kind = 'message'
			  AND msg.created_at >= coalesce(account.approved_at, account.created_at)
			  AND msg.archived_at IS NULL AND msg.restricted_at IS NULL
			  AND account.archived_at IS NULL AND account.status IN ('connected', 'reauth_required')
			FOR SHARE OF account`,
			pgx.StrictNamedArgs{"id": message, businessChatLinkArg: link}).Scan(&msg.keys, &msg.direction, &msg.at, &msg.automatic)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// A mixed identifier event can join thread keys already seen alone.
		if err := storekit.WaitThreadKeysTx(ctx, tx, []string{businessReplyLockKey(link)}); err != nil {
			return err
		}
		if err := readBusinessCustomerAliases(ctx, tx, &msg); err != nil {
			return err
		}
		if !sentAt.IsZero() {
			msg.at = sentAt
		}
		return s.settleBusinessChatTx(ctx, tx, msg)
	})
}

func (s *Store) settleBusinessChatTx(ctx context.Context, tx pgx.Tx, msg businessChatMessage) error {
	task, err := s.latestBusinessChatTask(ctx, tx, msg)
	if err != nil {
		return err
	}
	if msg.direction == connector.DirectionOutbound {
		if msg.automatic || task.id.IsZero() || task.done || !msg.follows(task) {
			return nil
		}
		_, err := s.completeAnswerTx(ctx, tx, ids.From[ids.ActivityKind](msg.id), task.id, UpdateActivityInput{
			doneAt: &msg.at, IfVersion: &task.version,
		})
		return err
	}
	if msg.direction != connector.DirectionInbound || !msg.advances(task) {
		return nil
	}
	answer, err := businessChatAnswered(ctx, tx, msg)
	if err != nil || answer {
		return err
	}
	if task.id.IsZero() || task.done {
		return s.openBusinessChatTask(ctx, tx, msg)
	}
	return moveBusinessChatEvidence(ctx, tx, task, msg.id)
}

func (msg businessChatMessage) advances(task businessChatTask) bool {
	if task.id.IsZero() {
		return true
	}
	if task.closedAt != nil && msg.at.Before(*task.closedAt) {
		return false
	}
	return msg.follows(task)
}

func (msg businessChatMessage) follows(task businessChatTask) bool {
	return msg.at.After(task.at) || (msg.at.Equal(task.at) && bytes.Compare(msg.id[:], task.source[:]) > 0)
}

func readBusinessCustomerAliases(ctx context.Context, tx pgx.Tx, msg *businessChatMessage) error {
	return tx.QueryRow(ctx, `SELECT coalesce(array_agg(DISTINCT key), @customer_keys::text[])
		FROM activity proof CROSS JOIN LATERAL unnest(proof.business_chat_customer_keys) AS key
		WHERE proof.business_chat_link_id = @chat_link AND proof.kind = 'message'
		  AND proof.archived_at IS NULL AND proof.restricted_at IS NULL
		  AND proof.business_chat_customer_keys && @customer_keys`,
		pgx.StrictNamedArgs{businessChatLinkArg: msg.link, businessChatKeysArg: msg.keys}).Scan(&msg.keys)
}

func (s *Store) latestBusinessChatTask(ctx context.Context, tx pgx.Tx, msg businessChatMessage) (businessChatTask, error) {
	tasks, err := loadBusinessChatTasks(ctx, tx, msg, false)
	if err != nil {
		return businessChatTask{}, err
	}
	if len(tasks) == 0 {
		closed, err := loadBusinessChatTasks(ctx, tx, msg, true)
		if err != nil || len(closed) == 0 {
			return businessChatTask{}, err
		}
		return closed[0], nil
	}
	for _, redundant := range tasks[1:] {
		if _, err := s.SetTaskDoneTx(ctx, tx, ids.From[ids.ActivityKind](redundant.id), true, redundant.version); err != nil {
			return businessChatTask{}, err
		}
	}
	return tasks[0], nil
}

func loadBusinessChatTasks(ctx context.Context, tx pgx.Tx, msg businessChatMessage, done bool) ([]businessChatTask, error) {
	rows, err := tx.Query(ctx, `SELECT task.id, task.source_activity_id, source.occurred_at,
			task.done_at, task.version, task.is_done
		FROM activity task JOIN activity source ON source.id = task.source_activity_id
		JOIN channel_connection account ON account.id = task.business_chat_link_id
		WHERE task.business_chat_link_id = @chat_link AND source.business_chat_customer_keys && @customer_keys
		  AND source.created_at >= coalesce(account.approved_at, account.created_at)
		  AND task.kind = 'task' AND task.archived_at IS NULL AND task.is_done = @done
		ORDER BY source.occurred_at DESC, source.id DESC LIMIT CASE WHEN @done THEN 1 END FOR UPDATE OF task`,
		pgx.StrictNamedArgs{businessChatLinkArg: msg.link, businessChatKeysArg: msg.keys, "done": done})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (businessChatTask, error) {
		var task businessChatTask
		err := row.Scan(&task.id, &task.source, &task.at, &task.closedAt, &task.version, &task.done)
		return task, err
	})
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
		  AND `+relstrength.WeWroteSQL("response")+` AND response.kind = 'message' AND `+replyWentSQL("response")+`
		  AND NOT response.sender_is_machine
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
	taskType := crmcontracts.TaskTypeReply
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
	patch.Set(filterSourceActivityID, task.source, message)
	if patch.Empty() {
		return nil
	}
	if err := patch.ApplyGuarded(ctx, tx, "activity", task.id, &task.version); err != nil {
		return err
	}
	audit, err := storekit.Audit(ctx, tx, "update", "activity", task.id,
		map[string]any{filterSourceActivityID: task.source}, map[string]any{filterSourceActivityID: message})
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, audit, task.id, crmcontracts.PublicEventActivityUpdated{
		ChangedFields: crmcontracts.PublicEventActivityChangedFields{SourceActivityId: new(openapi_types.UUID(message))},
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
	if err := readBusinessCustomerAliases(ctx, tx, &msg); err != nil {
		return err
	}
	open, err := loadBusinessChatTasks(ctx, tx, msg, false)
	if err != nil {
		return err
	}
	for _, other := range open {
		if other.id != task {
			return errReplyTaskConversationOpen
		}
	}
	return nil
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
		pgx.StrictNamedArgs{businessChatLinkArg: account, "reply_source": provenance.BusinessReplyTaskSource})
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
