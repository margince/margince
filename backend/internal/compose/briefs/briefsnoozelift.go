// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package briefs

// Whether a snooze that waits on the world is over.
//
// Two readers ask this and they must not disagree. The candidate filter asks it
// to decide whether a deal comes back into tomorrow's queue; the mark guard asks
// it to decide whether a rep looking at a stale screen may still act. If the
// filter says an item is back and the guard says it is still set aside, the rep
// sees the row and gets a conflict when they touch it — so the predicate is
// spelled once, here, and both build their query from it.
//
// A `time` snooze is not handled here: it is answered by comparing two
// timestamps, needs no join, and the callers compare it directly.

import (
	"fmt"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// briefSnoozeLiftedSQL renders the predicate as a boolean expression over five
// SQL terms the caller supplies: the deal, the condition, the meeting it may
// name, the instant the item was set down, and the instant to judge against.
//
// Each term is a fragment rather than a fixed column or placeholder because the
// two callers reach the same five values differently — the candidate filter has
// the brief_item row joined and passes column references, the mark guard has
// already read it into Go and passes its own numbered placeholders. Hard-coding
// either shape would compile in one caller and not the other, and hand-typing a
// "$4" into a query whose fourth argument is something else is exactly the
// failure the rule against typing placeholders exists to prevent.
//
// Every term is a compile-time literal at both call sites. Nothing from a
// request body reaches this function.
func briefSnoozeLiftedSQL(deal, condition, ref, setDown, asOf string) string {
	return fmt.Sprintf(`(CASE %s
		-- A reply is anything the counterparty sent us on a conversation
		-- linked to this deal after the rep set it down.
		--
		-- NO CONTENT GATE on the activity, which is deliberate: the brief's
		-- queue is scoped by DEAL, and lifting a snooze tells a rep who may
		-- read the deal that it moved without naming what moved it or when.
		-- The dismissal return beside it in briefCandidates IS gated, because a
		-- returning deal is dated by its activity and that date is a disclosure
		-- (briefactivityscope.go). The waiting-message lane is scoped by
		-- activity, so its own predicate gates the reply too — each differs
		-- because the thing being protected does. Bounded at the
		-- judging instant for the reason the dismissal filter is: a
		-- future-dated inbound has not arrived, and lifting a snooze for it
		-- puts the item back for something still to come.
		WHEN 'reply' THEN EXISTS (
			SELECT 1 FROM activity a
			JOIN activity_link l ON l.activity_id = a.id AND l.deal_id = %s
			WHERE a.archived_at IS NULL
			  AND a.direction = 'inbound'
			  AND a.occurred_at > %s -- occurred_at raw: since the item was set down, a window's lower edge
			  AND %s
			  AND %s)
		-- The meeting is over once it has ENDED (storekit.MeetingIsOverSQL).
		-- Lifting at occurred_at would put the work back while the rep is
		-- still in the room, the one moment they cannot act on it.
		--
		-- A meeting that will not happen counts as over: archived, cancelled or
		-- a no-show. The rep is waiting for something that will never come, and
		-- holding the item forever is the only outcome that loses the work.
		--
		-- kind = 'meeting' is the guard that makes reopen_ref mean what it
		-- says. Without it any activity id serves — an old email whose
		-- occurred_at has long passed lifts the snooze the moment it is set.
		WHEN 'meeting' THEN EXISTS (
			SELECT 1 FROM activity m
			WHERE m.id = %s AND m.kind = '%s'
			  AND %s)
		ELSE false
	END)`, condition, deal, setDown, occurredday.HappenedSQL("a", asOf), relstrength.BuyerReplySQL("a", asOf), ref, activities.KindMeeting, storekit.MeetingIsOverSQL("m", asOf))
}

// briefSnoozedSQL is whether the brief_item aliased bi is set aside at asOf.
// It is judged at read like overdue: a snooze that no longer holds reads as not
// snoozed, and no read rewrites the row.
func briefSnoozedSQL(asOf string) string {
	return "(bi.state = 'snoozed' AND " + briefSnoozeHoldsSQL("bi", asOf) + ")"
}

// NextSnoozeEndSQL is the earliest instant after asOf at which one of user's
// time snoozes ends, or NULL. Nothing is written when a snooze runs out, so an
// answer that hid a snoozed item must not be served past it.
func NextSnoozeEndSQL(user, asOf string) string {
	return fmt.Sprintf(`(SELECT min(`+storekit.IntentInstantColumnSQL("bi", "snoozed", "snoozed_until")+`) FROM brief_item bi
		JOIN brief_run br ON br.id = bi.brief_run_id
		WHERE br.user_id = %s AND bi.reopen_on = 'time' AND %s)`, user, briefSnoozedSQL(asOf))
}

// LiftedSnoozesDigestSQL is a digest of user's reply and meeting snoozes that
// have lifted by asOf, or NULL when none has. A lift writes nothing, so a
// changed digest is the only sign that an answer which hid the item is behind.
// It reads every snooze the user ever set, the same set as SnoozedDeals. That
// keeps a cache hit cheaper than a miss, which reads the queue itself.
func LiftedSnoozesDigestSQL(user, asOf string) string {
	return fmt.Sprintf(`(SELECT decode(md5(string_agg(bi.id::text, ',' ORDER BY bi.id)), 'hex') FROM brief_item bi
		JOIN brief_run br ON br.id = bi.brief_run_id
		WHERE br.user_id = %s AND bi.state = 'snoozed' AND bi.reopen_on <> 'time' AND NOT %s)`,
		user, briefSnoozeHoldsSQL("bi", asOf))
}

func briefSnoozeHoldsSQL(item, asOf string) string {
	return fmt.Sprintf("(CASE WHEN %s.reopen_on = 'time' THEN %s > %s ELSE NOT %s END)",
		item, storekit.IntentInstantColumnSQL(item, "snoozed", "snoozed_until"), asOf, briefSnoozeLiftedSQL(item+".deal_id", item+".reopen_on", item+".reopen_ref", item+".state_at", asOf))
}
