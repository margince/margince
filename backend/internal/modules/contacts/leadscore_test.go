// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestLeadReadinessRequiresEvidenceForEachBand(t *testing.T) {
	now := time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, title string
		origin      SourceIntent
		activity    []string
		manual      []ScoreFactor
		want        int
	}{
		{"cold", "Intern", SourceIntentLow, nil, nil, 0},
		{"referral", "CEO", SourceIntentHigh, nil, nil, 35},
		{"fit ceiling", "CEO", SourceIntentHigh, nil, []ScoreFactor{{Factor: "manual:employees", Points: 10}}, 39},
		{"no engagement", "", SourceIntentNeutral, []string{"email_open", "link_click", "outbound"}, nil, 0},
		{"one way", "", SourceIntentNeutral, []string{"reply"}, nil, 20},
		{"one way flood", "CEO", SourceIntentHigh, []string{"reply", "reply", "reply", "reply"}, nil, 39},
		{"exchange", "", SourceIntentLow, []string{"outbound", "reply"}, nil, 40},
		{"exchange ceiling", "CEO", SourceIntentHigh, []string{"reply", "outbound", "reply", "reply", "reply"}, nil, 49},
		{"booking", "Manager", SourceIntentNeutral, []string{"meeting_booked", "reply"}, nil, 54},
		{"meeting", "", SourceIntentNeutral, []string{"meeting_held", "meeting_booked"}, nil, 55},
		{"no purchase proof", "CEO", SourceIntentHigh, []string{"outbound", "reply", "meeting_held", "meeting_held"}, nil, 59},
		{"estimate", "", SourceIntentNeutral, nil, []ScoreFactor{{Factor: "manual:buyer_evidence:purchase", Points: 95, SignalKind: "assumption"}}, 0},
		{"verified interest", "", SourceIntentLow, nil, []ScoreFactor{{Factor: "manual:buyer_evidence:interest", Points: 60, SignalKind: "fact"}}, 60},
		{"verified need", "CEO", SourceIntentHigh, []string{"meeting_held"}, []ScoreFactor{{Factor: "manual:buyer_evidence:need", Points: 80, SignalKind: "fact"}}, 94},
		{"agreed next step", "", SourceIntentNeutral, nil, []ScoreFactor{{Factor: "manual:buyer_evidence:purchase", Points: 95, SignalKind: "fact"}}, 95},
		{"commitment and fit", "Manager", SourceIntentNeutral, nil, []ScoreFactor{{Factor: "manual:buyer_evidence:purchase", Points: 95, SignalKind: "fact"}}, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var signals []BehavioralSignal
			for _, kind := range tc.activity {
				signals = append(signals, BehavioralSignal{Kind: kind, OccurredAt: now, ActivityID: ids.New[ids.ActivityKind]()})
			}
			got := scoreReadiness(tc.title, tc.origin, signals, tc.manual, now)
			var total float64
			for _, f := range got.Factors {
				total += f.Points
			}
			if got.Score != tc.want || total != got.RawSum || got.RoundedSum != tc.want {
				t.Fatalf("want %d, factors sum to %v: %+v", tc.want, total, got)
			}
			later := scoreReadiness(tc.title, tc.origin, signals, tc.manual, now.AddDate(1, 0, 0))
			if later.Score != got.Score {
				t.Fatalf("time alone changed readiness to %d", later.Score)
			}
		})
	}
}

// seededOriginIntents is the weighting the migration seeds. The unit scorer
// uses it as a fixture, and the integration test proves the seed and this table
// agree.
var seededOriginIntents = OriginIntents{
	"event": SourceIntentNeutral, "linkedin": SourceIntentNeutral, "other": SourceIntentNeutral,
	"referral": SourceIntentHigh, "partner": SourceIntentHigh, "website": SourceIntentHigh,
	"cold_outreach": SourceIntentLow,
}

// scoreLeadByOrigin scores a lead the way production does: the installation's
// weighting for its origin, with an empty origin meaning none recorded.
func scoreLeadByOrigin(title, origin string, signals []BehavioralSignal, now time.Time) (int, []ScoreFactor) {
	var key *string
	if origin != "" {
		key = &origin
	}
	scored := ScoreLeadDetail(title, seededOriginIntents.Of(key), signals, now)
	return scored.Score, scored.Factors
}

