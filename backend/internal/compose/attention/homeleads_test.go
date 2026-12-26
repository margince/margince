// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"slices"
	"testing"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

var leadNow = time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC)

func leadDay() homeLeadDay { return homeLeadDay{asOf: leadNow, loc: time.UTC} }

func waitingLead(name string, minutesLeft int, score int) contacts.HomeLead {
	deadline := leadNow.Add(time.Duration(minutesLeft) * time.Minute)
	state := commonapi.LeadSlaStateLeadSlaStateWithinTarget
	return contacts.HomeLead{
		ID: ids.NewV7(), Name: name, Score: score, OwesReply: true, HasEmail: true,
		CreatedAt: leadNow.Add(-time.Hour), Deadline: &deadline, SLAState: &state,
	}
}

func dueAttempt(name string, minutesFromNow int, score int) contacts.HomeLead {
	due := leadNow.Add(time.Duration(minutesFromNow) * time.Minute)
	return contacts.HomeLead{ID: ids.NewV7(), Name: name, Score: score, CreatedAt: leadNow.Add(-48 * time.Hour), NextTaskDueAt: &due}
}

func names(rows []briefapi.HomeLeadRow) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Name)
	}
	return out
}

func TestHomeLeadsOrderWaitingRepliesFirstByTimeLeftThenAttemptsThenScore(t *testing.T) {
	t.Parallel()
	got := homeLeadSection([]contacts.HomeLead{
		dueAttempt("attempt low score", 30, 10),
		waitingLead("hot, 30 left", 30, 95),
		dueAttempt("attempt high score", 30, 90),
		waitingLead("cold, 5 left", 5, 5),
		waitingLead("overdue", -61, 5),
	}, leadDay())
	want := []string{"overdue", "cold, 5 left", "hot, 30 left", "attempt high score", "attempt low score"}
	if have := names(got.Rows); len(have) != len(want) {
		t.Fatalf("rows = %v, want %v", have, want)
	}
	for i, name := range names(got.Rows) {
		if name != want[i] {
			t.Fatalf("rows = %v, want %v", names(got.Rows), want)
		}
		if got.Rows[i].Rank != i {
			t.Errorf("row %d has rank %d", i, got.Rows[i].Rank)
		}
	}
}

func TestHomeLeadsFoldWhatOwesNothingToday(t *testing.T) {
	t.Parallel()
	tomorrow := dueAttempt("tomorrow", 24*60, 50)
	quiet := contacts.HomeLead{ID: ids.NewV7(), Name: "answered, nothing planned"}
	got := homeLeadSection([]contacts.HomeLead{tomorrow, quiet, dueAttempt("today", 60, 50)}, leadDay())
	if len(got.Rows) != 1 || got.Rows[0].Name != "today" {
		t.Fatalf("rows = %v, want only today's", names(got.Rows))
	}
	if got.Folded == nil || got.Folded.Count != 2 || got.Folded.NextDueAt == nil || !got.Folded.NextDueAt.Equal(*tomorrow.NextTaskDueAt) {
		t.Fatalf("folded = %+v, want two leads and tomorrow's date", got.Folded)
	}
	for _, hasTime := range []bool{false, true} {
		tomorrow.NextTaskHasTime = hasTime
		folded := homeLeadSection([]contacts.HomeLead{tomorrow}, leadDay()).Folded
		if folded.NextDueHasTime == nil || *folded.NextDueHasTime != hasTime {
			t.Errorf("the next task has a time: %v, the fold says %v", hasTime, folded.NextDueHasTime)
		}
	}
}

func TestHomeLeadsNeverCapTwelveDueToday(t *testing.T) {
	t.Parallel()
	var leads []contacts.HomeLead
	for range 12 {
		leads = append(leads, waitingLead("w", 10, 50))
	}
	if got := homeLeadSection(leads, leadDay()); len(got.Rows) != 12 || got.Folded != nil {
		t.Fatalf("%d rows, folded %+v, want 12 rows and no fold", len(got.Rows), got.Folded)
	}
}

func TestAnAnsweredLeadComesBackWhenItWritesAgain(t *testing.T) {
	t.Parallel()
	sent, back := leadNow.Add(-2*time.Hour), leadNow.Add(-time.Hour)
	lead := contacts.HomeLead{ID: ids.NewV7(), Name: "wrote back", LastOutboundAt: &sent, LastInboundAt: &back}
	got := homeLeadSection([]contacts.HomeLead{lead}, leadDay())
	if len(got.Rows) != 1 || got.Rows[0].State != briefapi.HomeLeadRowStateAnswered || got.Rows[0].WroteAgain == nil || !*got.Rows[0].WroteAgain {
		t.Fatalf("rows = %+v, want one answered row that wrote again", got.Rows)
	}
	lead.LastInboundAt, lead.LastOutboundAt = &sent, &back
	if got := homeLeadSection([]contacts.HomeLead{lead}, leadDay()); len(got.Rows) != 0 {
		t.Fatalf("a lead we answered last is a row: %+v", got.Rows)
	}
}

