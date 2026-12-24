// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// brokenAnswer replaces one named answer, or drops it when with is nil.
type brokenAnswer struct {
	*instructionModel
	name string
	with *decision.Answer
}

func (m brokenAnswer) DecideMail(ctx context.Context, site string, q decision.Request, s *model.Subjects) (decision.Response, error) {
	resp, err := m.instructionModel.DecideMail(ctx, site, q, s)
	if err == nil {
		delete(resp.Answers, m.name)
		if m.with != nil {
			resp.Answers[m.name] = *m.with
		}
	}
	return resp, err
}

func newsletterSnapshot(now time.Time) activities.MailSnapshot {
	s := guidedSnapshot(now)
	s.Evidence.Authored = "Our weekly vendor newsletter covers this month's discounts."
	return s
}

func TestPreferencesOnPartialSensitiveAndUndecidedMail(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	attached := func(s *activities.MailSnapshot) { s.Evidence.DocumentState = "unread" }
	long := func(s *activities.MailSnapshot) { s.Evidence.Excerpt = true }
	broadcast := func(s *activities.MailSnapshot) { long(s); s.Evidence.Delivery.List = true }
	whole := func(*activities.MailSnapshot) {}
	for _, tc := range []struct {
		name                           string
		shape                          func(*activities.MailSnapshot)
		work, action, protection, note string
		want                           string
		calls                          int
	}{
		{"inclusion with an attached file", attached, "no", "no", "no", "yes", ownerWorkLabel, 1},
		{"inclusion of long mail", long, "no", "no", "no", "yes", ownerWorkLabel, 1},
		{"inclusion of a long bulk mail", broadcast, "no", "no", "no", "yes", ownerWorkLabel, 1},
		{"exclusion with an attached file", attached, "yes", "no", "no", "no", ownerWorkLabel, 1},
		{"exclusion of long mail", long, "yes", "no", "no", "no", ownerWorkLabel, 1},
		{"exclusion of sensitive work", whole, "yes", "no", "yes", "no", mailNoise, 1},
		{"exclusion of sensitive non-work", whole, "no", "no", "yes", "no", mailNoise, 1},
		{"sensitive non-work without a match", whole, "no", "no", "yes", "none", mailUnresolved, 1},
		{"exclusion of a sensitive request", whole, "yes", "yes", "yes", "no", ownerWorkLabel, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newsletterSnapshot(now)
			tc.shape(&s)
			client := instructionScript(tc.work, tc.action, "none", tc.note)
			client.choices["protection"] = tc.protection
			if tc.action == "yes" {
				s.Evidence.Authored = "Please approve the revised schedule."
				client.choices["clause"] = "s01"
				client.review = `{"Work":"yes","Protection":"yes","Action":"yes","Topic":"business","Kind":"request","Clause":"Please approve the revised schedule."}`
			}
			g := ai.NewGuidance(ai.Layer{Source: ai.LayerMember, Instruction: "A rule about the vendor newsletter."})
			got, err := runOwnerAssessmentFor(t.Context(), client, s, ids.UUID{}, now, func() error { return nil }, g)
			if err != nil || got.Assessment.Work != tc.want {
				t.Fatalf("result %+v err %v, want %s", got, err, tc.want)
			}
			if tc.calls != 0 && client.calls != tc.calls {
				t.Fatalf("calls %d, want %d", client.calls, tc.calls)
			}
		})
	}
}

func TestAnExclusionSettlesUndecidedWorkButNotAnUndecidedAction(t *testing.T) {
	for _, tc := range []struct{ action, want string }{{"no", "no"}, {ownerAbstain, ownerAbstain}, {"yes", ownerAbstain}} {
		if got := maileval.PreferredWork(ownerAbstain, tc.action, "no", false); got != tc.want {
			t.Errorf("action %s: got %s, want %s", tc.action, got, tc.want)
		}
	}
}

func TestLongBulkMailIsOnlyReadWhenARuleCouldIncludeIt(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	s := newsletterSnapshot(now)
	s.Evidence.Excerpt, s.Evidence.Delivery.List = true, true
	for _, g := range []*ai.Guidance{nil, ai.NewGuidance(ai.Layer{Source: ai.LayerMember, CountAsNotBusiness: []string{ownerMarketingTopic}})} {
		client := instructionScript("no", "no", ownerMarketingTopic, "none")
		if _, err := runOwnerAssessmentFor(t.Context(), client, s, ids.UUID{}, now, func() error { return nil }, g); err != nil || client.calls != 0 {
			t.Fatalf("calls %d err %v", client.calls, err)
		}
	}
}

