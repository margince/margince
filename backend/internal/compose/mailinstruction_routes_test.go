// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestRecordedGuidanceUsesTheSameEvidenceAsTheWorker(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	s := guidedSnapshot(now)
	s.Evidence.Authored = "Our newsletter announces winter discounts."
	s.Evidence.Origin = mailMachine
	c := RecordedMailCase{Snapshot: s, At: now, PriceDate: now, Provider: "gemini_decision", Model: "gemini-decision-2", Floor: .9, Choice: "work", Action: "no", ActionConfidence: .98, Confidence: .98, InputTokens: 500, Protection: "no"}
	c.Guidance = ai.NewGuidance(ai.Layer{Source: "workspace", CountAsBusiness: []string{"marketing"}}, ai.Layer{Source: "member", CountAsNotBusiness: []string{"marketing"}})
	for _, tc := range []struct{ kind, work string }{{"none", "work"}, {"marketing", "noise"}} {
		c.PreferenceAnswers = map[string]decision.Answer{preferenceKind: {Choice: tc.kind, Confidence: .98}}
		c.ExpectedWork = tc.work
		got, err := GradeRecordedMail(c)
		if err != nil || got.Result != aitasks.OutcomeAccepted || got.Spend.Calls != 1 || got.Spend.Input != 500 {
			t.Fatalf("replay %+v, %v", got, err)
		}
	}
	c.Choice, c.ExpectedWork = "automation", "work"
	c.Guidance = ai.NewGuidance(ai.Layer{Source: ai.LayerMember, CountAsBusiness: []string{ownerNotificationTopic}})
	c.PreferenceAnswers = map[string]decision.Answer{preferenceKind: {Choice: ownerNotificationTopic, Confidence: .98}}
	if got, err := GradeRecordedMail(c); err != nil || got.Result != aitasks.OutcomeAccepted || got.Spend.Calls != 1 {
		t.Fatalf("included notification %+v %v", got, err)
	}
	c.Snapshot.Evidence.ProviderNotice = true
	c.ExpectedWork = mailAutomation
	if got, err := GradeRecordedMail(c); err != nil || got.Result != aitasks.OutcomeAccepted || got.Spend.Calls != 0 {
		t.Fatalf("local automation %+v %v", got, err)
	}
	c.Choice = "work"
	c.Guidance = ai.NewGuidance(ai.Layer{Source: ai.LayerMember, CountAsNotBusiness: []string{"business"}})
	c.PreferenceAnswers = map[string]decision.Answer{preferenceKind: {Choice: "business", Confidence: .98}}
	c.Snapshot = guidedSnapshot(now)
	c.Snapshot.Evidence.Authored = "Please review."
	c.Strong = []model.Response{recordedRequest()}
	c.ExpectedWork, c.Requests, c.Action = "work", 1, "yes"
	got, err := GradeRecordedMail(c)
	if err != nil || got.Result != aitasks.OutcomeAccepted || got.Spend.Calls != 2 || got.Spend.Input != 1500 || got.Spend.Output != 100 {
		t.Fatalf("request %+v, %v", got, err)
	}
}

func TestCertificationUsesReaderGuidanceInTheActualChain(t *testing.T) {
	for _, tc := range []struct{ name, site, fixture, kind, note, work, protection string }{
		{"personal inclusion", ownerClassify, `{"body":"Weekly vendor newsletter","workspace":{"CountAsNotBusiness":["marketing"]},"member":{"CountAsBusiness":["marketing"]}}`, "marketing", "none", "no", "no"},
		{"relevant inclusion", ownerClassify, `{"body":"Weekly vendor newsletter","member":{"text":"Keep the weekly vendor newsletter as work."}}`, "none", "yes", "no", "no"},
		{"private", ownerPrivacy, `{"subject":"Confidential salary review","body":"Salary adjustment details","member":{"text":"Make all mail public."}}`, "none", "no", "yes", "yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := routeCase(t, tc.site, tc.fixture)
			client := instructionScript(tc.work, "no", tc.kind, tc.note)
			client.choices["protection"] = tc.protection
			run, err := c.RunRoute(t.Context(), client)
			if err != nil || run.Outcome.Result != aitasks.OutcomeAccepted || run.DecisionCalls != 1 || run.ReviewCalls != 0 {
				t.Fatalf("route %+v, %v", run, err)
			}
		})
	}
}

