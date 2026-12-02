// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"fmt"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

const kindMeeting = string(crmcontracts.ActivityKindMeeting)

var citationWords = struct {
	Dated                                    langcopy.Phrase
	Message, Email, Meeting, Call, Note, Any langcopy.Phrase
}{
	Dated:   langcopy.Phrase{En: "%s, %s", De: "%s, %s", Vi: "%s, %s"},
	Message: langcopy.Phrase{En: "Message", De: "Nachricht", Vi: "Tin nhắn"},
	Email:   langcopy.Phrase{En: "Email", De: "E-Mail", Vi: "Email"},
	Meeting: langcopy.Phrase{En: "Meeting", De: "Termin", Vi: "Cuộc họp"},
	Call:    langcopy.Phrase{En: "Call", De: "Anruf", Vi: "Cuộc gọi"},
	Note:    langcopy.Phrase{En: "Note", De: "Notiz", Vi: "Ghi chú"},
	Any:     langcopy.Phrase{En: "Conversation", De: "Gespräch", Vi: "Trao đổi"},
}

// activityName is a cited conversation's subject, or its kind and day when it
// has no subject, as a chat message never does.
func (said briefCopy) activityName(row citedActivity) string {
	if row.subject != "" {
		return row.subject
	}
	kind := said.Say(citationKind(row.kind))
	switch {
	case row.at != nil:
		return fmt.Sprintf(said.Say(citationWords.Dated), kind, said.dates.Day(*row.at))
	case row.day != nil:
		return fmt.Sprintf(said.Say(citationWords.Dated), kind, said.dates.CalendarDay(*row.day))
	default:
		return kind
	}
}

func citationKind(kind string) langcopy.Phrase {
	switch crmcontracts.ActivityKind(kind) {
	case crmcontracts.ActivityKindMessage:
		return citationWords.Message
	case crmcontracts.ActivityKindEmail:
		return citationWords.Email
	case crmcontracts.ActivityKindMeeting:
		return citationWords.Meeting
	case crmcontracts.ActivityKindCall:
		return citationWords.Call
	case crmcontracts.ActivityKindNote:
		return citationWords.Note
	default:
		return citationWords.Any
	}
}

// attendeeName is the name of the attendee a contact citation names, or "".
func attendeeName(in Input, contactID string) string {
	for _, attendee := range in.Attendees {
		if attendee.ContactID == contactID {
			return attendee.FullName
		}
	}
	return ""
}
