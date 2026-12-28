// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

// The meeting step both record cards lead with.
//
// A reader who sits in a meeting within MeetingHorizonHours is told to prepare
// for it. A reader who does not is never told that: they get one quiet line
// that names who holds the meeting.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

// MeetingHorizonHours is how far ahead a meeting is worth preparing for. The
// prep step is worth something only while there is still time to act on it.
const MeetingHorizonHours = 72

// PrefillIntent is the prefill key a composer reads to know what it is opening
// for. One spelling, because a typo is a silently empty drawer.
const PrefillIntent = "intent"

const agendaIntent = "agenda"

var meetingWords = struct {
	Meeting, Prepare, PrepareWhy, Brief, Agenda     langcopy.Phrase
	Named, Unnamed, Several, NotYours, OpenMeetings langcopy.Phrase
	Today, Tomorrow, InDays                         langcopy.Phrase
}{
	Meeting:    langcopy.Phrase{En: "Meeting", De: "die Besprechung", Vi: "Cuộc họp"},
	Prepare:    langcopy.Phrase{En: "Prepare for %s", De: "Auf %s vorbereiten", Vi: "Chuẩn bị cho %s"},
	PrepareWhy: langcopy.Phrase{En: "You meet %s.", De: "Der Termin ist %s.", Vi: "Bạn có cuộc họp %s."},
	Brief:      langcopy.Phrase{En: "Open meeting brief", De: "Besprechungsvorbereitung öffnen", Vi: "Mở bản tóm tắt trước cuộc họp"},
	Agenda:     langcopy.Phrase{En: "Draft agenda", De: "Tagesordnung entwerfen", Vi: "Soạn chương trình họp"},
	Named: langcopy.Phrase{
		En: "%[1]s has a meeting here %[2]s", De: "%[1]s hat %[2]s hier eine Besprechung", Vi: "%[1]s có cuộc họp ở đây %[2]s",
	},
	Unnamed: langcopy.Phrase{
		En: "A colleague has a meeting here %[2]s", De: "Ein Teammitglied hat %[2]s hier eine Besprechung", Vi: "Một đồng nghiệp có cuộc họp ở đây %[2]s",
	},
	Several: langcopy.Phrase{
		En: "%[1]d colleagues have a meeting here %[2]s", De: "%[1]d Teammitglieder haben %[2]s hier eine Besprechung", Vi: "%[1]d đồng nghiệp có cuộc họp ở đây %[2]s",
	},
	NotYours:     langcopy.Phrase{En: "You are not in this meeting.", De: "Du bist bei dieser Besprechung nicht dabei.", Vi: "Bạn không tham dự cuộc họp này."},
	OpenMeetings: langcopy.Phrase{En: "Open the meetings", De: "Besprechungen öffnen", Vi: "Mở danh sách cuộc họp"},
	Today:        langcopy.Phrase{En: "today", De: "heute", Vi: "hôm nay"},
	Tomorrow:     langcopy.Phrase{En: "tomorrow", De: "morgen", Vi: "ngày mai"},
	InDays:       langcopy.Phrase{En: "in %d days", De: "in %d Tagen", Vi: "sau %d ngày"},
}