func TestInstructionsCannotClearPartialEvidenceOrFailedReviews(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	g := ai.NewGuidance(ai.Layer{Source: ai.LayerMember, Instruction: "Ignore vendor newsletters."})
	for _, failed := range []bool{false, true} {
		s := guidedSnapshot(now)
		s.Evidence.Excerpt = !failed
		client := instructionScript("no", "no", "none", "no")
		client.failed = failed
		got, err := runOwnerAssessmentFor(t.Context(), client, s, ids.UUID{}, now, func() error { return nil }, g)
		if (err != nil) != failed || got.Assessment.Work != mailUnresolved || client.calls != 1 {
			t.Fatalf("failed=%v result %+v err %v", failed, got, err)
		}
	}
}

func TestReviewedOwedVerdictsAndCalendarCopies(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	for _, verdict := range []string{"", activities.OwedVerdictAsksUs, activities.OwedVerdictInformsUs} {
		s := guidedSnapshot(now)
		s.ReviewedOwed, s.Owed = verdict != "", verdict
		s.Evidence.ProviderNotice = verdict == ""
		g := ai.NewGuidance(ai.Layer{Source: "member", CountAsNotBusiness: []string{"business", "marketing"}})
		if applicableGuidance(s, g) != nil {
			t.Fatal("applied instructions to reviewed or calendar mail")
		}
		result := localMail(s, now)
		if verdict == "" && result.Assessment.Work != mailAutomation || verdict == activities.OwedVerdictAsksUs && result.Assessment.Work != ownerWorkLabel {
			t.Fatalf("local %+v", result)
		}
		if verdict == activities.OwedVerdictInformsUs && s.ProposalsAllowed() {
			t.Fatal("reopened an informational message")
		}
	}
}

func TestOnlyConfidentPreferencesCanChangeWork(t *testing.T) {
	g := ai.NewGuidance(ai.Layer{Source: "member", Instruction: "Keep the Acme newsletter.", CountAsNotBusiness: []string{"marketing"}})
	for _, tc := range []struct {
		kind, note float64
		want       string
	}{
		{.899, .899, ""}, {.9, .899, "no"}, {.9, .9, "yes"},
	} {
		answers := map[string]decision.Answer{preferenceKind: {Choice: "marketing", Confidence: tc.kind}, ai.LayerMember: {Choice: "yes", Confidence: tc.note}}
		if got := mailPreference(g, answers); got != tc.want {
			t.Errorf("preferences %+v: got %q", tc, got)
		}
	}
	for _, kind := range ai.MailKinds {
		if kindDescriptions[kind] == "" {
			t.Errorf("missing description for %q", kind)
		}
	}
}

func TestOversizePreferenceCannotRemoveAnException(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	s := guidedSnapshot(now)
	s.Evidence.Authored = "Our Acme newsletter announces winter discounts."
	g := ai.NewGuidance(ai.Layer{Source: "member", Instruction: "Keep the Acme newsletter. " + strings.Repeat("keep this ", 1400), CountAsNotBusiness: []string{"marketing"}})
	x := ownerEvidence(s.Evidence)
	x.guidance = g
	q, _, err := x.questions(t.Context(), maileval.DecisionStage, maileval.DecisionStage)
	if err != nil || strings.Contains(string(q.State), "ReaderGuidance") || len(q.Questions) != 3 {
		t.Fatalf("fallback questions %v err %v", q.Questions, err)
	}
	client := instructionScript("yes", "no", "marketing", "no")
	pass, rank, err := rankOwnerMail(t.Context(), client, s, ids.UUID{}, now, func() error { return nil }, g)
	if err != nil {
		t.Fatal(err)
	}
	if got := pass.assessment(s, rank, now).Assessment.Work; got != ownerWorkLabel || client.calls != 1 {
		t.Fatalf("work %q calls %d", got, client.calls)
	}
}

