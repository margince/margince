// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/claims"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
)

func planOf(in Input) activitiesapi.MeetingPlan {
	return wirePlan(DeterministicPlan(in, rankClaims(in)), in)
}

// The plan aims the meeting at the same promise the sections name. Two
// rankings of one claim set would drift, and the drift shows as a brief whose
// goal says one thing and whose objective aims at another.
func TestThePlanAndTheSectionsAgreeOnWhatMatters(t *testing.T) {
	in := fullInput()
	plan := planOf(in)
	if plan.Objective == nil {
		t.Fatal("no objective")
	}
	if !strings.Contains(plan.Objective.Sentence.Text, "security pack") {
		t.Errorf("objective = %q, want the open promise the goal section also names",
			plan.Objective.Sentence.Text)
	}
	sections := Deterministic(in)
	goal := sectionOf(t, sections, activitiesapi.MeetingBriefSectionKindGoal)
	if !strings.Contains(goal.Sentences[0].Text, "security pack") {
		t.Errorf("goal = %q, want the same promise", goal.Sentences[0].Text)
	}
}

// A gap question comes from what the record does not hold, and goes once the
// record answers it.
func TestGapQuestionsComeOnlyFromAbsence(t *testing.T) {
	said := fullInput().words()
	asked := func(in Input) map[string]bool {
		out := map[string]bool{}
		for _, question := range planOf(in).Questions {
			out[question.Ask] = true
		}
		return out
	}
	bare := Input{ActivityID: meetingID, Subject: "Sync", Company: "Northwind", Now: at(10), Zone: time.UTC, StartsAt: at(12)}
	got := asked(bare)
	for _, want := range []string{said.Say(questionWords.Intent), said.Say(questionWords.Approvers)} {
		if !got[want] {
			t.Errorf("a record answering nothing did not ask %q", want)
		}
	}
	decided := bare
	decided.Commitments = []ClaimIn{{ContactName: "Ana Roth", Kind: kindDecisionProcess, Status: statusOpen, Body: "the board signs off", SourceID: activityID}}
	if asked(decided)[said.Say(questionWords.Approvers)] {
		t.Error("a record naming the decision route still asked who decides")
	}
}

// A missing deal is a gap only in a meeting about terms. A first call has no
// deal yet, and asking about funding there reads as a script.
func TestAMissingDealIsAGapOnlyInACommercialMeeting(t *testing.T) {
	funding := fullInput().words().Say(questionWords.Funding)
	for subject, want := range map[string]bool{"Sync": false, "Pricing review": true, "Board decision": true} {
		bare := Input{ActivityID: meetingID, Subject: subject, Company: "Northwind", Now: at(10), Zone: time.UTC, StartsAt: at(12)}
		got := slices.ContainsFunc(gapQuestions(bare, classifyMeeting(bare, nil)), func(question Question) bool {
			return question.Ask == funding
		})
		if got != want {
			t.Errorf("subject %q: funding asked = %v, want %v", subject, got, want)
		}
	}
}

// A question that would read the same on any other prospect is a
// questionnaire. Every one printed must name something only this account
// produced.
func TestAQuestionNamesSomethingOnlyThisAccountProduced(t *testing.T) {
	in := fullInput()
	plan := planOf(in)
	if len(plan.Questions) == 0 {
		t.Fatal("no questions")
	}
	for _, question := range plan.Questions {
		specific := strings.Contains(question.Ask, "security pack") ||
			strings.Contains(question.Why, in.Company) ||
			strings.Contains(question.Why, "Ana Roth")
		if !specific {
			t.Errorf("question %q / %q names nothing from this account",
				question.Ask, question.Why)
		}
	}
}

// With no company and no attendee there is nothing to anchor a templated
// question on, and printing one anyway is the failure above.
func TestNoAnchorMeansNoTemplatedQuestion(t *testing.T) {
	bare := Input{ActivityID: meetingID, Now: at(10), Zone: time.UTC, StartsAt: at(12)}
	if got := planOf(bare).Questions; len(got) != 0 {
		t.Errorf("questions = %d, want 0 — nothing in the record to make one specific", len(got))
	}
}

// Readiness decides whether a client leads with the plan. It must be read off
// what SURVIVED grounding, not off what was built.
func TestReadinessReportsWhatSurvived(t *testing.T) {
	if got := planOf(fullInput()).Readiness; got != activitiesapi.MeetingPlanReadinessMeetingPlanReadinessPrepared {
		t.Errorf("readiness = %q, want prepared for a meeting with an objective and a question", got)
	}
	bare := Input{ActivityID: meetingID, Now: at(10), Zone: time.UTC, StartsAt: at(12)}
	if got := planOf(bare).Readiness; got != activitiesapi.MeetingPlanReadinessMeetingPlanReadinessOutline {
		t.Errorf("readiness = %q, want outline for a record with nothing to ask about", got)
	}
	// Grounding drops the objective; a likely ask survives, but nothing says
	// what the meeting is for, so the plan cannot lead.
	floor := DeterministicPlan(fullInput(), rankClaims(fullInput()))
	ungrounded := fullInput()
	ungrounded.ActivityID = projectID
	ungrounded.Commitments = nil
	if got := wirePlan(floor, ungrounded).Readiness; got != activitiesapi.MeetingPlanReadinessMeetingPlanReadinessOutline {
		t.Errorf("readiness = %q, want outline once grounding dropped the plan's lead", got)
	}
}

