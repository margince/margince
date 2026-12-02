// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The sender of a one-to-one chat message that names nobody.
//
// A chat transport such as LinkedIn or WhatsApp often stores the other side as
// a sender row with no address and no contact. When every other party is our
// seat and one contact holds the message, only that contact can have sent it.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// chatSenderUnstated is an inbound chat message whose sender the parties name
// nobody for: no seat, no contact and no address.
func chatSenderUnstated(a crmcontracts.Activity, author *crmcontracts.ActivityAuthor) bool {
	return a.Kind == crmcontracts.ActivityKindMessage && author != nil &&
		author.Kind == crmcontracts.ActivityAuthorKindUnresolved && author.Address == nil &&
		author.ContactId == nil && author.UserId == nil &&
		a.Direction != nil && *a.Direction == crmcontracts.ActivityDirectionInbound
}

// resolveChatSenders names each such sender by the one contact its message is
// filed under, when the reader may see that contact. A group chat, a second
// filed contact or a party that is not our seat leaves the sender unnamed. So
// does a sender id bound to another contact. An archived filed contact does not
// count as a second one.
func resolveChatSenders(ctx context.Context, tx pgx.Tx, authors []unresolvedAuthor) error {
	if len(authors) == 0 || !auth.ReadGranted(ctx, "contact") {
		return nil
	}
	activityIDs := make([]ids.UUID, 0, len(authors))
	for _, a := range authors {
		activityIDs = append(activityIDs, a.activity)
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	wanted := arg(activityIDs)
	scope, err := auth.ScopeClauseFor(ctx, "contact", "p", arg)
	if err != nil {
		return err
	}
	if scope == "" {
		scope = sqlTrue
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		WITH one_to_one AS (
		  SELECT act.id AS activity_id, act.channel_provider, sender.channel_user_id
		    FROM activity act
		    JOIN activity_participant sender ON sender.activity_id = act.id AND sender.role = 'from'
		   WHERE act.id = ANY($%[1]d::uuid[])
		     AND sender.contact_id IS NULL AND sender.user_id IS NULL AND coalesce(sender.address, '') = ''
		     AND (SELECT count(*) FROM activity_participant ap
		           WHERE ap.activity_id = act.id AND ap.role = 'from') = 1
		     AND EXISTS (SELECT 1 FROM activity_participant ap
		                  WHERE ap.activity_id = act.id AND ap.role <> 'from' AND ap.user_id IS NOT NULL
		                    AND %[3]s)
		     AND NOT EXISTS (SELECT 1 FROM activity_participant ap
		                      WHERE ap.activity_id = act.id AND ap.role <> 'from'
		                        AND (ap.user_id IS NULL OR NOT %[3]s)))
		SELECT o.activity_id, p.id, p.full_name, coalesce(%[2]s, false) AS visible
		  FROM one_to_one o
		  CROSS JOIN LATERAL (
		    SELECT DISTINCT l.contact_id FROM activity_link l
		      JOIN contact live ON live.id = l.contact_id AND live.archived_at IS NULL
		     WHERE l.activity_id = o.activity_id
		     LIMIT 2) filed
		  JOIN contact p ON p.id = filed.contact_id
		 WHERE NOT EXISTS (SELECT 1 FROM contact_channel_identity bound
		                    WHERE bound.provider = o.channel_provider AND bound.channel_user_id = o.channel_user_id
		                      AND bound.archived_at IS NULL AND bound.contact_id <> p.id)`,
		wanted, scope, auth.ParticipantStandsSQL("ap", "act")), args...)
	if err != nil {
		return fmt.Errorf("activities: naming the senders of chat messages: %w", err)
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowToStructByPos[authorCandidate])
	if err != nil {
		return fmt.Errorf("activities: naming the senders of chat messages: %w", err)
	}
	byActivity := make(map[ids.UUID][]authorCandidate, len(candidates))
	for _, c := range candidates {
		byActivity[c.Activity] = append(byActivity[c.Activity], c)
	}
	for _, a := range authors {
		nameAuthorContact(a.author, byActivity[a.activity])
	}
	return nil
}