func TestAMessageLoggedByDateAloneCountsOnlyFromTheNextDateOn(t *testing.T) {
	t.Parallel()
	sent := leadNow.Add(-time.Hour)
	today := occurredday.AnchorIn(leadNow, time.UTC)
	lead := contacts.HomeLead{
		ID: ids.NewV7(), Name: "logged by date", LastOutboundAt: &sent, LastInboundAt: &today,
		LastInboundPrecision: new(commonapi.OccurredPrecisionOccurredPrecisionDay), InboundFrom: new(occurredday.Begins(today, time.UTC)),
	}
	day := leadDay()
	day.asOf = today.Add(time.Hour)
	got := homeLeadSection([]contacts.HomeLead{lead}, day)
	if len(got.Rows) != 0 || got.Waiting == nil || len(*got.Waiting) != 1 {
		t.Fatalf("a message dated on the day of our reply: rows %+v, waiting %+v, want one lead that waits", got.Rows, got.Waiting)
	}
	yesterday := sent.AddDate(0, 0, -1)
	lead.LastOutboundAt = &yesterday
	if got := homeLeadSection([]contacts.HomeLead{lead}, day); len(got.Rows) != 1 || got.Rows[0].WroteAgain == nil {
		t.Fatalf("a message dated the day after our reply: rows %+v, want one that wrote again", got.Rows)
	}
}

func TestARecentInquiryNobodyWroteToBeforeIsNoSecondMessage(t *testing.T) {
	t.Parallel()
	wrote := leadNow.Add(-time.Hour)
	lead := contacts.HomeLead{ID: ids.NewV7(), Name: "first inquiry", LastInboundAt: &wrote}
	got := homeLeadSection([]contacts.HomeLead{lead}, leadDay())
	if len(got.Rows) != 1 || got.Rows[0].State != briefapi.HomeLeadRowStateAnswered || got.Rows[0].WroteAgain != nil {
		t.Fatalf("rows = %+v, want one answered row with no second message", got.Rows)
	}
}

func TestAnAttemptSaysWhetherMarginceWroteItsSubject(t *testing.T) {
	t.Parallel()
	attempt := func(subject *string, bySystem bool) *bool {
		lead := dueAttempt("Buyer", -5, 30)
		lead.NextTaskSubject, lead.NextTaskBySystem = subject, bySystem
		return homeLeadRow(homeLeadEntry{lead: &lead, state: briefapi.HomeLeadRowStateAttemptDue}, 0, leadDay()).NextAttempt.SubjectBySystem
	}
	if got := attempt(new("Follow up"), true); got == nil || !*got {
		t.Errorf("Margince's subject: %v, want true", got)
	}
	if got := attempt(new("Call Anna"), false); got == nil || *got {
		t.Errorf("a typed subject: %v, want false", got)
	}
	if got := attempt(nil, true); got != nil {
		t.Errorf("a withheld subject: %v, want nothing", *got)
	}
}

func TestAnUnownedLeadIsMarkedUnassignedAndAskedAboutItsAction(t *testing.T) {
	t.Parallel()
	phone := waitingLead("phone only", 1, 50)
	phone.HasEmail, phone.HasPhone = false, true
	row := homeLeadSection([]contacts.HomeLead{phone}, leadDay()).Rows[0]
	if !row.Unassigned || row.Action.Kind != briefapi.HomeLeadActionKindCall {
		t.Fatalf("row = %+v, want unassigned with a call", row)
	}
	brief := leadNow.Add(-2 * time.Hour)
	day := leadDay()
	day.brief = &brief
	if row := homeLeadSection([]contacts.HomeLead{waitingLead("new", 1, 50)}, day).Rows[0]; !row.NewSinceBrief {
		t.Errorf("a lead made after the brief is not new")
	}
}

func TestAReplySentTodayLeavesTheRowsAndShowsAsWaitingUntilTheLeadAnswersOrAnAttemptIsDue(t *testing.T) {
	t.Parallel()
	wrote, replied := leadNow.Add(-3*time.Hour), leadNow.Add(-2*time.Hour)
	sent := contacts.HomeLead{ID: ids.NewV7(), Name: "replied", LastInboundAt: &wrote, LastOutboundAt: &replied}
	yesterday := leadNow.Add(-26 * time.Hour)
	older := contacts.HomeLead{ID: ids.NewV7(), Name: "replied yesterday", LastInboundAt: &yesterday, LastOutboundAt: &yesterday}
	wroteBack := leadNow.Add(-time.Hour)
	answered := sent
	answered.ID, answered.Name, answered.LastInboundAt = ids.NewV7(), "wrote back", &wroteBack
	attempt := sent
	attempt.ID, attempt.Name = ids.NewV7(), "attempt due"
	due := leadNow.Add(-time.Minute)
	attempt.NextTaskDueAt = &due
	got := homeLeadSection([]contacts.HomeLead{sent, older, answered, attempt}, leadDay())
	if have := names(got.Rows); len(have) != 2 || have[0] == "replied" || have[1] == "replied" {
		t.Fatalf("rows = %v, want the answered lead and the due attempt only", have)
	}
	if got.Waiting == nil || len(*got.Waiting) != 1 || (*got.Waiting)[0].Name != "replied" {
		t.Fatalf("waiting = %+v, want the lead replied to today", got.Waiting)
	}
	if got.Folded == nil || got.Folded.Count != 1 {
		t.Fatalf("folded = %+v, want the lead replied to yesterday", got.Folded)
	}
}