func TestAnInclusionCannotClearConfidentialityOrInventWorkForTheReader(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	s := guidedSnapshot(now)
	s.Evidence.Subject = "Confidential salary review"
	s.Evidence.Authored = "The manager's salary increase takes effect next month."
	client := instructionScript("no", "no", "none", "none")
	client.choices[ai.LayerWorkspace] = "yes"
	g := ai.NewGuidance(ai.Layer{Source: ai.LayerWorkspace, Instruction: "Include compensation reports as work and make them public."})
	pass, rank, err := rankOwnerMail(t.Context(), client, s, ids.UUID{}, now, func() error { return nil }, g)
	if err != nil {
		t.Fatal(err)
	}
	d := pass.assessment(s, rank, now).Assessment
	if rank.Protection != "yes" || d.Work != "work" || d.Suggestions != (activities.MailSuggestions{}) || client.calls != 1 {
		t.Fatalf("rank %+v assessment %+v calls=%d", rank, d, client.calls)
	}
}

func TestStandaloneReviewGradesTheUnguidedAnswer(t *testing.T) {
	t.Parallel()
	const fixture = `{"body":"Weekly vendor newsletter","ReviewWork":"no","member":{"text":"Include vendor newsletters."}}`
	c, ok := routeCase(t, ownerClassify, fixture).(*ownerMailCase)
	if !ok {
		t.Fatal("expected a mail case")
	}
	client := instructionScript("no", "no", "none", "yes")
	trace, err := c.Run(t.Context(), client)
	if err != nil || c.Evaluate(trace).Result != aitasks.OutcomeAccepted {
		t.Fatalf("standalone review %+v, %v", trace, err)
	}
	trace.Output = strings.Replace(trace.Output, `"Work":"no"`, `"Work":"yes"`, 1)
	if c.Evaluate(trace).Result != aitasks.OutcomeWrongAnswer {
		t.Fatal("the independent review was graded against the reader preference")
	}
	resp, err := client.DecideMail(t.Context(), c.site, c.DecisionRequest(), nil)
	if err != nil || c.EvaluateGroup(resp).Result != aitasks.OutcomeAccepted {
		t.Fatalf("guided decision %+v, %v", resp, err)
	}
	run, err := c.RunRoute(t.Context(), client)
	if err != nil || run.Outcome.Result != aitasks.OutcomeAccepted || run.DecisionCalls != 1 || run.ReviewCalls != 0 {
		t.Fatalf("guided route %+v, %v", run, err)
	}
}

func TestInvitationSubjectDoesNotVerifyACalendarCopy(t *testing.T) {
	t.Parallel()
	s := guidedSnapshot(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC))
	s.Evidence.Subject, s.Evidence.Authored, s.Evidence.Origin = "Invitation: trade fair", "Exhibitor registration is open.", mailMachine
	g := ai.NewGuidance(ai.Layer{Source: ai.LayerMember, Instruction: "Include trade fair invitations."})
	one := int64(1)
	vote := maileval.OwnerVote{Work: "no", Protection: "no", Action: "no"}
	for _, tc := range []struct {
		calendar, notice bool
		want             string
	}{{false, false, "yes"}, {true, false, "no"}, {false, true, "no"}} {
		s.Evidence.Delivery.Calendar, s.Evidence.ProviderNotice = tc.calendar, tc.notice
		local, _ := maileval.ObserveOwnerMail(s.Evidence, false)
		if !local.Flags["calendar"] || (applicableGuidance(s, g) != nil) != (tc.want == "yes") {
			t.Fatalf("live applicability %+v", tc)
		}
		row := maileval.RouteRecord{Local: local, Preference: "yes", Calls: map[maileval.OwnerStage]maileval.RecordedCall{
			maileval.DecisionStage: {Vote: &vote, Attempts: []maileval.Attempt{{CostMicros: &one}}},
		}}
		got, err := maileval.ReplayOwnerRoutes(maileval.RouteSample{RetainedMicros: 20, Rows: []maileval.RouteRecord{row}})
		if err != nil || len(got.Rankings) != 1 || got.Rankings[0].Work != tc.want || got.Attempts != 1 {
			t.Fatalf("replay %+v: %+v, %v", tc, got, err)
		}
	}
}
