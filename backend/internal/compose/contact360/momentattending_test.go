// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// readerAttending is the copy for a reader who attends the page's next
// meeting. The page carries the soonest meeting whoever attends; which of them
// the reader sits in is read apart from it, in cardMeetings.
func readerAttending(said momentCopy, page *contactsapi.Contact360) momentCopy {
	if page.NextMeeting != nil {
		said.meetings.Mine = &activities.CardMeeting{
			ID:        ids.UUID(page.NextMeeting.ActivityId),
			StartsAt:  page.NextMeeting.StartsAt,
			Precision: string(page.NextMeeting.OccurredPrecision),
		}
		if page.NextMeeting.Subject != nil {
			said.meetings.Mine.Subject = *page.NextMeeting.Subject
		}
	}
	return said
}