func TestDormantAndReviewedLeadsOnHome(t *testing.T) {
	day := leadDay()
	old := contacts.HomeLead{ID: ids.NewV7(), AssessmentStatus: "dormant"}
	pitch := waitingLead("pitch", 10, 9)
	due := dueAttempt("call", -2, 4)
	buyer := contacts.HomeLead{ID: ids.NewV7(), AssessmentStatus: "waiting", HasEmail: true}
	at := day.asOf.Add(-time.Hour)
	day.review = &briefapi.HomeReview{AsOf: &at, Decisions: []briefapi.HomeDecision{
		{Obligation: "lead:" + pitch.ID.String(), LeadIntent: new(commonapi.LeadIntentVendor), Action: briefapi.HomeDecisionActionSkip},
		{Obligation: "lead:" + due.ID.String(), Action: briefapi.HomeDecisionActionWait},
		{Obligation: "lead:" + buyer.ID.String(), Action: briefapi.HomeDecisionActionCheck, Why: "Check the reply."},
	}}
	rows := []contacts.HomeLead{old, pitch, buyer, due}
	section := homeLeadSection(rows, day)
	if section.DormantCount == nil || *section.DormantCount != 1 || section.Folded == nil || section.Folded.Count != 1 || len(section.Rows) != 2 {
		t.Fatalf("unexpected section %+v", section)
	}
	for _, r := range section.Rows {
		if r.Id.String() == buyer.ID.String() && (r.AssessmentReason == nil || *r.AssessmentReason != "Check the reply." || r.Action.Kind != briefapi.HomeLeadActionKindOpenLead) {
			t.Fatalf("wrong lead advice %+v", r)
		}
	}
	day.review.Decisions[0].LeadIntent = nil
	if got := homeLeadSection(rows, day); len(got.Rows) != 3 {
		t.Fatal("generic skip hid an unanswered inquiry")
	}
	day.review.Decisions[0].LeadIntent = new(commonapi.LeadIntentVendor)
	rows[1].LastActivityAt = &at
	rows[1].LastCaptureAt = &day.asOf
	if got := homeLeadSection(rows, day); len(got.Rows) != 3 {
		t.Fatal("older skip hid a new enquiry")
	}
}

func TestDealReviewDoesNotPromptAnotherEmailDuringAWait(t *testing.T) {
	day := leadDay()
	at := day.asOf.Add(-48 * time.Hour)
	sent := at.Add(time.Hour)
	lead := contacts.HomeLead{ID: ids.NewV7(), OwnerID: new(ids.NewV7()), Status: "engaged", HasEmail: true, LastInboundAt: &at, LastOutboundAt: &sent}
	day.review = &briefapi.HomeReview{Decisions: []briefapi.HomeDecision{{Obligation: "lead:" + lead.ID.String(), Action: briefapi.HomeDecisionActionWait, LeadIntent: new(commonapi.LeadIntentBuyer), SuggestDeal: new(true), Why: "Review the project while waiting for the reply."}}}
	got := homeLeadSection([]contacts.HomeLead{lead}, day)
	if len(got.Rows) != 1 || got.Rows[0].SuggestDeal == nil || !*got.Rows[0].SuggestDeal || got.Rows[0].Action.Kind != briefapi.HomeLeadActionKindOpenLead {
		t.Fatalf("internal review missing: %+v", got)
	}
	lead.HasEmail = false
	if len(homeLeadSection([]contacts.HomeLead{lead}, day).Rows) != 0 {
		t.Fatal("a masked address still prompted qualification")
	}
}

func TestNoticeCannotReviveSavedBuyerAdvice(t *testing.T) {
	for _, status := range []string{"automatic_reply", "delivery_failed"} {
		day := leadDay()
		lead := dueAttempt("Call", -2, 4)
		lead.AssessmentStatus = status
		key := "lead:" + lead.ID.String()
		day.review = &briefapi.HomeReview{First: &key, Decisions: []briefapi.HomeDecision{{Obligation: key, Action: briefapi.HomeDecisionActionAct, Why: "They replied.", SuggestDeal: new(true)}}}
		rows := homeLeadSection([]contacts.HomeLead{lead}, day).Rows
		if len(rows) != 1 || rows[0].NextAttempt == nil || rows[0].State != briefapi.HomeLeadRowStateAttemptDue || rows[0].AssessmentReason != nil || rows[0].SuggestDeal != nil || day.review.First != nil || len(day.review.Decisions) != 0 {
			t.Fatalf("%s lost the call or retained advice: %+v", status, rows)
		}
		lead.NextTaskDueAt = nil
		if got := len(homeLeadSection([]contacts.HomeLead{lead}, day).Rows); (got == 1) != (status == "delivery_failed") {
			t.Fatalf("%s has %d actions", status, got)
		}
	}
}

