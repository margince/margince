// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// BusinessReplyBrief carries the latest message and the current reader team’s claim.
type BusinessReplyBrief struct {
	Work         briefapi.BusinessReplyWork
	ClaimCurrent bool
}

// BusinessReplyBriefs reads the latest evidence through the task's live team and
// source audience gate. The activity remains the sole store of message text.
func (s *Store) BusinessReplyBriefs(ctx context.Context, tasks []commonapi.Activity) (map[ids.UUID]*BusinessReplyBrief, error) {
	var wanted []ids.UUID
	for _, task := range tasks {
		if isBusinessReply(task) {
			wanted = append(wanted, ids.UUID(task.Id))
		}
	}
	if len(wanted) == 0 {
		return map[ids.UUID]*BusinessReplyBrief{}, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]*BusinessReplyBrief, len(wanted))
	err := s.tx(ctx, func(tx pgx.Tx) error {
		phoneMasked, err := auth.MasksAnyRowOf(ctx, "contact", "phone")
		if err != nil {
			return err
		}
		phonesMasked, err := auth.MasksAnyRowOf(ctx, "contact", "phones")
		if err != nil {
			return err
		}
		var args []any
		arg := func(value any) int {
			args = append(args, value)
			return len(args)
		}
		wantedPos, phonePos := arg(wanted), arg(!phoneMasked && !phonesMasked)
		readable, err := auth.ActivityContentClause(ctx, "task", arg)
		if err != nil {
			return err
		}
		messageReadable, err := auth.ActivityMessageContentClause(ctx, "chat", arg)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT task.id, chat.channel_provider, account.channel_label,
			chat.occurred_at, chat.thread_key, left(chat.body, 240),
			CASE WHEN $%d AND chat.channel_provider = 'whatsapp' AND EXISTS (
				SELECT 1 FROM activity_link filing
				JOIN contact_channel_identity identity ON identity.contact_id = filing.contact_id
				WHERE filing.activity_id = chat.id AND identity.archived_at IS NULL
				  AND identity.provider = 'whatsapp' AND identity.account_scope = ''
				  AND identity.channel_user_id = split_part(chat.thread_key, ':', 4)
				  AND identity.channel_user_id ~ '^[1-9][0-9]{5,14}$'
			) THEN 'https://wa.me/' || split_part(chat.thread_key, ':', 4) END, (%s)
		  FROM activity task
		  JOIN activity chat ON chat.id = task.source_activity_id
		  JOIN channel_connection account ON account.id = task.business_chat_link_id
		  WHERE task.id = ANY($%d) AND task.archived_at IS NULL AND NOT task.is_done AND (%s) AND (%s)`, phonePos, businessReplyReaderSQL(replyTaskAlias, "task.assignee_id"), wantedPos, readable, messageReadable), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			var result BusinessReplyBrief
			brief := &result.Work
			if err := rows.Scan(&id, &brief.Provider, &brief.Account, &brief.ReceivedAt, &brief.ThreadKey, &brief.Preview, &brief.NativeUrl, &result.ClaimCurrent); err != nil {
				return err
			}
			out[id] = &result
		}
		return rows.Err()
	})
	// A task row carries the reply its reader may send; the brief offers the same one.
	for _, task := range tasks {
		if brief := out[ids.UUID(task.Id)]; brief != nil {
			brief.Work.Reply = task.BusinessReply
		}
	}
	return out, err
}
