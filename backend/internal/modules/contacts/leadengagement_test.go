// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"
	"time"
)

func TestEngagementIsCurrentForSixtyDaysUnlessARepConfirmedTheBuyer(t *testing.T) {
	now := time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC)
	edge, past := new(now.AddDate(0, 0, -60)), new(now.AddDate(0, 0, -61))
	for name, tc := range map[string]struct {
		lead HomeLead
		want bool
	}{
		"message on the last day": {HomeLead{HasEngagement: true, Score: 20, LastInboundAt: edge}, true},
		"message a day too old":   {HomeLead{HasEngagement: true, Score: 20, LastInboundAt: past}, false},
		"meeting on the last day": {HomeLead{HasEngagement: true, Score: 50, LastMeetingAt: edge}, true},
		"meeting a day too old":   {HomeLead{HasEngagement: true, Score: 50, LastMeetingAt: past}, false},
		"only our own mail":       {HomeLead{HasEngagement: true, Score: 40, LastInboundAt: past, LastOutboundAt: &now, LastActivityAt: &now}, false},
		"confirmed buyer":         {HomeLead{HasEngagement: true, Score: 60, ScoreReason: new(buyerFactorPrefix + "interest"), LastInboundAt: past}, true},
		"score set to zero":       {HomeLead{HasEngagement: true, LastInboundAt: edge}, false},
		"evidence withheld":       {HomeLead{Score: 50, LastMeetingAt: edge}, false},
	} {
		if got := tc.lead.CurrentEngagement(now); got != tc.want {
			t.Errorf("%s: current = %v, want %v", name, got, tc.want)
		}
	}
}