func TestFoldedLeadsKeepReviewedContextOutsideTheQueue(t *testing.T) {
	day := leadDay()
	host := contacts.HomeLead{ID: ids.NewV7(), Name: "Host", AssessmentStatus: "review"}
	leads := []contacts.HomeLead{host, {ID: ids.NewV7(), AssessmentStatus: "dormant"}}
	for range 55 {
		leads = append(leads, contacts.HomeLead{ID: ids.NewV7(), CreatedAt: day.asOf})
	}
	day.review = &briefapi.HomeReview{AsOf: &day.asOf, Decisions: []briefapi.HomeDecision{{Obligation: "lead:" + host.ID.String(), Action: briefapi.HomeDecisionActionRoutine, LeadIntent: new(commonapi.LeadIntentNonSales), Why: "Guest invitation."}}}
	got := homeLeadSection(leads, day)
	if len(got.Rows) != 0 || got.Folded == nil || got.Folded.Count != 56 || got.Folded.Entries == nil || len(*got.Folded.Entries) != 50 {
		t.Fatalf("unexpected section %+v", got)
	}
	first := (*got.Folded.Entries)[0]
	if first.Name != host.Name || first.LeadIntent == nil || *first.LeadIntent != commonapi.LeadIntentNonSales || first.AssessmentReason == nil || *first.AssessmentReason != "Guest invitation." {
		t.Fatalf("missing assessment %+v", first)
	}
	later := day.asOf.Add(time.Minute)
	host.LastCaptureAt = &later
	stale := homeLeadSection([]contacts.HomeLead{host}, day)
	if stale.Folded == nil || stale.Folded.Entries == nil || (*stale.Folded.Entries)[0].AssessmentReason != nil {
		t.Fatal("new evidence kept old advice")
	}
}

func TestRoutineNonBuyerDoesNotCreateSalesWorkOrHideAPromise(t *testing.T) {
	t.Parallel()
	for _, intent := range []commonapi.LeadIntent{commonapi.LeadIntentNonSales, commonapi.LeadIntentVendor, commonapi.LeadIntentRecruitment, commonapi.LeadIntentSpam, commonapi.LeadIntentBuyer} {
		lead := waitingLead("Sender", 30, 15)
		day := leadDay()
		day.review = &briefapi.HomeReview{AsOf: &day.asOf, Decisions: []briefapi.HomeDecision{{Obligation: "lead:" + lead.ID.String(), Action: briefapi.HomeDecisionActionRoutine, LeadIntent: &intent, Why: "Review the invitation."}}}
		section := func() briefapi.HomeLeads { return homeLeadSection([]contacts.HomeLead{lead}, day) }
		if intent == commonapi.LeadIntentBuyer {
			if len(section().Rows) != 1 {
				t.Fatal("buyer deadline hidden")
			}
			continue
		}
		if got := section(); len(got.Rows) != 0 || got.Folded == nil || got.Folded.Count != 1 {
			t.Fatalf("%s created buyer work", intent)
		}
		lead.NextTaskDueAt = &day.asOf
		if rows := section().Rows; len(rows) != 1 || rows[0].Action.Kind != briefapi.HomeLeadActionKindOpenLead {
			t.Fatalf("%s lost a planned task or encouraged outreach", intent)
		}
		lead.NextTaskDueAt = nil
		lead.LastCaptureAt = new(day.asOf.Add(time.Minute))
		if rows := section().Rows; len(rows) != 1 || rows[0].LeadIntent != nil {
			t.Fatalf("%s suppressed newer evidence", intent)
		}
	}
}

func TestQuietLeadPreviewShowsCurrentBuyerEvidenceAndCommitments(t *testing.T) {
	day := leadDay()
	old := day.asOf.Add(-400 * 24 * time.Hour)
	recent := day.asOf.Add(-2 * 24 * time.Hour)
	fresh := day.asOf.Add(-24 * time.Hour)
	host := contacts.HomeLead{ID: ids.NewV7(), Name: "Host", LastInboundAt: &fresh, SharedEmailAt: &fresh}
	day.review = &briefapi.HomeReview{AsOf: &day.asOf, Decisions: []briefapi.HomeDecision{{Obligation: "lead:" + host.ID.String(), Action: briefapi.HomeDecisionActionRoutine, LeadIntent: new(commonapi.LeadIntentNonSales), Why: "Guest interview"}}}
	leads := []contacts.HomeLead{
		host,
		{ID: ids.NewV7(), Name: "Shared", SharedEmailAt: &fresh},
		{ID: ids.NewV7(), Name: "Automatic", AssessmentStatus: "automatic_reply", SharedEmailAt: &fresh},
		{ID: ids.NewV7(), Name: "Imported yesterday", CreatedAt: fresh, LastInboundAt: &old},
		{ID: ids.NewV7(), Name: "Copy", CreatedAt: fresh, LastActivityAt: &fresh},
		{ID: ids.NewV7(), Name: "Cold outreach", LastOutboundAt: &fresh},
		{ID: ids.NewV7(), Name: "Replied", LastInboundAt: &recent, LastOutboundAt: &fresh},
		{ID: ids.NewV7(), Name: "Old lead, new enquiry", CreatedAt: old, LastInboundAt: &fresh},
		{ID: ids.NewV7(), Name: "Promise", CreatedAt: old, NextTaskDueAt: new(day.asOf.Add(48 * time.Hour))},
		{ID: ids.NewV7(), Name: "Earlier enquiry", CreatedAt: fresh, LastInboundAt: &recent},
	}
	got := homeLeadSection(leads, day)
	if got.Folded == nil || got.Folded.Entries == nil || len(*got.Folded.Entries) != len(leads) || got.Folded.Count != len(leads) {
		t.Fatalf("missing records: %+v", got)
	}
	want := []string{"Old lead, new enquiry", "Earlier enquiry", "Promise", "Replied", "Shared"}
	for i, row := range *got.Folded.Entries {
		if (row.SharedEmailAt != nil) != (row.Name == "Shared") || row.Preview == nil || *row.Preview != (i < len(want)) || i < len(want) && row.Name != want[i] {
			t.Fatalf("row %d: %+v", i, row)
		}
	}
}

