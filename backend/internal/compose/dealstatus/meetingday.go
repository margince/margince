// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/elapsed"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// meetingDay is when the booked meeting falls for a day count. A day meeting
// counts by its own date, not by where its stored noon falls in loc.
func meetingDay(meeting activities.BookedMeeting, loc *time.Location) time.Time {
	return convstate.Starts(occurredday.Moment{At: meeting.StartsAt, DateOnly: occurredday.IsDay(meeting.Precision)}, loc)
}

// daysToMeeting is the one count of days until a booked meeting, so the
// sentence and the verdict's driver cannot name two numbers.
func daysToMeeting(meeting activities.BookedMeeting, now time.Time, loc *time.Location) int {
	return elapsed.Days(now, meetingDay(meeting, loc), loc)
}