// A citation the reader cannot open is dropped whole, and an id must never
// reach the prose.
func TestAnUngroundedPlanClaimIsDropped(t *testing.T) {
	in := fullInput()
	plan := DeterministicPlan(in, rankClaims(in))
	plan.Opening = &Sentence{
		Text:     "Open on the thing nobody recorded.",
		Nature:   natureRecommendation,
		Evidence: []Evidence{{EntityType: citeActivity, EntityID: "not-an-id"}},
	}
	wired := wirePlan(plan, in)
	if wired.Opening != nil {
		t.Errorf("an opening citing an unresolvable record survived: %q", wired.Opening.Text)
	}
	// The rest of the plan is unharmed: one bad claim drops itself, not the page.
	if wired.Objective == nil {
		t.Error("a dropped opening took the objective with it")
	}
}

// A citation that PARSES is not a citation that resolves. An id for a record
// this input never carried — another workspace's activity, or one simply
// invented — is syntactically perfect and points somewhere the reader cannot
// go, so the check is against the record set rather than against the shape.
func TestAPlanClaimCitingARecordTheInputNeverCarriedIsDropped(t *testing.T) {
	in := fullInput()
	elsewhere := "0198f000-0000-7000-8000-0000000000ff" // a real uuid, not in this input
	plan := DeterministicPlan(in, rankClaims(in))
	plan.Opening = &Sentence{
		Text:     "Open on the conversation from the other workspace.",
		Nature:   natureRecommendation,
		Evidence: []Evidence{{EntityType: citeActivity, EntityID: elsewhere}},
	}
	plan.LikelyAsks = append(plan.LikelyAsks, Ask{
		Question:  "Will you cite a record I cannot open?",
		Basis:     Sentence{Text: "From nowhere.", Evidence: []Evidence{{EntityType: citeActivity, EntityID: elsewhere}}},
		Relevance: activitiesapi.MeetingPlanTierMeetingPlanTierHigh,
		Prepare:   "It should not be here.",
	})
	before := len(plan.LikelyAsks)

	wired := wirePlan(plan, in)
	if wired.Opening != nil {
		t.Errorf("an opening citing a record outside the input survived: %q", wired.Opening.Text)
	}
	if len(wired.LikelyAsks) != before-1 {
		t.Errorf("likely asks = %d, want %d — the ungrounded one should be gone",
			len(wired.LikelyAsks), before-1)
	}
	// One bad claim drops itself and nothing else.
	if wired.Objective == nil {
		t.Error("a dropped opening took the objective with it")
	}
}

// The arc cites the history it was built from, so those records must be in the
// allowlist — otherwise grounding would drop the whole arc rather than admit it.
func TestTheArcsOwnCitationsAreGrounded(t *testing.T) {
	in := fullInput()
	in.History = []HistoryIn{mail(activityID, 3, "Security review", "inbound")}
	wired := wirePlan(DeterministicPlan(in, rankClaims(in)), in)
	if len(wired.CompanyArc) == 0 {
		t.Fatal("the arc was dropped whole — its own history is not in the allowlist")
	}
}

// A withheld conversation is not in the allowlist, so a claim citing one is
// refused for the same reason an invented id is: the reader cannot open it.
func TestAWithheldConversationIsNotACitableRecord(t *testing.T) {
	in := fullInput()
	hidden := mail(dealID, 3, "", "inbound")
	hidden.Withheld = true
	in.History = []HistoryIn{hidden}
	if _, citable := knownRecords(in)[Evidence{EntityType: citeActivity, EntityID: dealID}]; citable {
		t.Error("a withheld conversation is citable; a reader would be sent to a record they cannot open")
	}
}

func TestThePlanNeverSpellsARecordIDInItsProse(t *testing.T) {
	in := fullInput()
	in.History = []HistoryIn{mail(activityID, 3, "Security review", "inbound")}
	plan := planOf(in)
	var prose []string
	if plan.Objective != nil {
		prose = append(prose, plan.Objective.Sentence.Text, plan.Objective.Caveat)
	}
	if plan.Opening != nil {
		prose = append(prose, plan.Opening.Text)
	}
	for _, moment := range plan.CompanyArc {
		prose = append(prose, moment.Title, moment.Summary.Text)
	}
	for _, question := range plan.Questions {
		prose = append(prose, question.Ask, question.Why, question.ListenFor)
	}
	for _, line := range prose {
		if claims.SpellsRecordID(line) {
			t.Errorf("a record id reached the reader in %q", line)
		}
	}
}

// A caveat that contradicts the meeting type reads as a brief that has not
// understood the meeting.
//
// The default arm is for `unknown` — "do not assume what this meeting is for" —
// and a demo fell into it, so a brief that had just classified the room as a
// demo, with medium confidence and a subject saying so, opened by telling the
// rep it did not know what the meeting was. Found by reading a real brief on a
// running stack; no unit test would have noticed, because each half was right.
func TestEveryMeetingKindHasACaveatThatFitsIt(t *testing.T) {
	for _, kind := range []activitiesapi.MeetingPlanTypeValue{
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeRelationship,
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeFirstDiscovery,
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeFollowupDiscovery,
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDemo,
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeCommercial,
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDecision,
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeDelivery,
		activitiesapi.MeetingPlanTypeValueMeetingPlanTypeRenewalRisk,
	} {
		if got := briefCopyFor("en").caveatFor(MeetingType{Value: kind}); got == objectiveWords.CaveatUnknown.En {
			t.Errorf("a %q meeting is told the plan does not know what it is for", kind)
		}
	}
	// And `unknown` still gets the one that says so, or the check above would
	// pass by making every kind share a caveat that fits none of them.
	if got := briefCopyFor("en").caveatFor(MeetingType{Value: activitiesapi.MeetingPlanTypeValueMeetingPlanTypeUnknown}); got != objectiveWords.CaveatUnknown.En {
		t.Errorf("an unknown meeting's caveat = %q, want the one that says to ask", got)
	}
}