func TestHomeProspectsRequireReviewedCommercialEvidence(t *testing.T) {
	owner := ids.NewV7()
	var leads []contacts.HomeLead
	for i := range 1000 {
		leads = append(leads, contacts.HomeLead{ID: ids.NewV7(), OwnerID: &owner, Name: "Import", HasEmail: true, AssessmentStatus: "dormant", CreatedAt: leadNow.Add(time.Duration(i-1000) * time.Hour)})
	}
	leads[0].Score = 30
	leads[1].Score = 15
	out := homeLeadSection(leads, leadDay())
	if out.Prospects != nil || *out.DormantCount != 1000 || len(out.Rows) != 0 || out.Folded != nil {
		t.Fatal("dormant imports became sales recommendations")
	}
	old := leadNow.AddDate(-1, 0, 0)
	recent := contacts.HomeLead{ID: ids.NewV7(), Name: "Known", Title: new("Director"), OwnerID: &owner, HasPhone: true, Score: 15, LastActivityAt: &old, AssessmentStatus: "review"}
	leads = append(leads, recent)
	day := leadDay()
	if homeLeadSection(leads, day).Prospects != nil {
		t.Fatal("title recommended without a review")
	}
	decision := briefapi.HomeDecision{Obligation: "lead:" + recent.ID.String(), Action: briefapi.HomeDecisionActionRoutine, LeadEngagement: new(commonapi.LeadEngagementNetworking), Why: "They exchanged introductions."}
	day.review = &briefapi.HomeReview{Decisions: []briefapi.HomeDecision{decision}}
	if homeLeadSection(leads, day).Prospects != nil {
		t.Fatal("networking became buying intent")
	}
	decision.LeadEngagement = new(commonapi.LeadEngagementCommercial)
	decision.Why = "They discussed a pilot. Check whether the project resumed."
	day.review.Decisions[0] = decision
	out = homeLeadSection(leads, day)
	if out.Prospects == nil || len(*out.Prospects) != 1 || (*out.Prospects)[0].AssessmentReason == nil || *(*out.Prospects)[0].AssessmentReason != decision.Why || out.Folded.Count != 1 {
		t.Fatalf("missing commercial context: %+v", out)
	}
	leads = append(leads, contacts.HomeLead{ID: ids.NewV7(), Name: "Replied", LastInboundAt: &old, LastOutboundAt: &leadNow})
	if dayOut := homeLeadSection(leads, day); dayOut.Waiting == nil || dayOut.Prospects == nil || len(*dayOut.Prospects) != 1 {
		t.Fatal("a reply sent today hid another lead's commercial interest")
	}
	leads = append(leads, waitingLead("Enquiry", 10, 1))
	if dayOut := homeLeadSection(leads, day); dayOut.Prospects != nil || len(dayOut.Rows) != 1 {
		t.Fatalf("due work = %+v", dayOut)
	}
}

func TestOnlyTheDisplayedLeadAttemptAbsorbsItsUrgentTask(t *testing.T) {
	day := leadDay()
	day.represented = map[string]bool{}
	lead := dueAttempt("Buyer", -5, 30)
	task := ids.NewV7()
	lead.NextTaskID = &task
	leads := homeLeadSection([]contacts.HomeLead{lead}, day)
	queue := []briefapi.WorklistItem{
		{Id: task.String(), Source: sourceTask, Subject: aboutRecord(subjectLead, lead.ID), Urgent: new(true)},
		{Id: "second", Source: sourceTask, Subject: aboutRecord(subjectLead, lead.ID), Urgent: new(true)},
	}
	queue[0].Level = levelPinned
	queue[0].Because = []briefapi.WorklistReason{{Kind: briefapi.WorklistReasonKindPinned}}
	other, _, _ := sortHomeDay(queue, nil, day.represented)
	other, pins := mergeHomeSteps(other, nil, day.represented, nil)
	order := homeOrder(briefapi.HomeDeals{Leads: leads, OtherWork: other}, pins...)
	if len(order) == 0 || order[0].Obligation != "lead:"+lead.ID.String() {
		t.Fatalf("lost the pinned attempt: %+v", order)
	}
	counts := homeCounts(nil, other, 0, leads.Rows, day.asOf, day.loc)
	if len(leads.Rows) != 1 || len(other) != 1 || other[0].Id != "second" || counts.WorkThrough != 2 {
		t.Fatalf("lost a second task or repeated an attempt: %+v, %+v", other, counts)
	}
}

func TestAHomeLeadRowCarriesTheDayTheLeadWasCreated(t *testing.T) {
	lead := waitingLead("Contact A", 30, 50)
	lead.CreatedAt = leadNow.Add(-7 * 24 * time.Hour)
	row := homeLeadRow(homeLeadEntry{lead: &lead, state: briefapi.HomeLeadRowStateReplyDue}, 0, leadDay())
	if !row.ArrivedAt.Equal(lead.CreatedAt) {
		t.Fatalf("arrived_at = %v, want %v", row.ArrivedAt, lead.CreatedAt)
	}
}