func TestOriginIntentsWeighOnlyAKnownOrigin(t *testing.T) {
	t.Parallel()
	intents := OriginIntents{"referral": SourceIntentHigh, "cold_outreach": SourceIntentLow}
	cases := map[string]SourceIntent{
		"referral":      SourceIntentHigh,
		"cold_outreach": SourceIntentLow,
		"retired_key":   SourceIntentNeutral,
		"import":        SourceIntentNeutral,
		"":              SourceIntentNeutral,
	}
	for origin, want := range cases {
		if got := intents.Of(&origin); got != want {
			t.Errorf("Of(%q) = %q, want %q", origin, got, want)
		}
	}
	if got := intents.Of(nil); got != SourceIntentNeutral {
		t.Errorf("Of(nil) = %q, want neutral: a lead nobody classified scores neutral", got)
	}
}

// A meeting booked ahead scores its base value, however far ahead it is.
func TestABookingAheadScoresItsBaseValue(t *testing.T) {
	now := time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC)
	for _, ahead := range []int{30, 90} {
		booking := []BehavioralSignal{{Kind: "meeting_booked", OccurredAt: now.AddDate(0, 0, ahead)}}
		if score, _ := scoreLeadByOrigin("", "", booking, now); score != behavioralMeetingBooked {
			t.Errorf("a booking %d days ahead scores %d, want its base %d", ahead, score, behavioralMeetingBooked)
		}
	}
}

func TestLeadRoleCountsOnceAndBelongsToTheLead(t *testing.T) {
	for _, tc := range []struct {
		title  string
		points int
		factor string
	}{
		{"Executive Assistant to Chief Executive Officer", 0, ""},
		{"Assistant to the CEO", 0, ""},
		{"Chief of Staff", 0, ""},
		{"Studio", 0, ""},
		{"Restaurant Owner", 15, "decision_maker_title"},
		{"Agency Owner", 15, "decision_maker_title"},
		{"Partner & Owner", 15, "decision_maker_title"},
		{"Manager / Owner", 15, "decision_maker_title"},
		{"Process Owner", 0, ""},
		{"Product Owner & CEO", 15, "decision_maker_title"},
		{"CEO, former VP Sales", 15, "decision_maker_title"},
		{"Founder | former consultant", 15, "decision_maker_title"},
		{"Former CEO", 0, ""},
		{"Retired director / manager", 5, "manager_title"},
		{"EA to the CEO", 0, ""},
		{"PA to the Managing Director", 0, ""},
		{"CCO", 15, "decision_maker_title"},
		{"Cofounder", 15, "decision_maker_title"},
		{"President and Owner", 15, "decision_maker_title"},
		{"Small Business Owner", 15, "decision_maker_title"},
		{"Vertriebsleiterin", 10, "department_lead_title"},
		{"Projektleiter", 5, "manager_title"},
		{"Product Owner", 5, "manager_title"},
		{"Business Development Manager", 5, "manager_title"},
		{"Head of Sales", 10, "department_lead_title"},
		{"Operations Director", 10, "department_lead_title"},
		{"Geschäftsführerin / Managing Director", 15, "decision_maker_title"},
		{"Co-founder & CTO", 15, "decision_maker_title"},
	} {
		got := ScoreLeadDetail(tc.title, SourceIntentNeutral, nil, time.Time{})
		if got.Score != tc.points || len(got.Factors) > 1 || (len(got.Factors) == 1 && got.Factors[0].Factor != tc.factor) {
			t.Errorf("%q scored %+v", tc.title, got)
		}
	}
}

func TestHomeScoreMaskWithholdsItsReasons(t *testing.T) {
	lead := HomeLead{Score: 25, ScoreReason: new("reply"), ScoreOverrideReason: new("Contacted sales")}
	homeLeadWithheld[maskScore](&lead)
	if lead.Score != 0 || lead.ScoreReason != nil || lead.ScoreOverrideReason != nil {
		t.Fatal("masked score disclosed its evidence")
	}
}
