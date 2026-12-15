// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"context"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

func TestMeetingStepIsWrittenInEveryShippedLanguage(t *testing.T) {
	langcopytest.Census(t, meetingWords)
}

func TestThePrepStepOpensTheBriefOfItsMeeting(t *testing.T) {
	meeting := activities.BookedMeeting{ID: ids.NewV7(), Subject: "Contract review", StartsAt: time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC), Precision: "instant"}
	step := MeetingPrepStep(langcopy.For("en"), "test-v1", meeting)

	to := step.RecommendedAction.Destination
	if step.Rule != crmcontracts.ContactMomentRuleMeetingPrep || step.Headline != "Prepare for Contract review" {
		t.Errorf("step = %q (%s)", step.Headline, step.Rule)
	}
	if to == nil || to.Surface != crmcontracts.ContactMomentDestinationSurfaceMeetingBrief || to.EntityId == nil || ids.UUID(*to.EntityId) != meeting.ID {
		t.Errorf("action = %+v, want the brief of the meeting", step.RecommendedAction)
	}
	if step.RuleVersion == nil || *step.RuleVersion != "test-v1" {
		t.Errorf("rule version = %v, want the calling page's stamp", step.RuleVersion)
	}
}

func TestTheColleagueMeetingLineCountsSeveralAndNamesTheDay(t *testing.T) {
	now := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
	record := openapi_types.UUID(ids.NewV7())
	for name, tc := range map[string]struct {
		startsAt time.Time
		want     string
	}{
		"today":    {now.Add(2 * time.Hour), "2 colleagues have a meeting here today"},
		"tomorrow": {now.Add(26 * time.Hour), "2 colleagues have a meeting here tomorrow"},
		"later":    {now.Add(50 * time.Hour), "2 colleagues have a meeting here in 2 days"},
	} {
		var moment crmcontracts.ContactMoment
		meeting := activities.CardMeeting{
			BookedMeeting: activities.BookedMeeting{StartsAt: tc.startsAt},
			Colleagues:    []ids.UUID{ids.NewV7(), ids.NewV7()},
		}
		named, err := ColleagueMeeting(context.Background(), nil, langcopy.For("en"), time.UTC, now, meeting,
			crmcontracts.ContactMomentDestinationEntityTypeCompany, record, &moment)
		if err != nil || !named || moment.Headline != tc.want {
			t.Errorf("%s: line = %q (named %v, err %v), want %q", name, moment.Headline, named, err, tc.want)
		}
		to := moment.RecommendedAction.Destination
		if to == nil || to.Surface != crmcontracts.ContactMomentDestinationSurfaceMeetingList {
			t.Errorf("%s: action = %+v, want the meetings of the record", name, moment.RecommendedAction)
		}
	}
}

func TestADateOnlyMeetingNamesItsOwnDateInEveryZone(t *testing.T) {
	record := openapi_types.UUID(ids.NewV7())
	today := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		zone *time.Location
		now  time.Time
		want string
	}{
		"UTC+14 on the date":   {time.FixedZone("+14", 14*3600), time.Date(2026, 3, 2, 3, 0, 0, 0, time.UTC), "today"},
		"UTC+14 evening local": {time.FixedZone("+14", 14*3600), time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC), "today"},
		"UTC-12 on the date":   {time.FixedZone("-12", -12*3600), time.Date(2026, 3, 2, 20, 0, 0, 0, time.UTC), "today"},
		"UTC-12 day before":    {time.FixedZone("-12", -12*3600), time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC), "tomorrow"},
	} {
		var moment crmcontracts.ContactMoment
		meeting := activities.CardMeeting{
			BookedMeeting: activities.BookedMeeting{StartsAt: today, Precision: "day"},
			Colleagues:    []ids.UUID{ids.NewV7(), ids.NewV7()},
		}
		if _, err := ColleagueMeeting(context.Background(), nil, langcopy.For("en"), tc.zone, tc.now, meeting,
			crmcontracts.ContactMomentDestinationEntityTypeCompany, record, &moment); err != nil {
			t.Fatal(err)
		}
		if want := "2 colleagues have a meeting here " + tc.want; moment.Headline != want {
			t.Errorf("%s: line = %q, want %q", name, moment.Headline, want)
		}
	}
}
