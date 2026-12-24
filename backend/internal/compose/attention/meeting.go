// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The meeting concern: how a booked meeting becomes an item, and how that item
// is ranked. Both halves read the same two facts — when it starts, and whether
// anybody has written anything down for it — so they live together rather than
// one file apart, where a change to the hint could stop the ranking reading it.

import (
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// meetingItem renders one appointment still ahead today.
//
// The subject IS the sentence a rep recognises — somebody wrote it when the
// meeting was booked — so it travels as the title, and the start time as
// `due_at` because that is what a reader is racing. No `overdue` flag: a
// meeting that has not started cannot be late, and the lane only carries the
// ones still ahead.
//
// It offers no `open`, and for a reason that still holds: this card's subject is
// the ACTIVITY, which is a timeline entry rather than a record with a page of
// its own, so the verb would advertise a destination that does not exist. The
// two cards whose subject IS a record — the quiet deal and the promise — send it.
//
// It DOES offer the brief, where the meeting names somebody. The brief is not a
// page either, which is why this read as unreachable for so long: it opens as
// `?prep=<activity>` on a CONTACT's record, so the move needs both ids and the
// row already carried only one. The contact rides in the move's arguments rather
// than as the row's subject, because the subject names what the row is ABOUT
// and this row is about the meeting.
//
// The brief itself is still its own surface with its own cited sections. This
// names the way in; a queue that tried to summarise it here would be a second
// answer to "prepare me for this".
func meetingItem(meeting Meeting) briefapi.AttentionItem {
	subject := meeting.Subject
	starts := meeting.StartsAt
	item := briefapi.AttentionItem{
		Id:      meeting.ID.String(),
		Source:  briefapi.AttentionItemSource("meeting"),
		Title:   &subject,
		Subject: subjectOf("activity", meeting.ID),
		DueAt:   &starts,
		Actions: []briefapi.AttentionItemActions{},
		// The start is the row's time, so its precision travels with it.
		OccurredPrecision: dayOnly(meeting.Precision),
	}
	// Only where a contact is named. A meeting with no attendee this reader may
	// see has no page to read the brief on, so the field stays absent and the
	// classifier below offers no way in — rather than one that opens nothing.
	if !meeting.ContactID.IsZero() {
		with := openapi_types.UUID(meeting.ContactID)
		item.WithContact = &with
	}
	// `kind` is the producer's own sub-type, for the icon and the label and
	// never for authority — which is exactly what "nobody has written anything
	// down for this yet" is. Carried here rather than as a field of its own so
	// the contract gains no vocabulary for a display hint.
	//
	// Set only when the reader's own preparation is known. An absent kind draws
	// nothing, which is right for a meeting the reader does not attend or may
	// not read.
	if meeting.Preparation != nil {
		kind := "prepared"
		if meeting.Preparation.State != commonapi.MeetingPreparationStateReady {
			kind = meetingKindUnprepared
		}
		item.Kind = &kind
		item.Preparation = meeting.Preparation
	}
	// Whose calendar it came off, where one claims it. Absent for a meeting
	// booked in the app or captured before the host was recorded — the row then
	// names nobody rather than guessing at an owner.
	if !meeting.HostUserID.IsZero() {
		host := openapi_types.UUID(meeting.HostUserID)
		item.HostUserId = &host
	}
	return item
}

// The two meeting lanes' source words, as the wire spells them.
//
// Read by scope.go, which has to know that both lanes answer the ownership
// question in their own query. A second spelling would be silent in the
// direction that matters: the comparison would simply never match, the scope
// filter would re-judge rows it must not, and an invited colleague's meetings
// would vanish from their own page with nothing to say why.
//
// Held by: TestTheMeetingSourceWordsAreNotRetyped and
// TestTheMeetingSourceConstantsMatchTheWire
// (backend/internal/compose/attention/meetingsourcespelling_test.go)
const (
	sourceMeeting        = "meeting"
	sourceMeetingOutcome = "meeting_outcome"
)

// meetingKindUnprepared marks a meeting the reader has not confirmed they are
// ready for, at its current preparation revision.
//
// One spelling, written by meetingItem and read by classifyMeeting. A second
// would be silent: the writer would stamp a word the reader never matches, and
// the reason would simply stop appearing on rows that had earned it.
//
// Held by: TestTheUnpreparedMarkHasOneSpelling
// (backend/internal/compose/attention/meetingpreplane_test.go)
const meetingKindUnprepared = "unprepared"

// classifyMeeting: a meeting starting within the horizon is the most urgent
// thing on the page, because it happens whether or not the reader acts. A day
// meeting has no start to be near, so it is never one. A reader who said they
// are ready keeps the reminder, and the meeting leaves the urgent work.
func classifyMeeting(item briefapi.AttentionItem, asOf time.Time) ranked {
	level := levelAgreed
	reasons := []briefapi.WorklistReason{}
	day := occurredday.IsStatedDay(item.OccurredPrecision)
	ready := item.Preparation != nil && item.Preparation.State == commonapi.MeetingPreparationStateReady
	if !day && item.DueAt != nil && item.DueAt.Sub(asOf) <= meetingHorizon {
		if !ready {
			level = levelWaiting
		}
		reasons = append(reasons, reason("meeting_soon", nil))
	}
	// Said only where the lane could tell. An absent kind means the reader does
	// not attend or may not read the meeting, not that they are ready.
	unprepared := item.Kind != nil && *item.Kind == meetingKindUnprepared
	if unprepared {
		reasons = append(reasons, reason("meeting_unprepared", nil))
	}
	consequence := "none"
	if unprepared {
		consequence = "meeting_unprepared"
	}
	row := base(item, level, "meetings", briefapi.WorklistItemConsequence(consequence))
	row.Preparation = item.Preparation
	// The way into the brief, where the row named a contact to read it on. Both
	// ids travel because neither names it alone: the activity says WHICH
	// meeting, the contact says WHOSE page it opens on.
	// The meeting id comes off the SUBJECT rather than being parsed back out of
	// item.Id: the subject already holds it as a uuid, and re-parsing the
	// string form would introduce a failure case where there is none.
	if item.WithContact != nil && item.Subject != nil {
		meetingID := item.Subject.Id
		row.Move = &commonapi.WorklistMove{
			Action:     commonapi.WorklistMoveActionOpenMeetingBrief,
			ActivityId: &meetingID,
			Arguments:  &map[string]any{"contact_id": item.WithContact.String()},
		}
	}
	// A meeting's start time IS a deadline the reader is racing, so it counts
	// as work due, unlike a proposal's expiry, which merely lapses. A day
	// meeting's stored noon is no start, so it is never late.
	if !day {
		stampDeadline(&row, item.DueAt, asOf)
	}
	row.Because = reasons
	row.Host = hostOnTheWire(item)
	return ranked{
		item:       row,
		deadlineAt: deadlineOf(item.DueAt),
		occurredAt: occurredOf(item, asOf),
		// The reader's own imminent preparation keeps its place whatever else
		// the meetings lane holds: diversity limits are for routine work.
		uncrowdable: unprepared && level == levelWaiting,
		// The HOST, and never the reader. A team-scoped reader receives their
		// team's meetings, so naming the reader would make every colleague's
		// appointment look like their own — which is what this row used to do,
		// by naming nobody at all.
		//
		// ownerFrom answers unassigned for a meeting no calendar claims, which is
		// the honest answer for one booked in the app.
		ownerRef: ownerFrom(hostOf(item)),
	}
}

// hostOf reads the host id back off the wire item, which is where the lane put
// it. Zero when the row names no host.
func hostOf(item briefapi.AttentionItem) ids.UUID {
	if item.HostUserId == nil {
		return ids.UUID{}
	}
	return ids.UUID(*item.HostUserId)
}
