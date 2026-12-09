// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"fmt"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

const kindMeeting = string(crmcontracts.ActivityKindMeeting)

// kindAndDay is the same in every language: the kind, then the day.
const kindAndDay = "%s, %s"

// unknownKindWord names a conversation whose kind the brief has no word for.
var unknownKindWord = langcopy.Phrase{En: "Conversation", De: "Gespräch", Vi: "Trao đổi"}

// activityName is a cited conversation's subject, or its kind and day when it
// has no subject, as a chat message never does.
func (said briefCopy) activityName(row citedActivity) string {
	if row.subject != "" {
		return row.subject
	}
	kind := said.citationKind(row.kind)
	switch {
	case row.at != nil:
		return fmt.Sprintf(kindAndDay, kind, said.dates.Day(*row.at))
	case row.day != nil:
		return fmt.Sprintf(kindAndDay, kind, said.dates.CalendarDay(*row.day))
	default:
		return kind
	}
}

// citationKind is the kind word the rest of the brief uses, capitalised to
// lead a label.
func (said briefCopy) citationKind(kind string) string {
	phrase, ok := activityWords[crmcontracts.ActivityKind(kind)]
	if !ok {
		return said.Say(unknownKindWord)
	}
	return upperFirst(said.Say(phrase))
}

// attendeeName is the name of the attendee a contact or lead citation names,
// or "".
func attendeeName(in Input, cited Evidence) string {
	for _, attendee := range in.Attendees {
		if attendee.cite() == cited {
			return attendee.FullName
		}
	}
	return ""
}
