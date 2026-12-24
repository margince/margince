// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

func TestOnlyChangedFollowupEvidenceHoldsAScheduledMessage(t *testing.T) {
	created := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	done := true
	canceled := commonapi.ActivityMeetingStatusCanceled
	for _, scenario := range []struct {
		source commonapi.Activity
		want   string
	}{
		{commonapi.Activity{Kind: commonapi.ActivityKindTask, UpdatedAt: created.Add(-time.Hour), IsDone: &done}, ""},
		{commonapi.Activity{Kind: commonapi.ActivityKindTask, UpdatedAt: created.Add(time.Hour), IsDone: &done}, HeldFollowupSettled},
		{commonapi.Activity{Kind: commonapi.ActivityKindMeeting, UpdatedAt: created.Add(time.Hour), MeetingStatus: &canceled}, HeldMeetingCanceled},
		{commonapi.Activity{Kind: commonapi.ActivityKindTask, UpdatedAt: created.Add(time.Hour)}, ""},
		{commonapi.Activity{Kind: commonapi.ActivityKindMeeting, UpdatedAt: created.Add(time.Hour), IsDone: &done}, ""},
	} {
		if got := changedFollowup(scenario.source, created); got != scenario.want {
			t.Errorf("context hold = %s, want %s", got, scenario.want)
		}
	}
}