func TestAnUnusablePreferenceAnswerKeepsTheDecisionAndDropsEveryRule(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	// The workspace excludes this mail; the member's note may be the exception.
	g := ai.NewGuidance(
		ai.Layer{Source: ai.LayerWorkspace, CountAsNotBusiness: []string{ownerMarketingTopic}},
		ai.Layer{Source: ai.LayerMember, Instruction: "Keep the vendor newsletter."},
	)
	for name, answer := range map[string]*decision.Answer{
		"missing": nil, "off-list": {Choice: "maybe", Confidence: .97}, "no confidence": {Choice: "none"},
	} {
		for _, question := range []string{ai.LayerMember, preferenceKind} {
			client := brokenAnswer{instructionScript("yes", "no", ownerMarketingTopic, "none"), question, answer}
			got, err := runOwnerAssessmentFor(t.Context(), client, newsletterSnapshot(now), ids.UUID{}, now, func() error { return nil }, g)
			if err != nil || got.Assessment.Work != ownerWorkLabel {
				t.Errorf("%s %s: %+v err %v", name, question, got, err)
			}
		}
		core := brokenAnswer{instructionScript("yes", "no", "none", "yes"), "protection", answer}
		if got, err := runOwnerAssessmentFor(t.Context(), core, newsletterSnapshot(now), ids.UUID{}, now, func() error { return nil }, g); err == nil || got.Assessment.Work != mailUnresolved {
			t.Errorf("%s core answer accepted: %+v", name, got)
		}
	}
}

func TestReplayAppliesPreferencesToPartialMailLikeTheWorker(t *testing.T) {
	one := int64(1)
	for _, tc := range []struct {
		work, preference, want string
		list                   bool
	}{{"no", "yes", "yes", false}, {"yes", "no", "yes", false}, {"no", "yes", "yes", true}} {
		vote := maileval.OwnerVote{Work: tc.work, Protection: "no", Action: "no"}
		s := newsletterSnapshot(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC))
		s.Evidence.DocumentState, s.Evidence.Delivery.List = "unread", tc.list
		local, _ := maileval.ObserveOwnerMail(s.Evidence, false)
		row := maileval.RouteRecord{Local: local, Preference: tc.preference, Calls: map[maileval.OwnerStage]maileval.RecordedCall{
			maileval.DecisionStage: {Vote: &vote, Attempts: []maileval.Attempt{{CostMicros: &one}}},
		}}
		got, err := maileval.ReplayOwnerRoutes(maileval.RouteSample{RetainedMicros: 20, Rows: []maileval.RouteRecord{row}})
		if err != nil || got.Rankings[0].Work != tc.want {
			t.Errorf("%+v: %+v %v", tc, got, err)
		}
	}
}

func TestRecordedRulesCountTogetherOrNotAtAll(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	s := newsletterSnapshot(now)
	s.Evidence.Origin = mailMachine
	c := RecordedMailCase{
		Snapshot: s, At: now, PriceDate: now, Provider: "gemini_decision", Model: "gemini-decision-2", Floor: .9,
		Choice: "work", Action: "no", ActionConfidence: .98, Confidence: .98, InputTokens: 500,
		Guidance: ai.NewGuidance(
			ai.Layer{Source: ai.LayerWorkspace, CountAsNotBusiness: []string{ownerMarketingTopic}},
			ai.Layer{Source: ai.LayerMember, Instruction: "Keep the vendor newsletter."},
		),
		PreferenceAnswers: map[string]decision.Answer{preferenceKind: {Choice: ownerMarketingTopic, Confidence: .98}},
	}
	for _, want := range []string{ownerWorkLabel, mailNoise} {
		got, err := GradeRecordedMail(c)
		if err != nil || got.Assessment.Work != want {
			t.Fatalf("answers %v: %+v %v, want %s", c.PreferenceAnswers, got, err, want)
		}
		c.PreferenceAnswers[ai.LayerMember] = decision.Answer{Choice: ownerNoneLabel, Confidence: .98}
	}
}
