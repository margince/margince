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

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/elapsed"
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
	PrepareWhy: langcopy.Phrase{En: "Prepare before the meeting, not after.", De: "Vor der Besprechung vorbereiten, nicht danach.", Vi: "Chuẩn bị trước cuộc họp, không phải sau đó."},
	Brief:      langcopy.Phrase{En: "Open meeting brief", De: "Besprechungsvorbereitung öffnen", Vi: "Mở bản tóm tắt trước cuộc họp"},
	Agenda:     langcopy.Phrase{En: "Draft agenda", De: "Tagesordnung entwerfen", Vi: "Soạn chương trình họp"},
	Named: langcopy.Phrase{
		En: "%[1]s has a meeting here %[2]s", De: "%[1]s hat %[2]s hier eine Besprechung", Vi: "%[1]s có cuộc họp ở đây %[2]s"},
	Unnamed: langcopy.Phrase{
		En: "A colleague has a meeting here %[2]s", De: "Ein Teammitglied hat %[2]s hier eine Besprechung", Vi: "Một đồng nghiệp có cuộc họp ở đây %[2]s"},
	Several: langcopy.Phrase{
		En: "%[1]d colleagues have a meeting here %[2]s", De: "%[1]d Teammitglieder haben %[2]s hier eine Besprechung", Vi: "%[1]d đồng nghiệp có cuộc họp ở đây %[2]s"},
	NotYours:     langcopy.Phrase{En: "You are not in this meeting.", De: "Du bist bei dieser Besprechung nicht dabei.", Vi: "Bạn không tham dự cuộc họp này."},
	OpenMeetings: langcopy.Phrase{En: "Open the meetings", De: "Besprechungen öffnen", Vi: "Mở danh sách cuộc họp"},
	Today:        langcopy.Phrase{En: "today", De: "heute", Vi: "hôm nay"},
	Tomorrow:     langcopy.Phrase{En: "tomorrow", De: "morgen", Vi: "ngày mai"},
	InDays:       langcopy.Phrase{En: "in %d days", De: "in %d Tagen", Vi: "sau %d ngày"},
}

// MeetingPrepStep draws the card for a meeting the reader attends. ruleVersion
// is the calling page's own stamp, so a page that changes a rule marks every
// card it drew before.
func MeetingPrepStep(said langcopy.Spoken, ruleVersion string, meeting activities.BookedMeeting) crmcontracts.ContactMoment {
	label := meeting.Subject
	if label == "" {
		label = said.Say(meetingWords.Meeting)
	}
	id := openapi_types.UUID(meeting.ID)
	startsAt := meeting.StartsAt
	precision := crmcontracts.OccurredPrecision(meeting.Precision)
	evidence := []crmcontracts.ContactMomentEvidence{{
		Type:              crmcontracts.ContactMomentEvidenceTypeActivity,
		Id:                &id,
		Label:             label,
		ObservedAt:        &startsAt,
		ObservedPrecision: &precision,
	}}
	return crmcontracts.ContactMoment{
		ClaimKey:            "moment:meeting_prep",
		Rule:                crmcontracts.ContactMomentRuleMeetingPrep,
		RuleVersion:         &ruleVersion,
		EvidenceFingerprint: owedwork.Fingerprint([]owedwork.Mark{{Kind: string(evidence[0].Type), ID: id.String(), At: &startsAt}}),
		Headline:            fmt.Sprintf(said.Say(meetingWords.Prepare), label),
		WhyNow:              said.Say(meetingWords.PrepareWhy),
		Confidence:          crmcontracts.ContactMomentConfidenceObservedFact,
		Evidence:            evidence,
		FreshnessAt:         &startsAt,
		RecommendedAction: crmcontracts.ContactMomentAction{
			Kind:  crmcontracts.ContactMomentActionKindOpenMeetingBrief,
			Label: said.Say(meetingWords.Brief),
			State: crmcontracts.ContactMomentActionStateAvailable,
			Destination: &crmcontracts.ContactMomentDestination{
				Surface:    crmcontracts.ContactMomentDestinationSurfaceMeetingBrief,
				EntityType: new(crmcontracts.ContactMomentDestinationEntityTypeActivity),
				EntityId:   &id,
			},
		},
		SecondaryActions: &[]crmcontracts.ContactMomentAction{{
			Kind:  crmcontracts.ContactMomentActionKindDraftReply,
			Label: said.Say(meetingWords.Agenda),
			State: crmcontracts.ContactMomentActionStateWillConfirm,
			Destination: &crmcontracts.ContactMomentDestination{
				Surface: crmcontracts.ContactMomentDestinationSurfaceComposer,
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
	meeting activities.CardMeeting, record crmcontracts.ContactMomentDestinationEntityType,
	recordID openapi_types.UUID, moment *crmcontracts.ContactMoment,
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
	moment.RecommendedAction = crmcontracts.ContactMomentAction{
		Kind:  crmcontracts.ContactMomentActionKindOpenRecord,
		Label: said.Say(meetingWords.OpenMeetings),
		State: crmcontracts.ContactMomentActionStateAvailable,
		Destination: &crmcontracts.ContactMomentDestination{
			Surface:    crmcontracts.ContactMomentDestinationSurfaceMeetingList,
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
	today := elapsed.CalendarDay(now, zone)
	var days int
	if occurredday.IsDay(meeting.Precision) {
		days = int(occurredday.Date(meeting.StartsAt).Sub(today).Hours() / 24)
	} else {
		days = elapsed.Days(now, meeting.StartsAt, zone)
	}
	switch {
	case days <= 0:
		return said.Say(meetingWords.Today)
	case days == 1:
		return said.Say(meetingWords.Tomorrow)
	default:
		return fmt.Sprintf(said.Say(meetingWords.InDays), days)
	}
}
