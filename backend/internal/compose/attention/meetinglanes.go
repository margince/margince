// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Meetings is today's booked meetings that have not happened yet. The day
// meetings come first, as a calendar's all-day row, then the timed ones by
// start, each up to limit. full says either read left a meeting out.
// Optional: nil means this feed does not read meetings, which is not a day with
// none in it.
//
// Scoped like the task lane, because a meeting is somebody's — off one seat's
// calendar, or naming them as a participant. Answering it unscoped puts one
// seat's appointments in every colleague's brief.
type Meetings interface {
	Today(ctx context.Context, window MeetingWindow, limit int, scope TaskScope, owner ids.UUID) (meetings []Meeting, full bool, err error)
}

// MeetingWindow is the stretch a meetings read covers: a timed meeting starting
// in [From, Until), and a day meeting whose anchor is in [DaysFrom, DaysUntil).
// A day has no hour to fall inside the first range.
type MeetingWindow struct {
	From, Until         time.Time
	DaysFrom, DaysUntil time.Time
}

// Meeting is one appointment still ahead of the reader.
type Meeting struct {
	ID       ids.UUID
	Subject  string
	StartsAt time.Time
	// Precision says StartsAt is a date's anchor when it is day.
	Precision crmcontracts.OccurredPrecision

	// Who the meeting is with, and so whose page the brief is read on. The
	// brief opens as `?prep=<activity>` on a CONTACT's record, so the activity
	// id names the meeting and says nothing about where to read it. Zero when
	// the outside party is withheld or is no contact. The row then offers no
	// verb. A meeting with no outside party never reaches this lane.
	ContactID ids.UUID

	// The reader's own preparation for the meeting. Nil when the reader does
	// not attend it or may not read its content. A rep cannot act on a meeting
	// they cannot open, or on someone else's.
	Preparation *crmcontracts.MeetingPreparation

	// Whose calendar this came off, and what the row names as its owner. Zero
	// when no calendar claims it, and the row then names nobody rather than
	// guessing.
	HostUserID ids.UUID
}

// needsPreparation says the reader attends the meeting and has not confirmed
// they are ready for its current revision.
func (m Meeting) needsPreparation() bool {
	return m.Preparation != nil && m.Preparation.State != crmcontracts.MeetingPreparationStateReady
}

// precisionOf is a row's wire precision: what the lane said, else an instant.
func precisionOf(p *crmcontracts.OccurredPrecision) crmcontracts.OccurredPrecision {
	if p == nil || *p == "" {
		return crmcontracts.OccurredPrecisionOccurredPrecisionInstant
	}
	return *p
}

// dayOnly carries a day precision onto a lane item, and nothing for an
// instant, which the item's absent field already says.
func dayOnly(p crmcontracts.OccurredPrecision) *crmcontracts.OccurredPrecision {
	if p != crmcontracts.OccurredPrecisionOccurredPrecisionDay {
		return nil
	}
	return &p
}
