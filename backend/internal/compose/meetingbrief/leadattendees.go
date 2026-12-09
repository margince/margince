// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"fmt"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// A lead linked to the meeting is in its room, as a contact is. The brief
// names them with their title, their company and when we last spoke. A guest
// who books from a public page is often a lead and not yet a contact.

// leadAttendeesSQL is the room's leads, in meetingQuery's verbs: %[13]s is
// the lead row scope, and it is false for a caller with no lead grant.
var leadAttendeesSQL = `COALESCE((
	         SELECT json_agg(json_build_object(
	                  'lead_id', l.id,
	                  'full_name', COALESCE(NULLIF(l.full_name, ''), l.email, ''),
	                  'title', COALESCE(l.title, ''),
	                  'employer', COALESCE(l.company_name, ''),
	                  'last_touch', (` + lastTouchSQL("JOIN activity_link pp ON pp.activity_id = pa.id AND pp.lead_id = l.id") + `))
	                ORDER BY l.full_name, l.id)
	         FROM activity_link ll
	         JOIN lead l ON l.id = ll.lead_id AND l.archived_at IS NULL
	         WHERE ll.activity_id = a.id AND ll.lead_id IS NOT NULL AND %[13]s
	       ), '[]'::json)`

// lastTouchSQL is an attendee's newest conversation before this meeting. It is
// one rule for a contact and a lead; join names how a conversation reaches
// the attendee. Its verbs are meetingQuery's, so it only goes inside it.
func lastTouchSQL(join string) string {
	return `
	                    SELECT json_build_object('at', pa.occurred_at, 'date_only', pa.occurred_precision = 'day')
	                    FROM activity pa
	                    ` + join + `
	                    WHERE pa.archived_at IS NULL
	                      AND pa.id <> a.id AND pa.occurred_at <= a.occurred_at -- occurred_at raw: a touch before this meeting, an ordering of rows
	                      AND %[9]s
	                      AND ` + auth.WorkspaceAudienceSQL("pa") + `
	                      AND %[4]s
	                      -- Workspace-visible messages only. A brief is read by
	                      -- colleagues who were not on the mail, and a last-touch
	                      -- that moved when a held message arrived would tell
	                      -- them it arrived — the timestamp is the disclosure,
	                      -- without a word of the message.
	                      --
	                      -- Spelled here rather than through auth.AudienceWorkspaceOnly
	                      -- because this statement is assembled with positional
	                      -- format verbs and a concatenated fragment would land
	                      -- inside one; the rule is the same and
	                      -- TestEveryAggregateAsksTheAudience holds the pair.
	                      --
	                      -- Scoped with the rest of the brief. This is the number
	                      -- a reader trusts most, and it is the one that leaks:
	                      -- narrow the deal and leave this alone and the brief
	                      -- says "last spoke 3 days ago" counting a conversation
	                      -- about the other engagement entirely. The meeting's
	                      -- own filing wins; a requested project narrows only a
	                      -- meeting filed under none.
	                      AND (COALESCE(pr.id, $%[7]d::uuid) IS NULL OR EXISTS (
	                            SELECT 1 FROM activity_link tl
	                            WHERE tl.activity_id = pa.id AND tl.project_id = COALESCE(pr.id, $%[7]d::uuid))
	                          OR NOT EXISTS (
	                            SELECT 1 FROM activity_link tf
	                            WHERE tf.activity_id = pa.id AND tf.project_id IS NOT NULL))
	                    ORDER BY pa.occurred_at DESC, pa.id DESC LIMIT 1`
}

// leadLinkedSQL matches a conversation filed under one of the room's leads,
// whose ids are bound at $pos. A lead takes part in a conversation through
// its link, since a participant row names only a contact, user or address.
func leadLinkedSQL(alias string, pos int) string {
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM activity_link ll
		WHERE ll.activity_id = %s.id AND ll.entity_type = 'lead' AND ll.lead_id = ANY($%d))`, alias, pos)
}

// leadRecent fills the recent conversations from the room's own history when a
// lead leads the room, as a contact's page fills them otherwise. A withheld
// row stays out, as it does there. The side a row was written on is unknown.
func leadRecent(in *Input) {
	for _, row := range in.History {
		if len(in.Recent) == recentCap {
			return
		}
		if row.Withheld {
			continue
		}
		in.Recent = append(in.Recent, ActIn{
			ID: row.ID, Kind: row.Kind, Subject: row.Subject, Direction: row.Direction,
			At: row.At, DateOnly: row.DateOnly,
		})
	}
}
