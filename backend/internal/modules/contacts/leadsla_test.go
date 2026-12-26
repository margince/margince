// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// The derived state follows the §18.1 arithmetic against a pinned clock, and
// an answered or closed lead owes nothing.
func TestLeadSLAFieldsFollowTheClock(t *testing.T) {
	now := time.Date(2026, 8, 18, 12, 0, 0, 0, time.UTC)
	routed := now.Add(-DefaultFirstResponseTarget + 10*time.Minute)
	responded := now.Add(-time.Minute)
	closed := now

	cases := map[string]struct {
		created                 time.Time
		firstResponse, archived *time.Time
		want                    *commonapi.LeadSlaState
	}{
		"fresh, clock from created_at": {created: now.Add(-time.Hour), want: new(commonapi.LeadSlaStateLeadSlaStateWithinTarget)},
		"inside the last quarter":      {created: routed, want: new(commonapi.LeadSlaStateLeadSlaStateAtRisk)},
		"past the deadline":            {created: now.Add(-DefaultFirstResponseTarget - time.Minute), want: new(commonapi.LeadSlaStateLeadSlaStateBreached)},
		"answered leads owe nothing":   {created: now.Add(-48 * time.Hour), firstResponse: &responded, want: nil},
		"closed leads owe nothing":     {created: now.Add(-48 * time.Hour), archived: &closed, want: nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			clock := leadClock{arrived: tc.created}
			deadline, got := leadSLAFields(now, leadSLAPolicy{enabled: true, target: DefaultFirstResponseTarget}, clock, tc.firstResponse, tc.archived)
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("sla_state = %v, want %v", got, tc.want)
			}
			if tc.archived == nil && deadline == nil {
				t.Fatal("an open lead always carries its deadline")
			}
			offDeadline, offState := leadSLAFields(now, leadSLAPolicy{target: DefaultFirstResponseTarget}, clock, tc.firstResponse, tc.archived)
			if offDeadline != nil || offState != nil {
				t.Fatalf("with the target switched off a lead carries no SLA field, got deadline %v state %v", offDeadline, offState)
			}
		})
	}
}

// What counts as a first response (§18.1): a human's outbound always; an
// agent's only when the lead had already written in — a cold touch with
// nothing to respond to is not a response. A note counts exactly when the
// ladder counts it (humanLoggedNote): typed by a human, source manual. A call
// typed that way counts when it reached somebody.
func TestIsFirstResponseActivity(t *testing.T) {
	cases := map[string]struct {
		touch leadResponseTouch
		want  bool
	}{
		"human outbound":                  {leadResponseTouch{direction: "outbound", capturedBy: "human:u1"}, true},
		"agent reply to an inbound":       {leadResponseTouch{direction: "outbound", capturedBy: "agent:sdr", hadInbound: true}, true},
		"agent cold outbound":             {leadResponseTouch{direction: "outbound", capturedBy: "agent:sdr"}, false},
		"a call nobody answered":          {leadResponseTouch{kind: "call", direction: "outbound", capturedBy: "human:u1", callOutcome: "not_reached"}, false},
		"a call that ended in voicemail":  {leadResponseTouch{kind: "call", direction: "outbound", capturedBy: "human:u1", callOutcome: "voicemail"}, false},
		"a call to call back later":       {leadResponseTouch{kind: "call", direction: "outbound", capturedBy: "human:u1", callOutcome: "call_back_later"}, false},
		"a call put through":              {leadResponseTouch{kind: "call", direction: "outbound", capturedBy: "human:u1", callOutcome: "put_through"}, true},
		"a call with no outcome":          {leadResponseTouch{kind: "call", direction: "outbound", capturedBy: "human:u1"}, true},
		"a call that reached the lead":    {leadResponseTouch{kind: "call", direction: "outbound", capturedBy: "human:u1", callOutcome: "reached"}, true},
		"inbound is the lead's, not ours": {leadResponseTouch{direction: "inbound", capturedBy: "human:u1"}, false},
		"a rep's logged call, reached":    {leadResponseTouch{kind: "call", source: "manual", capturedBy: "human:u1", callOutcome: "reached"}, true},
		"a rep's logged call, voicemail":  {leadResponseTouch{kind: "call", source: "manual", capturedBy: "human:u1", callOutcome: "voicemail"}, false},
		"a rep's call with no outcome":    {leadResponseTouch{kind: "call", source: "manual", capturedBy: "human:u1"}, false},
		"an imported call, reached":       {leadResponseTouch{kind: "call", source: "mirror:legacy_crm:a1", capturedBy: "human:op", callOutcome: "reached"}, false},
		"an agent's logged call, reached": {leadResponseTouch{kind: "call", source: "manual", capturedBy: "agent:sdr", callOutcome: "reached"}, false},
		"a rep's composer note":           {leadResponseTouch{kind: "note", source: "manual", capturedBy: "human:u1"}, true},
		"an imported note":                {leadResponseTouch{kind: "note", source: "mirror:legacy_crm:a1", capturedBy: "human:op"}, false},
		"an agent's note":                 {leadResponseTouch{kind: "note", source: "manual", capturedBy: "agent:sdr"}, false},
	}
	for name, tc := range cases {
		if got := isFirstResponseActivity(tc.touch); got != tc.want {
			t.Errorf("%s: got %t, want %t", name, got, tc.want)
		}
	}
}