func TestFreshInquiryPrecedesDeadlinesWithoutAskingForAVendorReply(t *testing.T) {
	t.Parallel()
	day := leadDay()
	before := leadNow.Add(-2 * time.Hour)
	day.brief = &before
	pitch := waitingLead("pitch", 30, 1)
	pitch.CreatedAt = leadNow.AddDate(0, -1, 0)
	pitch.LastInboundAt = new(leadNow.Add(-time.Minute))
	pitch.InboundIDs = []ids.UUID{ids.NewV7()}
	spam := waitingLead("spam", 10, 99)
	spam.LastInboundAt = &leadNow
	spam.NextTaskDueAt = new(leadNow.Add(48 * time.Hour))
	earlier := waitingLead("earlier", -10, 90)
	earlier.LastInboundAt = &before
	day.review = &briefapi.HomeReview{Decisions: []briefapi.HomeDecision{
		{Obligation: "lead:" + pitch.ID.String(), LeadIntent: new(commonapi.LeadIntentVendor), Action: briefapi.HomeDecisionActionSkip, Why: "They offer recruiting services."},
		{Obligation: "lead:" + spam.ID.String(), LeadIntent: new(commonapi.LeadIntentSpam), Action: briefapi.HomeDecisionActionSkip},
	}}
	got := homeLeadSection([]contacts.HomeLead{earlier, spam, pitch}, day)
	if len(got.Rows) != 2 || got.Rows[0].Name != "pitch" || got.Rows[1].Name != "earlier" {
		t.Fatalf("priority: %v", names(got.Rows))
	}
	row := got.Rows[0]
	if !row.NewSinceBrief || row.LastInboundAt == nil || !row.LastInboundAt.Equal(*pitch.LastInboundAt) || !row.ArrivedAt.Equal(pitch.CreatedAt) || row.LastInboundId == nil || ids.UUID(*row.LastInboundId) != pitch.InboundIDs[0] || row.AssessmentReason == nil || row.Action.Kind != briefapi.HomeLeadActionKindOpenLead {
		t.Fatalf("inquiry: %+v", row)
	}
	pitch.LastOutboundAt = &leadNow
	if got := homeLeadSection([]contacts.HomeLead{pitch}, day); len(got.Rows) != 0 {
		t.Fatal("answered pitch stayed at the front")
	}
	pitch.LastOutboundAt = nil
	pitch.FirstResponseAt = &leadNow
	if got := homeLeadSection([]contacts.HomeLead{pitch}, day); len(got.Rows) != 0 {
		t.Fatal("recorded first response did not settle an inquiry")
	}
	pitch.FirstResponseAt = nil
	day.asOf = leadNow.Add(24 * time.Hour)
	if got := homeLeadSection([]contacts.HomeLead{pitch}, day); len(got.Rows) != 0 {
		t.Fatal("old pitch stayed at the front")
	}
}

func TestALeadThatWritesAfterOurCallNeedsAReplyPastTheFirstDay(t *testing.T) {
	t.Parallel()
	called, wrote := leadNow.Add(-5*24*time.Hour), leadNow.Add(-3*24*time.Hour)
	lead := waitingLead("called", 60, 50)
	lead.OwesReply, lead.Deadline, lead.SLAState = false, nil, nil
	lead.CreatedAt = leadNow.Add(-6 * 24 * time.Hour)
	lead.FirstResponseAt, lead.LastInboundAt = &called, &wrote
	got := homeLeadSection([]contacts.HomeLead{lead}, leadDay())
	if len(got.Rows) != 1 || got.Rows[0].WroteAgain == nil || !*got.Rows[0].WroteAgain {
		t.Fatalf("a message after our call is folded: %+v", got)
	}
	lead.FirstResponseAt, lead.LastInboundAt = &wrote, &called
	if got := homeLeadSection([]contacts.HomeLead{lead}, leadDay()); len(got.Rows) != 0 {
		t.Fatalf("a message our call answered asks for a reply: %+v", got.Rows)
	}
}

func TestSpamKeepsOnlyTheTaskDueToday(t *testing.T) {
	t.Parallel()
	day := leadDay()
	spam := waitingLead("junk", 5, 95)
	spam.LastInboundAt = &leadNow
	day.review = &briefapi.HomeReview{Decisions: []briefapi.HomeDecision{{Obligation: "lead:" + spam.ID.String(), LeadIntent: new(commonapi.LeadIntentSpam)}}}
	if got := homeLeadSection([]contacts.HomeLead{spam}, day); len(got.Rows) != 0 {
		t.Fatal("spam created a reply obligation")
	}
	spam.NextTaskDueAt = &leadNow
	got := homeLeadSection([]contacts.HomeLead{spam}, day)
	if len(got.Rows) != 1 || got.Rows[0].State != briefapi.HomeLeadRowStateAttemptDue {
		t.Fatalf("lost the real task: %+v", got.Rows)
	}
}

