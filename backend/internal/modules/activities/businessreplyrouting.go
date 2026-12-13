// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// BusinessReply is an open reply task nobody holds yet, as a business
// account's conversation plan hands it out.
type BusinessReply struct {
	Task, Message ids.UUID
	Version       int64
	ReceivedAt    time.Time
	// Provider is the network the customer wrote on, whose reply window bounds the due date.
	Provider string
	// Contact is the customer the task is filed on first, zero when none.
	Contact ids.UUID
}

// BusinessReplyAccount is the business account whose conversation a reply task
// answers, or zero for any other activity. Waiting says the task is open and
// nobody holds it yet.
func (s *Store) BusinessReplyAccount(ctx context.Context, task ids.UUID) (account ids.UUID, waiting bool, err error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return ids.Nil, false, err
	}
	var link *ids.UUID
	err = s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT business_chat_link_id, NOT is_done AND assignee_id IS NULL FROM activity
			WHERE id = @reply_task AND kind = 'task' AND archived_at IS NULL
			  AND source_system = '`+provenance.BusinessReplyTaskSource+`'`,
			pgx.StrictNamedArgs{replyTaskArg: task}).Scan(&link, &waiting)
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && link == nil {
		return ids.Nil, false, nil
	}
	if err != nil {
		return ids.Nil, false, fmt.Errorf("activities: reading a reply task's account: %w", err)
	}
	return *link, waiting, nil
}

// LockBusinessReplyTx takes the account lock SettleBusinessChat takes, so the
// plans of one account hand out work one at a time, then locks the task. It
// reports false when the task is no longer open, held by nobody, and of account.
func (s *Store) LockBusinessReplyTx(ctx context.Context, tx pgx.Tx, account, task ids.UUID) (BusinessReply, bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return BusinessReply{}, false, err
	}
	if err := storekit.WaitThreadKeysTx(ctx, tx, []string{businessReplyLockKey(account)}); err != nil {
		return BusinessReply{}, false, err
	}
	reply := BusinessReply{Task: task}
	var contact *ids.UUID
	err := tx.QueryRow(ctx, `SELECT task.version, source.id, source.occurred_at, coalesce(source.channel_provider, ''), customer.contact_id
		FROM activity task JOIN activity source ON source.id = task.source_activity_id
		LEFT JOIN LATERAL (SELECT filing.contact_id FROM activity_link filing
		   WHERE filing.activity_id = task.id AND filing.contact_id IS NOT NULL
		   ORDER BY filing.created_at, filing.contact_id LIMIT 1) customer ON true
		WHERE task.id = @reply_task AND task.business_chat_link_id = @chat_link AND task.kind = 'task'
		  AND task.source_system = '`+provenance.BusinessReplyTaskSource+`'
		  AND NOT task.is_done AND task.archived_at IS NULL AND task.assignee_id IS NULL
		FOR UPDATE OF task`,
		pgx.StrictNamedArgs{replyTaskArg: task, businessChatLinkArg: account}).
		Scan(&reply.Version, &reply.Message, &reply.ReceivedAt, &reply.Provider, &contact)
	if errors.Is(err, pgx.ErrNoRows) {
		return BusinessReply{}, false, nil
	}
	if err != nil {
		return BusinessReply{}, false, fmt.Errorf("activities: locking a reply task to hand out: %w", err)
	}
	if contact != nil {
		reply.Contact = *contact
	}
	return reply, true, nil
}

// BusinessReplyTakersTx answers which candidates may take a reply task. A taker
// is a live colleague who can hold work, reads the task's account and can read
// its message. So a hand-out never widens who reads. Each one maps to the
// number of open reply tasks of the account they already hold.
func (s *Store) BusinessReplyTakersTx(ctx context.Context, tx pgx.Tx, reply BusinessReply, candidates []ids.UUID) (map[ids.UUID]int, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT taker.id, (SELECT count(*) FROM activity held
		    WHERE held.business_chat_link_id = task.business_chat_link_id AND held.assignee_id = taker.id
		      AND held.kind = 'task' AND held.source_system = '`+provenance.BusinessReplyTaskSource+`'
		      AND NOT held.is_done AND held.archived_at IS NULL)
		FROM app_user taker, activity task, activity msg
		WHERE taker.id = ANY(@candidates) AND task.id = @reply_task AND msg.id = @reply_message
		  AND `+auth.AssigneeEligibleSQL("taker")+`
		  AND `+businessReplyReaderSQL(replyTaskAlias, "taker.id")+`
		  AND `+auth.SeatMayReadMailSQL("msg", "taker.id")+` AND msg.archived_at IS NULL`,
		pgx.StrictNamedArgs{"candidates": candidates, replyTaskArg: reply.Task, "reply_message": reply.Message})
	if err != nil {
		return nil, fmt.Errorf("activities: reading who may take a reply task: %w", err)
	}
	takers := map[ids.UUID]int{}
	for rows.Next() {
		var id ids.UUID
		var held int
		if err := rows.Scan(&id, &held); err != nil {
			return nil, err
		}
		takers[id] = held
	}
	return takers, rows.Err()
}

// AssignBusinessReplyTx gives a locked reply task its holder and due date. The
// caller is the system acting for the account's plan, not a colleague passing
// the task on. A timed due date also reminds the holder when it comes, as any
// timed task does.
func (s *Store) AssignBusinessReplyTx(ctx context.Context, tx pgx.Tx, reply BusinessReply, holder ids.UUID, due time.Time, timed bool) error {
	_, err := updateActivityInTx(ctx, tx, ids.From[ids.ActivityKind](reply.Task), UpdateActivityInput{
		AssigneeID: new(ids.From[ids.UserKind](holder)), DueAt: &due, DueHasTime: &timed, IfVersion: &reply.Version, handsOutReply: true,
	})
	return err
}