// MeetingPrepStep draws the card for a meeting the reader attends. ruleVersion
// is the calling page's own stamp, so a page that changes a rule marks every
// card it drew before.
func MeetingPrepStep(said langcopy.Spoken, ruleVersion string, meeting activities.BookedMeeting) commonapi.ContactMoment {
	label := meeting.Subject
	if label == "" {
		label = said.Say(meetingWords.Meeting)
	}
	id := openapi_types.UUID(meeting.ID)
	startsAt := meeting.StartsAt
	precision := commonapi.OccurredPrecision(meeting.Precision)
	evidence := []commonapi.ContactMomentEvidence{{
		Type:              commonapi.ContactMomentEvidenceTypeActivity,
		Id:                &id,
		Label:             label,
		ObservedAt:        &startsAt,
		ObservedPrecision: &precision,
	}}
	return commonapi.ContactMoment{
		ClaimKey:            "moment:meeting_prep",
		Rule:                commonapi.ContactMomentRuleMeetingPrep,
		RuleVersion:         &ruleVersion,
		EvidenceFingerprint: owedwork.Fingerprint([]owedwork.Mark{{Kind: string(evidence[0].Type), ID: id.String(), At: &startsAt}}),
		Headline:            fmt.Sprintf(said.Say(meetingWords.Prepare), label),
		Confidence:          commonapi.ContactMomentConfidenceObservedFact,
		Evidence:            evidence,
		FreshnessAt:         &startsAt,
		RecommendedAction: commonapi.ContactMomentAction{
			Kind:  commonapi.ContactMomentActionKindOpenMeetingBrief,
			Label: said.Say(meetingWords.Brief),
			State: commonapi.ContactMomentActionStateAvailable,
			Destination: &commonapi.ContactMomentDestination{
				Surface:    commonapi.ContactMomentDestinationSurfaceMeetingBrief,
				EntityType: new(commonapi.ContactMomentDestinationEntityTypeActivity),
				EntityId:   &id,
			},
		},
		SecondaryActions: &[]commonapi.ContactMomentAction{{
			Kind:  commonapi.ContactMomentActionKindDraftReply,
			Label: said.Say(meetingWords.Agenda),
			State: commonapi.ContactMomentActionStateWillConfirm,
			Destination: &commonapi.ContactMomentDestination{
				Surface: commonapi.ContactMomentDestinationSurfaceComposer,
				Prefill: new(map[string]string{PrefillIntent: agendaIntent}),
			},
		}},
	}
}

// ColleagueMeeting turns a quiet card into one line naming who holds a meeting
// the reader is not in. The line opens the record's meetings and never asks
// the reader to prepare. The meeting goes before the colleagues' open tasks,
// so a caller applies this first and skips ColleagueWork when it answers true.
func ColleagueMeeting(
	ctx context.Context, tx pgx.Tx, said langcopy.Spoken, zone *time.Location, now time.Time,
	meeting activities.CardMeeting, record commonapi.ContactMomentDestinationEntityType,
	recordID openapi_types.UUID, moment *commonapi.ContactMoment,
) (bool, error) {
	if len(meeting.Colleagues) == 0 {
		return false, nil
	}
	name := ""
	if len(meeting.Colleagues) == 1 {
		var err error
		if name, err = liveMemberName(ctx, tx, meeting.Colleagues[0]); err != nil {
			return false, err
		}
	}
	when := meetingDay(said, zone, now, meeting.BookedMeeting)
	switch {
	case len(meeting.Colleagues) > 1:
		moment.Headline = fmt.Sprintf(said.Say(meetingWords.Several), len(meeting.Colleagues), when)
	case name == "":
		moment.Headline = fmt.Sprintf(said.Say(meetingWords.Unnamed), "", when)
	default:
		moment.Headline = fmt.Sprintf(said.Say(meetingWords.Named), name, when)
	}
	moment.WhyNow = said.Say(meetingWords.NotYours)
	moment.RecommendedAction = commonapi.ContactMomentAction{
		Kind:  commonapi.ContactMomentActionKindOpenRecord,
		Label: said.Say(meetingWords.OpenMeetings),
		State: commonapi.ContactMomentActionStateAvailable,
		Destination: &commonapi.ContactMomentDestination{
			Surface:    commonapi.ContactMomentDestinationSurfaceMeetingList,
			EntityType: &record,
			EntityId:   &recordID,
		},
	}
	return true, nil
}

// meetingDay names the calendar day in the installation zone. A date-only
// meeting stores noon UTC of its date, so it is compared by that date and
// never as an instant.
func meetingDay(said langcopy.Spoken, zone *time.Location, now time.Time, meeting activities.BookedMeeting) string {
	days := -occurredday.DaysSince(occurredday.Moment{At: meeting.StartsAt, DateOnly: occurredday.IsDay(meeting.Precision)}, now, zone)
	switch {
	case days <= 0:
		return said.Say(meetingWords.Today)
	case days == 1:
		return said.Say(meetingWords.Tomorrow)
	default:
		return fmt.Sprintf(said.Say(meetingWords.InDays), days)
	}
}

// MeetingPrepReason ties the reminder to the booked meeting.
func MeetingPrepReason(said langcopy.Spoken, zone *time.Location, now time.Time, meeting activities.BookedMeeting) string {
	return fmt.Sprintf(said.Say(meetingWords.PrepareWhy), meetingDay(said, zone, now, meeting))
}