func TestHomeAndMyLeadsSharePotentialOrderBeforeThePageCut(t *testing.T) {
	day := leadDay()
	owner := ids.NewV7()
	recent := leadNow.AddDate(-1, 0, 0)
	older := recent.AddDate(-1, 0, 0)
	var leads []contacts.HomeLead
	for range 60 {
		leads = append(leads, contacts.HomeLead{ID: ids.NewV7(), OwnerID: &owner, Name: "Recent", LastActivityAt: &recent, AssessmentStatus: "review"})
	}
	high := contacts.HomeLead{ID: ids.NewV7(), OwnerID: &owner, Name: "Director", LastActivityAt: &older, Score: 15, AssessmentStatus: "review"}
	buyer := leads[0]
	buyer.HasEmail = true
	leads[0] = buyer
	leads = append(leads, high)
	if pending := ReviewLeadOrder(leads, day.asOf); pending[0].ID != high.ID {
		t.Fatal("review missed the first lead on Home")
	}
	leads[2].Score = high.Score
	day.review = &briefapi.HomeReview{Decisions: []briefapi.HomeDecision{
		{Obligation: "lead:" + buyer.ID.String(), Action: briefapi.HomeDecisionActionRoutine, LeadEngagement: new(commonapi.LeadEngagementCommercial), Why: "Asked about a pilot."},
		{Obligation: "lead:" + leads[1].ID.String(), Action: briefapi.HomeDecisionActionSkip, LeadEngagement: new(commonapi.LeadEngagementNetworking), Why: "Met at a conference."},
		{Obligation: "lead:" + high.ID.String(), Action: briefapi.HomeDecisionActionSkip, LeadEngagement: new(commonapi.LeadEngagementColleague), Why: "A colleague made the introduction."},
	}}
	home := homeLeadSection(leads, day)
	order := LeadOrder(leads, day.asOf, day.review)
	if len(order) != len(leads) || order[0] != buyer.ID || order[1] != high.ID || order[2] != leads[1].ID || order[3] != leads[2].ID {
		t.Fatalf("unexpected lead order: %v", order)
	}
	if home.Folded == nil || home.Folded.Entries == nil || len(*home.Folded.Entries) < 3 {
		t.Fatal("missing open leads")
	}
	if (*home.Folded.Entries)[1].AssessmentReason == nil || len(home.Rows) != 0 || home.Prospects == nil || len(*home.Prospects) != 1 {
		t.Fatal("colleague context must remain visible without becoming a sales recommendation")
	}
	for i, row := range *home.Folded.Entries {
		if i < 3 && row.AssessmentReason == nil {
			t.Fatalf("missing explanation on card %d", i)
		}
		if ids.UUID(row.Id) != order[i] {
			t.Fatalf("Home and My Leads disagree at %d", i)
		}
	}
}

func TestMeetingEvidenceOutranksTitleOnlyBeforeReview(t *testing.T) {
	day := leadDay()
	owner := ids.NewV7()
	contact := contacts.HomeLead{ID: ids.NewV7(), OwnerID: &owner, Name: "Owner", Score: 15, ScoreReason: new("decision_maker_title"), AssessmentStatus: "review"}
	booked := contacts.HomeLead{ID: ids.NewV7(), OwnerID: &owner, Name: "Guest", Score: 29, HasEngagement: true, LastMeetingAt: new(leadNow.AddDate(0, 0, -5)), ScoreReason: new("decision_maker_title"), AssessmentStatus: "review"}
	day.review = &briefapi.HomeReview{Decisions: []briefapi.HomeDecision{
		{Obligation: "lead:" + contact.ID.String(), Action: briefapi.HomeDecisionActionSkip, LeadEngagement: new(commonapi.LeadEngagementColleague), Why: "A colleague met them."},
	}}
	leads := []contacts.HomeLead{contact, booked}
	home := homeLeadSection(leads, day)
	if home.Folded == nil || home.Folded.Entries == nil || len(*home.Folded.Entries) != 2 || ids.UUID((*home.Folded.Entries)[0].Id) != booked.ID || home.Prospects != nil {
		t.Fatalf("a booking is context, not proof of a purchase: %+v", home)
	}
	if order := LeadOrder(leads, day.asOf, day.review); len(order) != 2 || order[0] != booked.ID {
		t.Fatalf("unexpected order: %v", order)
	}
}

func TestOldEngagementRanksBelowAReviewedReason(t *testing.T) {
	owner := ids.NewV7()
	old, recent := new(leadNow.AddDate(-2, 0, 0)), new(leadNow.AddDate(0, 0, -20))
	quiet := func(name string, score int) contacts.HomeLead {
		return contacts.HomeLead{ID: ids.NewV7(), OwnerID: &owner, Name: name, Score: score, HasEngagement: true, AssessmentStatus: "review"}
	}
	reviewed := quiet("Reviewed", 15)
	reviewed.HasEngagement, reviewed.ScoreReason = false, new("decision_maker_title")
	day := leadDay()
	day.review = &briefapi.HomeReview{Decisions: []briefapi.HomeDecision{
		{Obligation: "lead:" + reviewed.ID.String(), Action: briefapi.HomeDecisionActionRoutine, LeadEngagement: new(commonapi.LeadEngagementNetworking), Why: "Met at a trade fair."},
	}}
	oldReply, oldMeeting := quiet("Old reply", 40), quiet("Old meeting", 55)
	oldReply.LastInboundAt, oldMeeting.LastMeetingAt = old, old
	// Our own later mail and a note say nothing about the buyer.
	oldReply.LastOutboundAt, oldReply.LastActivityAt = recent, recent
	recentMeeting := quiet("Recent meeting", 50)
	recentMeeting.LastMeetingAt = recent

	order := LeadOrder([]contacts.HomeLead{oldReply, oldMeeting, reviewed, recentMeeting}, day.asOf, day.review)
	if want := []ids.UUID{recentMeeting.ID, reviewed.ID, oldMeeting.ID, oldReply.ID}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	title := reviewed
	title.Score = 70
	first := ReviewLeadOrder([]contacts.HomeLead{oldMeeting, title, recentMeeting}, day.asOf)
	if first[0].ID != recentMeeting.ID || first[1].ID != title.ID || first[2].ID != oldMeeting.ID {
		t.Fatalf("review reads %s, %s, %s", first[0].Name, first[1].Name, first[2].Name)
	}
}

