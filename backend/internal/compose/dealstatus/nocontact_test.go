// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

const noContactShown = "No exchange is shown in this deal’s recent history"

// A note or an unheld meeting does not prove that contact took place.
func TestRecentHistoryDoesNotClaimThatNoContactEverHappened(t *testing.T) {
	canceled := commonapi.ActivityMeetingStatusCanceled
	called := act(commonapi.ActivityKindMeeting, testNow.AddDate(0, 0, -2))
	called.MeetingStatus = &canceled

	for name, timeline := range map[string][]commonapi.Activity{
		"a note":             {act(commonapi.ActivityKindNote, testNow.AddDate(0, 0, -1))},
		"a booked meeting":   {act(commonapi.ActivityKindMeeting, testNow.AddDate(0, 0, 3))},
		"a canceled meeting": {called},
	} {
		t.Run(name, func(t *testing.T) {
			f := facts{deal: openDeal(), now: testNow, loc: time.UTC, timeline: timeline}
			texts := []string{nextStepReason(f)}
			for _, l := range storyLines(f) {
				texts = append(texts, l.Text)
			}
			for _, text := range texts {
				if strings.Contains(text, "Nothing has been logged") {
					t.Errorf("a deal with %s was told %q", name, text)
				}
			}
			if got := nextStepReason(f); !strings.Contains(got, noContactShown) {
				t.Errorf("next step reason %q does not say what is missing", got)
			}
			if got := storyLines(f)[1].Text; got != noContactShown+"." {
				t.Errorf("story line %q, want %q", got, noContactShown+".")
			}
		})
	}
}

// A past meeting nobody called off is the deal's last contact, whether or not
// anyone reported it held. A meeting still to come, a canceled one and a
// no-show are not.
func TestAPastMeetingNobodyCalledOffIsTheLastContact(t *testing.T) {
	status := func(s commonapi.ActivityMeetingStatus, at time.Time) commonapi.Activity {
		a := act(commonapi.ActivityKindMeeting, at)
		a.MeetingStatus = &s
		return a
	}
	past, ahead := testNow.AddDate(0, 0, -2), testNow.AddDate(0, 0, 3)
	for name, tc := range map[string]struct {
		meeting commonapi.Activity
		want    bool
	}{
		"a past meeting nobody reported": {act(commonapi.ActivityKindMeeting, past), true},
		"a held meeting":                 {status(commonapi.ActivityMeetingStatusHeld, past), true},
		"a meeting still to come":        {status(commonapi.ActivityMeetingStatusBooked, ahead), false},
		"a canceled meeting":             {status(commonapi.ActivityMeetingStatusCanceled, past), false},
		"a no-show":                      {status(commonapi.ActivityMeetingStatusNoShow, past), false},
	} {
		f := facts{deal: openDeal(), now: testNow, loc: time.UTC, timeline: []commonapi.Activity{tc.meeting}}
		if _, got := lastContact(f); got != tc.want {
			t.Errorf("%s is the last contact: %v, want %v", name, got, tc.want)
		}
	}
}
