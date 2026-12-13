// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The planned next call attempt, found by who it is about. An out-of-office
// reply moves it to the day the buyer is back. The move uses the ordinary task
// update, so the version check, the audit row and the event come with it.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// plannedAttemptCap bounds how many tasks one reply can move.
const plannedAttemptCap = 20

// PlannedAttempt is an open task a call outcome planned as the next try.
type PlannedAttempt struct {
	ID      ids.ActivityID
	Version int64
	DueAt   time.Time
	Subject string
}

// PlannedAttemptsWith lists the assignee's open tasks that follow an unanswered
// call. They are about the buyer with this address and fall due before the
// given time. The buyer is a contact or a lead.
func (s *Store) PlannedAttemptsWith(ctx context.Context, assignee ids.UUID, address string, before time.Time) ([]PlannedAttempt, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []PlannedAttempt
	err := s.tx(ctx, func(tx pgx.Tx) error {
		lead, _, err := storekit.LiveLeadByEmail(ctx, tx, address, nil)
		if err != nil {
			return err
		}
		var args []any
		arg := func(v any) int { args = append(args, v); return len(args) }
		content, err := auth.ActivityContentClause(ctx, "t", arg)
		if err != nil {
			return err
		}
		if content == "" {
			content = sqlTrue
		}
		query := fmt.Sprintf(`
			SELECT t.id, t.version, `+storekit.TaskDueSQL("t")+`, coalesce(t.subject, '') FROM activity t
			 WHERE t.kind = 'task' AND NOT t.is_done AND t.archived_at IS NULL AND t.restricted_at IS NULL AND (%s)
			   AND t.assignee_id = $%d AND `+storekit.TaskDueSQL("t")+` < $%d
			   AND EXISTS (SELECT 1 FROM activity c
			        WHERE c.kind = 'call' AND c.source_activity_id = t.id AND c.archived_at IS NULL
			          AND c.call_outcome IN ('not_reached', 'voicemail', 'call_back_later'))
			   AND EXISTS (SELECT 1 FROM activity_link l
			        WHERE l.activity_id = t.id
			          AND (l.contact_id IN (SELECT ce.contact_id FROM contact_email ce
			                  WHERE ce.email = ANY($%d) AND ce.archived_at IS NULL)
			            OR l.lead_id = $%d))
			 ORDER BY `+storekit.TaskDueSQL("t")+`, t.id LIMIT $%d`,
			content, arg(assignee), arg(before), arg(storekit.EmailLookups(address)), arg(lead), arg(plannedAttemptCap))
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a PlannedAttempt
			var due *time.Time
			if err := rows.Scan(&a.ID, &a.Version, &due, &a.Subject); err != nil {
				return err
			}
			if due != nil {
				a.DueAt = *due
				out = append(out, a)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("activities: reading the planned attempts of an address: %w", err)
	}
	return out, nil
}

// SentMailTo says we sent mail to the address that one of the Message-IDs names.
// It is the proof that an automatic reply answers us, not a stranger.
func (s *Store) SentMailTo(ctx context.Context, messageIDs []string, address string) (bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return false, err
	}
	lookups := storekit.EmailLookups(address)
	var found bool
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM comms_outbound o
			        WHERE o.message_id = ANY($1)
			          AND (EXISTS (SELECT 1 FROM jsonb_array_elements_text(o.recipients) r WHERE lower(r) = ANY($2))
			            OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(o.cc) r WHERE lower(r) = ANY($2))))
			    OR EXISTS (SELECT 1 FROM activity a
			        WHERE a.kind = 'email' AND `+relstrength.WeWroteSQL("a")+` AND a.source_id = ANY($1)
			          AND a.archived_at IS NULL AND a.restricted_at IS NULL
			          AND a.counterparty_email = ANY($2))`,
			messageIDs, lookups).Scan(&found)
	})
	if err != nil {
		return false, fmt.Errorf("activities: checking that we mailed an address: %w", err)
	}
	return found, nil
}
