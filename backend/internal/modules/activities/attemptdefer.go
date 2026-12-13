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
)

// plannedAttemptCap bounds how many tasks one reply can move: the next attempt only.
const plannedAttemptCap = 1

// PlannedAttempt is an open task a call outcome planned as the next try.
type PlannedAttempt struct {
	ID      ids.ActivityID
	Version int64
	DueAt   time.Time
	Subject string
}

// SentMail is the one mail of ours an automatic reply answers.
type SentMail struct {
	Activity ids.UUID
	// Sender is the seat that sent it, the seller its follow-up work belongs to.
	Sender ids.UUID
	// Deals, Leads and Contacts are the records the sent mail was filed on.
	Deals, Leads, Contacts []ids.UUID
}

// SentMailTo finds the one mail of ours that one of the Message-IDs names, sent
// to the address by a seat. It answers false when none matches, and when more
// than one does, because then nobody can say whose work the reply concerns.
func (s *Store) SentMailTo(ctx context.Context, messageIDs []string, address string) (SentMail, bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return SentMail{}, false, err
	}
	lookups := storekit.EmailLookups(address)
	var out SentMail
	found := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT o.activity_id, o.user_id FROM comms_outbound o
			 WHERE o.message_id = ANY($1) AND o.user_id IS NOT NULL AND o.sender_kind = 'user'
			   AND (EXISTS (SELECT 1 FROM jsonb_array_elements_text(o.recipients) r WHERE lower(r) = ANY($2))
			     OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(o.cc) r WHERE lower(r) = ANY($2)))
			 LIMIT 2`, messageIDs, lookups)
		if err != nil {
			return err
		}
		type sent struct{ activity, sender ids.UUID }
		matched, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sent, error) {
			var m sent
			return m, row.Scan(&m.activity, &m.sender)
		})
		if err != nil || len(matched) != 1 {
			return err
		}
		out = SentMail{Activity: matched[0].activity, Sender: matched[0].sender}
		found = true
		links, err := tx.Query(ctx, `
			SELECT coalesce(array_agg(l.deal_id) FILTER (WHERE l.deal_id IS NOT NULL), '{}'),
			       coalesce(array_agg(l.lead_id) FILTER (WHERE l.lead_id IS NOT NULL), '{}'),
			       coalesce(array_agg(l.contact_id) FILTER (WHERE l.contact_id IS NOT NULL), '{}')
			  FROM activity_link l WHERE l.activity_id = $1`, out.Activity)
		if err != nil {
			return err
		}
		defer links.Close()
		for links.Next() {
			if err := links.Scan(&out.Deals, &out.Leads, &out.Contacts); err != nil {
				return err
			}
		}
		return links.Err()
	})
	if err != nil {
		return SentMail{}, false, fmt.Errorf("activities: checking that we mailed an address: %w", err)
	}
	return out, found, nil
}

// PlannedAttemptsWith lists the next open task of the sender that follows an
// unanswered call. It concerns the buyer with this address, was made before the
// reply was sent, falls due before the given time, and is filed on the deal or
// lead the sent mail was filed on. A sent mail with neither falls back to its
// contact.
func (s *Store) PlannedAttemptsWith(ctx context.Context, sent SentMail, address string, before, madeBefore time.Time) ([]PlannedAttempt, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []PlannedAttempt
	err := s.tx(ctx, func(tx pgx.Tx) error {
		lead, _, err := storekit.LiveLeadByEmail(ctx, tx, address, nil)
		if err != nil {
			return err
		}
		contacts := sent.Contacts
		if len(sent.Deals)+len(sent.Leads) > 0 {
			contacts = nil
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
			   AND t.assignee_id = $%d AND `+storekit.TaskDueSQL("t")+` < $%d AND t.created_at < $%d
			   AND EXISTS (SELECT 1 FROM activity c
			        WHERE c.kind = 'call' AND c.source_activity_id = t.id AND c.archived_at IS NULL
			          AND c.call_outcome IN ('not_reached', 'voicemail', 'call_back_later'))
			   AND EXISTS (SELECT 1 FROM activity_link l
			        WHERE l.activity_id = t.id
			          AND (l.deal_id = ANY($%d) OR l.lead_id = ANY($%d) OR l.contact_id = ANY($%d)))
			   AND EXISTS (SELECT 1 FROM activity_link b
			        WHERE b.activity_id = t.id
			          AND (b.contact_id IN (SELECT ce.contact_id FROM contact_email ce
			                  WHERE ce.email = ANY($%d) AND ce.archived_at IS NULL)
			            OR b.lead_id = $%d))
			 ORDER BY `+storekit.TaskDueSQL("t")+`, t.id LIMIT $%d`,
			content, arg(sent.Sender), arg(before), arg(madeBefore), arg(sent.Deals), arg(sent.Leads), arg(contacts),
			arg(storekit.EmailLookups(address)), arg(lead), arg(plannedAttemptCap))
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