func TestVerifiedBuyerCanLeadTheQueueBeforePersonalReview(t *testing.T) {
	buyer := quietEntry(&contacts.HomeLead{Score: 95, HasEngagement: true, BuyerConfirmed: true, ScoreReason: new("manual:buyer_evidence:purchase")}, briefapi.HomeDecision{}, leadNow)
	if quietPriority(buyer) != 0 {
		t.Fatal("verified evidence was waiting for personal review")
	}
	buyer.decision.LeadEngagement = new(commonapi.LeadEngagementRejection)
	if quietPriority(buyer) == 0 {
		t.Fatal("a rejection still recommends outreach")
	}
}

func TestHomeAndLeadsKeepFreshInquiriesAheadOfReviewedWork(t *testing.T) {
	t.Parallel()
	day := leadDay()
	first, second := waitingLead("First", 10, 1), waitingLead("Second", 15, 1)
	ordinary, chosen := waitingLead("Routine", 5, 1), waitingLead("Chosen", 30, 1)
	first.LastInboundAt, second.LastInboundAt = &day.asOf, &day.asOf
	sent := day.asOf.Add(-time.Hour)
	answered := contacts.HomeLead{ID: ids.NewV7(), LastInboundAt: new(sent.Add(-time.Hour)), LastOutboundAt: &sent}
	quiet := contacts.HomeLead{ID: ids.NewV7()}
	key := "lead:" + second.ID.String()
	day.review = &briefapi.HomeReview{First: &key, AsOf: &day.asOf, Decisions: []briefapi.HomeDecision{
		{Obligation: key, Action: briefapi.HomeDecisionActionAct, Why: "Send pricing."},
		{Obligation: "lead:" + chosen.ID.String(), Action: briefapi.HomeDecisionActionCheck, Why: "Confirm timing."},
	}}
	leads := []contacts.HomeLead{quiet, ordinary, second, answered, chosen, first}
	want := []ids.UUID{first.ID, second.ID, chosen.ID, ordinary.ID, answered.ID, quiet.ID}
	if got := LeadOrder(leads, day.asOf, day.review); !slices.Equal(got, want) {
		t.Fatalf("Leads order %v, want %v", got, want)
	}
	home := homeLeadSection(leads, day)
	if len(home.Rows) != 4 || home.Waiting == nil || len(*home.Waiting) != 1 || home.Folded == nil || home.Folded.Count != 1 {
		t.Fatalf("work was lost or repeated: %+v", home)
	}
	for i, row := range home.Rows {
		if ids.UUID(row.Id) != want[i] || row.Rank != i {
			t.Fatalf("Home position %d: %+v", i, row)
		}
	}
}

func TestReviewOrderKeepsRepliesInContextAndQuietLeadsSeparate(t *testing.T) {
	t.Parallel()
	sent := leadNow.Add(-time.Hour)
	answered := contacts.HomeLead{ID: ids.NewV7(), LastInboundAt: new(sent.Add(-time.Hour)), LastOutboundAt: &sent}
	inquiry := contacts.HomeLead{ID: ids.NewV7(), LastInboundAt: &leadNow}
	quiet := contacts.HomeLead{ID: ids.NewV7()}
	due := waitingLead("Buyer", 10, 1)
	leads := []contacts.HomeLead{quiet, answered, inquiry, due}
	rows := ReviewLeadOrder(leads, leadNow)
	if len(rows) != len(leads) {
		t.Fatalf("review contains %d leads", len(rows))
	}
	for i, want := range []contacts.HomeLead{due, inquiry, answered, quiet} {
		if rows[i].ID != want.ID || rows[i].Visible != (i < 3) {
			t.Fatalf("unexpected review entry at %d: %+v", i, rows[i])
		}
	}
	if rows[0].State != briefapi.HomeLeadRowStateReplyDue || rows[1].State != briefapi.HomeLeadRowStateAnswered || rows[2].State != "" || rows[3].State != "" {
		t.Fatalf("unexpected review states: %+v", rows)
	}
}

func TestHomeDeliveryFailureDoesNotBringAFutureTaskForward(t *testing.T) {
	t.Parallel()
	day := leadDay()
	task := ids.NewV7()
	day.instructions = map[string]*string{task.String(): new("Compare freight quotes")}
	day.represented = map[string]bool{}
	lead := dueAttempt("Sam", 7*24*60, 40)
	lead.AssessmentStatus = "delivery_failed"
	lead.NextTaskID, lead.NextTaskSubject = &task, new("Send quote")
	rows := homeLeadSection([]contacts.HomeLead{lead}, day).Rows
	if len(rows) != 1 || rows[0].NextAttempt != nil || day.represented[task.String()] {
		t.Fatalf("future task took the failed message's place: %+v", rows)
	}
}
