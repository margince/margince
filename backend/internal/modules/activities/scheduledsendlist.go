// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ScheduledSendFilter narrows the caller's list. The zero value lists everything.
type ScheduledSendFilter struct {
	Status string
	// OpenOnly leaves out finished messages.
	OpenOnly bool
	// ActivityID keeps the message that produced this sent copy. Nil keeps all.
	ActivityID *ids.UUID
}

// scheduledSendFinishedSQL holds for a message sent, deleted, sent by hand or stopped for
// privacy. "Send it anyway" reopens a hand-sent one. It is never null, so its negation keeps the rest.
var scheduledSendFinishedSQL = `((` + scheduledSendStatusExpr + `) IN ('` + ScheduledStatusSent + `', '` + ScheduledStatusCancelled + `')
	OR COALESCE(` + deliveryStateSQL + ` IN ('` + deliveryStateSentByHand + `', '` + deliveryStatePrivacyStopped + `'), false))`

// scheduledSendClosedSQL is when a finished message closed. ClosedAt is the
// same moment on a row already read.
const scheduledSendClosedSQL = `COALESCE(` + deliverySentAtSQL + `, scheduled_send.updated_at)`

// ClosedAt is when a finished message closed: the provider's receipt, else the
// row's last change.
func (message ScheduledSend) ClosedAt() time.Time {
	if message.SentAt != nil {
		return *message.SentAt
	}
	return message.UpdatedAt
}

// ListScheduledSends returns the caller's own messages, soonest first.
func (s *Store) ListScheduledSends(ctx context.Context, filter ScheduledSendFilter) ([]ScheduledSend, error) {
	return s.readScheduledSends(ctx, func(arg func(any) int) ([]string, string) {
		var where []string
		if filter.Status != "" {
			where = append(where, fmt.Sprintf("(%s) = $%d", scheduledSendStatusExpr, arg(filter.Status)))
		}
		if filter.OpenOnly {
			where = append(where, "NOT "+scheduledSendFinishedSQL)
		}
		if filter.ActivityID != nil {
			where = append(where, fmt.Sprintf("%s = $%d", deliveryActivitySQL, arg(*filter.ActivityID)))
		}
		return where, "ORDER BY scheduled_at ASC, id"
	})
}

const scheduledHistoryScope = "scheduled_send_history"

// ScheduledSendHistory returns one page of the caller's finished messages, the
// last closed first. An untimed one counts only when its delivery gave up.
func (s *Store) ScheduledSendHistory(ctx context.Context, cursor *string, limit *int) ([]ScheduledSend, storekit.Page, error) {
	var after *storekit.Cursor
	if cursor != nil && *cursor != "" {
		position, err := storekit.DecodeCursor(scheduledHistoryScope, *cursor)
		if err != nil {
			return nil, storekit.Page{}, err
		}
		after = &position
	}
	size := storekit.ClampLimit(limit)
	rows, err := s.readScheduledSends(ctx, func(arg func(any) int) ([]string, string) {
		where := []string{"(NOT born_held OR " + deliveryGaveUpSQL + ")", scheduledSendFinishedSQL}
		if after != nil {
			where = append(where, fmt.Sprintf("(%s, id) < ($%d, $%d)", scheduledSendClosedSQL, arg(after.CreatedAt), arg(after.ID)))
		}
		return where, fmt.Sprintf("ORDER BY %s DESC, id DESC LIMIT $%d", scheduledSendClosedSQL, arg(size+1))
	})
	if err != nil || len(rows) <= size {
		return rows, storekit.Page{}, err
	}
	rows = rows[:size]
	last := rows[size-1]
	next, err := storekit.EncodeCursor(scheduledHistoryScope, last.ClosedAt(), last.ID)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	return rows, storekit.Page{HasMore: true, NextCursor: next}, nil
}

// readScheduledSends reads the caller's own messages in one statement. narrow
// answers the terms to add and the order, and binds through arg.
func (s *Store) readScheduledSends(
	ctx context.Context, narrow func(arg func(any) int) (where []string, tail string),
) ([]ScheduledSend, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	// The surrounding transaction only requires a workspace; this predicate is
	// what narrows the read to the author.
	own, err := ScheduledSendReadableSQL(ctx, "scheduled_send", arg)
	if err != nil {
		return nil, err
	}
	columns, err := scheduledSendColumns(ctx, arg)
	if err != nil {
		return nil, err
	}
	where, tail := narrow(arg)
	query := "SELECT" + columns + `
		  FROM scheduled_send
		 WHERE ` + strings.Join(append([]string{own}, where...), " AND ") + `
		 ` + tail
	var out []ScheduledSend
	err = s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("scheduled send: listing: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			row, err := scanScheduledSend(rows)
			if err != nil {
				return err
			}
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("scheduled send: reading the list: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.stampReviews(ctx, out)
	s.stampLadder(out)
	return out, nil
}
