// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package relstrength

// Which activity says we are in touch with someone (HadContactSQL). A meeting
// is in touch once its time is past and nobody called it off; nobody has to
// report it held. Whether a meeting took place is meetingoutcome's question.

import (
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// InTouchDays is how long since they last wrote or we last met before contact
// with an account no longer counts as current.
const InTouchDays = 30

// notCalledOffMeetingStatuses are the statuses of a meeting nobody called off:
// booked or held. An untracked meeting (no status) is not called off either;
// canceled and no_show are. Both the SQL and the Go predicate render from it.
var notCalledOffMeetingStatuses = []string{"booked", "held"}

// MeetingNotCalledOffSQL admits a meeting row that is not canceled and not a
// no-show, whenever it is. alias, and now below, are literals or bind
// placeholders.
func MeetingNotCalledOffSQL(alias string) string {
	return "(" + alias + ".meeting_status IS NULL OR " + alias + ".meeting_status IN (" +
		sqlList(notCalledOffMeetingStatuses) + "))"
}

// countingCallOutcomes are the outcomes of a call that reached somebody. A call
// that left a voicemail, was told to call back later, or reached nobody is not
// contact. A call logged with no outcome counts, as every call did before the
// outcome existed.
var countingCallOutcomes = []string{"reached", "put_through"}

// CallCountsSQL is the predicate a call row passes to count as contact.
func CallCountsSQL(alias string) string {
	return "(" + alias + ".call_outcome IS NULL OR " + alias + ".call_outcome IN (" +
		sqlList(countingCallOutcomes) + "))"
}

// CallOutcomeCounts is CallCountsSQL for a reader holding the row in Go;
// outcome is "" when the call has none.
func CallOutcomeCounts(outcome string) bool {
	return outcome == "" || slices.Contains(countingCallOutcomes, outcome)
}

// MeetingStatusNotCalledOff is MeetingNotCalledOffSQL for a reader holding the row in Go;
// status is "" when the meeting has none.
func MeetingStatusNotCalledOff(status string) bool {
	return status == "" || slices.Contains(notCalledOffMeetingStatuses, status)
}

// InteractionCounts is InteractionCountsSQL for a reader holding the row in Go.
// automatic is the row's Evidence.Automatic, empty when a human wrote it.
func InteractionCounts(kind, meetingStatus, callOutcome string, automatic AutomaticKind,
	at occurredday.Moment, now time.Time, loc *time.Location,
) bool {
	return IsInteractionKind(kind) && HadContact(kind, meetingStatus, callOutcome, at, now, loc) && automatic == ""
}

// HadContact is HadContactSQL for a reader holding the row in Go, read at now
// in loc. status and outcome are "" when the row has none.
func HadContact(kind, meetingStatus, callOutcome string, at occurredday.Moment, now time.Time, loc *time.Location) bool {
	return (kind != kindMeeting || (MeetingStatusNotCalledOff(meetingStatus) && occurredday.MeetingTookPlace(at, now, loc))) &&
		(kind != kindCall || CallOutcomeCounts(callOutcome))
}

// HappenedByNowSQL admits a row that has happened by now (occurredday.HappenedSQL),
// so a post-dated row cannot take a place in a capped page of history. A note
// must not be called off, and a meeting must be in touch (MeetingInTouchSQL).
// draftcore.IsLoggedTouch is the same rule for a row held in Go.
func HappenedByNowSQL(alias, now string) string {
	return "(" + occurredday.HappenedSQL(alias, now) + " AND (" + alias + ".kind <> 'note' OR " +
		MeetingNotCalledOffSQL(alias) + ") AND " + inTouchWhenMeetingSQL(alias, now) + ")"
}

// MeetingInTouchSQL is a meeting that keeps us in touch at now: it took place
// (occurredday.MeetingTookPlaceSQL) and nobody called it off. A past meeting
// counts with no outcome recorded; meetingoutcome.HeldSQL asks for one.
func MeetingInTouchSQL(alias, now string) string {
	return "(" + MeetingNotCalledOffSQL(alias) + " AND " + occurredday.MeetingTookPlaceSQL(alias, now) + ")"
}

// inTouchWhenMeetingSQL admits any row that is not a meeting, and a meeting
// only when it is in touch at now (MeetingInTouchSQL).
func inTouchWhenMeetingSQL(alias, now string) string {
	return "(" + alias + ".kind <> '" + kindMeeting + "' OR " + MeetingInTouchSQL(alias, now) + ")"
}

// MeetingAheadSQL is a meeting still to come (occurredday.AheadSQL) that nobody
// called off. A `held` row dated ahead is a data error, not a booking.
func MeetingAheadSQL(alias, now string) string {
	return "((" + alias + ".meeting_status IS NULL OR " + alias + ".meeting_status = 'booked') AND " +
		occurredday.AheadSQL(alias, now) + ")"
}

// HadContactSQL admits an activity row that keeps us in touch at now, as far
// as its kind can say. A meeting counts once it is in touch (MeetingInTouchSQL),
// and a call when it reached somebody (CallCountsSQL). The last_activity_of_*
// functions carry this text rendered with now().
func HadContactSQL(alias, now string) string {
	return "(" + inTouchWhenMeetingSQL(alias, now) + " AND (" + alias + ".kind <> '" + kindCall + "' OR " + CallCountsSQL(alias) + "))"
}

// lastActivityKinds are the kinds that move a record's last-activity clock. A
// task is intent, not contact, whether a member or an agent filed it. A note
// moves the clock but never scores, so this is not interactionKinds.
var lastActivityKinds = []string{kindEmail, kindMessage, kindMeeting, kindCall, "note"}

// LastActivityKinds lists lastActivityKinds for the gate that holds the
// frontend's copy of the set to this one.
func LastActivityKinds() []string {
	return slices.Clone(lastActivityKinds)
}

// LastActivityKindSQL admits an activity row whose kind moves the clock.
func LastActivityKindSQL(alias string) string {
	return alias + ".kind IN (" + sqlList(lastActivityKinds) + ")"
}

// LastActivityCountsSQL admits an activity row to a record's last-activity
// clock. It needs a kind that moves it, contact we had (HadContactSQL), no
// agent-written note and no newsletter (BulkMailSQL). It must also have
// happened at now (occurredday.HappenedSQL). The last_activity_of_* functions
// carry its text rendered with now().
func LastActivityCountsSQL(alias, now string) string {
	return "(" + LastActivityKindSQL(alias) + " AND " + HadContactSQL(alias, now) + " AND NOT " +
		AgentNoteSQL(alias) + " AND NOT " + BulkMailSQL(alias) + " AND " + occurredday.HappenedSQL(alias, now) + ")"
}

// InteractionCountsSQL is the whole test for an activity row that counts as an
// exchange at now. It needs an interaction kind and contact we had
// (HadContactSQL), so a meeting still to come is no exchange. It also needs a
// row a human wrote (WrittenByHumanSQL).
func InteractionCountsSQL(alias, now string) string {
	return correspondence.ExternalSQL(alias) + " AND " + alias + ".kind IN " + InteractionKindSQLGroup() + " AND " + HadContactSQL(alias, now) +
		" AND " + WrittenByHumanSQL(alias)
}

// InteractionCountsAtSQL is InteractionCountsSQL that also drops a row of any
// kind that has not happened at now (occurredday.HappenedSQL). A post-dated
// message is then no one's latest touch. The contact strength folds render it.
func InteractionCountsAtSQL(alias, now string) string {
	return "(" + InteractionCountsSQL(alias, now) + " AND " + occurredday.HappenedSQL(alias, now) + ")"
}

// InteractionRolesSQL lists the participant roles that make a party part of an
// exchange. The graph fold and the seats-without-mailbox notice both read it,
// so a role added for one cannot be missed by the other.
const InteractionRolesSQL = `('from','to','cc','bcc','attendee','organizer')`

// WorkspaceAudienceSQL admits only an activity every member may read. A limited
// message (audience participants|selected) is content, so anything derived for
// all readers from its participants or timing would disclose who talked to whom.
func WorkspaceAudienceSQL(alias string) string {
	return threadverdict.WorkspaceAudienceSQL(alias)
}

// VisibleToAllSQL admits an activity every member may read. A check runs as the
// system and its answer reaches every reader, so a limited or restricted
// message must not move it.
func VisibleToAllSQL(alias string) string {
	return "(" + WorkspaceAudienceSQL(alias) + " AND " + alias + ".restricted_at IS NULL AND " + alias + ".hidden_at IS NULL)"
}

// How an account's contact stands, by what made it so.
const (
	InTouchWrote  = "wrote"  // they wrote to us inside InTouchDays
	InTouchMet    = "met"    // a meeting with them took place inside InTouchDays
	InTouchBooked = "booked" // quiet, but a meeting with them is booked ahead
	InTouchQuiet  = "quiet"  // no word and no meeting inside InTouchDays
	InTouchNever  = "never"  // no word and no meeting, ever
)

// begun reports whether m names an activity that has happened at now; nil is
// no activity.
func begun(m *occurredday.Moment, now time.Time, loc *time.Location) bool {
	return m != nil && occurredday.Begun(*m, now, loc)
}

// tookPlace is begun for a meeting (occurredday.MeetingTookPlace).
func tookPlace(m *occurredday.Moment, now time.Time, loc *time.Location) bool {
	return m != nil && occurredday.MeetingTookPlace(*m, now, loc)
}

// InTouch is one account's contact reading. Days counts from Since, the latest
// of their last message and our last meeting, and is zero when there was none.
type InTouch struct {
	Basis    string
	Days     int
	Since    *occurredday.Moment
	BookedAt *occurredday.Moment
}

// Current reports whether the reading keeps the account off "at risk".
func (r InTouch) Current() bool {
	return r.Basis == InTouchWrote || r.Basis == InTouchMet || r.Basis == InTouchBooked
}

// ReadInTouch folds the three dates every in-touch question rests on.
// lastMeeting is the last one in touch (MeetingInTouchSQL). A message that has
// not begun never counts as contact we had. Nor does a meeting that has not
// taken place (occurredday.MeetingTookPlace); one ahead counts only as
// nextMeeting. Days are counted by the calendar of loc, the zone the reader
// sees the dates in.
func ReadInTouch(lastInbound, lastMeeting, nextMeeting *occurredday.Moment, now time.Time, loc *time.Location) InTouch {
	latest, basis := lastInbound, InTouchWrote
	if !begun(latest, now, loc) {
		latest = nil
	}
	if tookPlace(lastMeeting, now, loc) && (latest == nil || lastMeeting.At.After(latest.At)) {
		latest, basis = lastMeeting, InTouchMet
	}
	reading := InTouch{Since: latest}
	if latest != nil {
		reading.Days = occurredday.DaysSince(*latest, now, loc)
	}
	if nextMeeting != nil && !tookPlace(nextMeeting, now, loc) {
		reading.BookedAt = nextMeeting
	}
	switch {
	case latest != nil && reading.Days <= InTouchDays:
		reading.Basis = basis
	case reading.BookedAt != nil:
		reading.Basis = InTouchBooked
	case latest != nil:
		reading.Basis = InTouchQuiet
	default:
		reading.Basis = InTouchNever
	}
	return reading
}

// ExternalActivityCountsSQL keeps operational discussion out of customer activity clocks.
func ExternalActivityCountsSQL(alias, now string) string {
	return correspondence.ExternalSQL(alias) + " AND " + LastActivityCountsSQL(alias, now)
}

// GuestInvitationSQL excludes an explicit media appearance from sales proof.
// A podcast title alone says nothing about the purpose of a meeting.
func GuestInvitationSQL(alias string) string {
	text := "(coalesce(" + alias + ".subject,'') || ' ' || coalesce(" + alias + ".body,''))"
	const guest = ` (a|our) guest (on|of|for) [^.!?]{0,90}\mpodcast\M`
	// Thanks alone may refer to a past appearance in a new sales conversation.
	return "(" + alias + ".kind='meeting' AND (" + text + ` ~* '\m((thank you|thanks) for agreeing to be|invite you (to be|as)|join\s+us as)` + guest + `'
 OR ( ` + text + ` ~* '\m(thank you|thanks) for being` + guest + `' AND
 (coalesce(` + alias + `.subject,'') ~* '\mrecording\M' OR ` + text + ` ~* '\mrecording link\M')))
 AND ` + text + ` !~* '\m(demo|pricing|quote|proposal|(want|looking|like) to (buy|purchase))\M')`
}
