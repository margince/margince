// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestHomeReviewRunsInsideLocalWorkingHoursAcrossDaylightChange(t *testing.T) {
	hours := identity.DefaultWorkingHours("Europe/Berlin")
	for _, tc := range []struct {
		at   string
		want bool
	}{
		{"2026-03-27T07:59:00Z", false},
		{"2026-03-27T08:00:00Z", true},
		{"2026-03-29T08:00:00Z", false},
		{"2026-03-30T07:00:00Z", true},
		{"2026-03-30T15:00:00Z", false},
	} {
		now, err := time.Parse(time.RFC3339, tc.at)
		if err != nil {
			t.Fatal(err)
		}
		if _, active, err := inReviewWindow(hours, now); err != nil || active != tc.want {
			t.Errorf("%s active %t: %v", tc.at, active, err)
		}
	}
}

func TestHomeReviewBindsAuthorityEvidenceAndDueBoundary(t *testing.T) {
	passport := ids.NewV7()
	at := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	rev := func(credential ids.UUID, subject string, now time.Time) string {
		t.Helper()
		in := homereview.Input{Facts: []homereview.Fact{{Summary: subject, Due: at.Format(time.RFC3339)}}}
		if err := bindReview(&in, reviewStamp{passport: credential}, now, nil); err != nil {
			t.Fatal(err)
		}
		return in.Revision
	}
	base := rev(passport, "quote", at)
	if rev(passport, "quote", at.Add(time.Hour)) != base || rev(passport, "quote", at.Add(-time.Hour)) == base ||
		rev(ids.NewV7(), "quote", at) == base || rev(passport, "call", at) == base {
		t.Fatal("a clock tick alone must not change the revision, a due boundary or changed authority or work must")
	}
}

func TestDealReviewDoesNotMistakeAColleagueForABuyerReply(t *testing.T) {
	direction := crmcontracts.ActivityDirectionInbound
	name := "Sam"
	mail := crmcontracts.Activity{
		Kind: crmcontracts.ActivityKindEmail, Direction: &direction,
		Voice: &crmcontracts.ActivityVoice{Author: &crmcontracts.ActivityAuthor{Kind: crmcontracts.ActivityAuthorKindColleague, DisplayName: &name}},
	}
	fact := reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{mail}, nil, time.UTC)
	if !strings.Contains(fact.Summary, "outbound by Sam (colleague, seller=false)") || strings.Contains(fact.Summary, "inbound") {
		t.Fatalf("internal reply attributed to a customer: %q", fact.Summary)
	}
}

func TestFoldedLeadsDoNotCrowdOutTodaysReview(t *testing.T) {
	now := time.Date(2026, 1, 6, 1, 0, 0, 0, time.FixedZone("local", 7*3600))
	sent, received := now.Add(-30*time.Minute), now.Add(-2*time.Hour)
	previous := received.Add(-time.Hour)
	tomorrow := now.AddDate(0, 0, 1)
	reader, contact := ids.NewV7(), ids.NewV7()
	leads := make([]contacts.HomeLead, 1200)
	for i := range leads {
		leads[i] = contacts.HomeLead{ID: ids.NewV7(), OwnerID: &reader, ContactIDs: []ids.UUID{ids.NewV7()}}
	}
	leads = append(leads,
		contacts.HomeLead{ID: ids.NewV7(), OwnerID: &reader, LastActivityAt: &sent, AssessmentStatus: "automatic_reply"},
		contacts.HomeLead{ID: ids.NewV7(), OwnerID: &reader, LastActivityAt: &sent, AssessmentStatus: "delivery_failed"},
		contacts.HomeLead{ID: ids.NewV7(), LastInboundAt: &previous, LastOutboundAt: &received},
		contacts.HomeLead{ID: ids.NewV7(), NextTaskDueAt: &tomorrow},
		contacts.HomeLead{ID: ids.NewV7(), Name: "inquiry", OwnerID: &reader, OwesReply: true, ContactIDs: []ids.UUID{contact}},
		contacts.HomeLead{ID: ids.NewV7(), Name: "due", OwnerID: &reader, NextTaskDueAt: &received},
		contacts.HomeLead{ID: ids.NewV7(), Name: "waiting", OwnerID: &reader, LastInboundAt: &received, LastOutboundAt: &sent},
		contacts.HomeLead{ID: ids.NewV7(), Name: "follow-up", OwnerID: &reader, NextTaskDueAt: &tomorrow, LastInboundAt: &sent, LastOutboundAt: &received})
	in := homereview.Input{Subjects: &model.Subjects{}}
	includeLeads(&in, leads, reader, now, time.UTC)
	if len(in.Facts) != 4 || len(in.Subjects.Leads) != 4 || len(in.Subjects.Contacts) != 1 || in.Subjects.Contacts[0] != contact {
		t.Fatalf("review has %d facts and %d contacts", len(in.Facts), len(in.Subjects.Contacts))
	}
	if strings.Contains(in.Facts[0].Summary, "linked task") || in.Facts[1].Due != "2026-01-05" || !strings.Contains(in.Facts[1].Summary, "due 2026-01-05") {
		t.Fatal(in.Facts[1].Summary)
	}
	if !strings.Contains(in.Facts[2].Summary, "no action due") || in.Facts[3].Due != "" {
		t.Fatalf("unexpected waiting or follow-up advice: %+v", in.Facts[2:])
	}
	for i, f := range in.Facts {
		if f.Obligation != (i == 0 || i == 3) {
			t.Fatalf("%s obligation = %t", leads[len(leads)-4+i].Name, f.Obligation)
		}
		want := leads[len(leads)-4+i].ID
		if f.Record != want.String() || in.Subjects.Leads[i] != want {
			t.Fatalf("review source %d does not match the visible lead", i)
		}
	}
}

func TestFoldedLeadLinkedToTaskRetainsContactScope(t *testing.T) {
	lead, contact := ids.NewV7(), ids.NewV7()
	in := homereview.Input{Subjects: &model.Subjects{Leads: []ids.UUID{lead}}}
	includeLeads(&in, []contacts.HomeLead{{ID: lead, ContactIDs: []ids.UUID{contact}}}, ids.NewV7(), time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC), time.UTC)
	if len(in.Facts) != 0 || len(in.Subjects.Contacts) != 1 || in.Subjects.Contacts[0] != contact {
		t.Fatal("a linked task must keep the contact restriction without another lead suggestion")
	}
}

func TestNightlyAndHourlySlotsUseTheLocalDateAndElapsedTime(t *testing.T) {
	hours := identity.WorkingHours{Days: []int{7}, StartMinute: 0, EndMinute: 12 * 60, Timezone: "America/New_York"}
	user := ids.From[ids.UserKind](ids.NewV7())
	spec := runner.HomeReviewSpec()
	at := func(instant string) reviewDay {
		t.Helper()
		now, err := time.Parse(time.RFC3339, instant)
		if err != nil {
			t.Fatal(err)
		}
		local, onShift, err := inReviewWindow(hours, now)
		if err != nil {
			t.Fatal(err)
		}
		return reviewDay{local: local, onShift: onShift, triggers: dayTriggers(spec.TriggerRef(time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC), user))}
	}
	before := at("2026-11-01T03:59:00Z")
	night := at("2026-11-01T04:00:00Z")
	if before.onShift || before.nextTrigger() == "" || night.nextTrigger() == before.nextTrigger() || !strings.Contains(night.nextTrigger(), "2026-11-01") {
		t.Fatal("night slot must follow the local calendar, including days off")
	}
	if night.nextTrigger() != night.triggers[1] || before.nextTrigger() != before.triggers[0] {
		t.Fatal("starting on shift must skip the night slot")
	}
	first := at("2026-11-01T05:20:00Z")
	repeated := at("2026-11-01T06:19:59Z")
	repeated.last = &first.local
	repeated.used = 2
	if repeated.nextTrigger() != "" {
		t.Fatal("a repeated local hour shortened the cooldown")
	}
	repeated.local = repeated.local.Add(time.Second)
	if repeated.nextTrigger() == "" || repeated.nextTrigger() == first.triggers[1] {
		t.Fatal("a full elapsed hour needs a fresh occurrence")
	}
	repeated.used = reviewsPerDay
	if repeated.nextTrigger() != "" || repeated.current(night.triggers[0]) {
		t.Fatal("exhausted slots must reject delayed work")
	}
}

func TestLeadReviewSeparatesBuyerWordsFromOurOutreach(t *testing.T) {
	const request = "Please price a network audit."
	var summary strings.Builder
	var fact homereview.Fact
	mail := crmcontracts.Activity{Body: new(request)}
	appendTouch(&summary, &fact, mail, false)
	if len(fact.BuyerEvidence) != 0 || !strings.Contains(summary.String(), request) {
		t.Fatal("outreach became buyer evidence")
	}
	summary.Reset()
	appendTouch(&summary, &fact, mail, true)
	if len(fact.BuyerEvidence) != 1 || fact.BuyerEvidence[0] != request || strings.Contains(summary.String(), request) {
		t.Fatal("inbound words missing or copied twice")
	}
	mail.Body = new("No thank you.\n\n> Please price a network audit.")
	appendTouch(&summary, &fact, mail, true)
	if len(fact.BuyerEvidence) != 2 || strings.Contains(fact.BuyerEvidence[1], request) {
		t.Fatal("quoted seller words became a buyer request")
	}
	mail.EmailSummary = &crmcontracts.EmailSummary{DisplayStatus: crmcontracts.EmailAccessStatusWithheld}
	fact = homereview.Fact{}
	summary.Reset()
	appendTouch(&summary, &fact, mail, true)
	if len(fact.BuyerEvidence) != 0 || strings.Contains(summary.String(), request) {
		t.Fatal("withheld mail entered the review")
	}
	mail.Body = nil
	mail.EmailSummary = &crmcontracts.EmailSummary{Preview: new("No thanks. > Please price a network audit.")}
	appendTouch(&summary, &fact, mail, true)
	if len(fact.BuyerEvidence) != 0 || strings.Contains(summary.String(), request) {
		t.Fatal("a flattened preview supplied a seller quotation")
	}
}

func TestRetainsAnInquiryAfterThreeSellerUpdates(t *testing.T) {
	request, ack := ids.NewV7(), ids.NewV7()
	lead := contacts.HomeLead{ActivityIDs: []ids.UUID{ids.NewV7(), ids.NewV7(), ack}, InboundIDs: []ids.UUID{ack, request}}
	if got := leadCitations(lead); len(got) != 4 || got[3] != request {
		t.Fatalf("wrong citations: %v", got)
	}
}

func TestAccountBriefSeparatesDatesActorsAndEvidence(t *testing.T) {
	t.Parallel()
	reader, owner := ids.NewV7(), ids.NewV7()
	entered := time.Date(2026, 1, 5, 19, 0, 0, 0, time.UTC)
	closeDate := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	now := entered.In(time.FixedZone("local", 7*3600))
	deal := deals.HomeDeal{
		Name: "Hosting", StageLabel: "Proposal", OwnerID: &owner, CompanyOwnerID: &reader, Scope: new("Managed hosting"),
		StageEnteredAt: &entered, ForecastClose: &closeDate, AmountMinor: new(int64(750000)), Currency: new("EUR"),
	}
	appointment := crmcontracts.Activity{
		Kind: crmcontracts.ActivityKindMeeting, OccurredAt: entered, OccurredPrecision: "day",
		MeetingStatus: new(crmcontracts.ActivityMeetingStatusBooked),
	}
	note := crmcontracts.Activity{
		Kind: crmcontracts.ActivityKindEmail, Body: new("Please confirm capacity.\n\n> We promise to deliver."),
		Voice: &crmcontracts.ActivityVoice{Author: &crmcontracts.ActivityAuthor{
			UserId: new(openapi_types.UUID(owner)), Kind: crmcontracts.ActivityAuthorKindColleague, DisplayName: new("Sam Doe"),
		}},
	}
	buried := crmcontracts.Activity{
		Kind: crmcontracts.ActivityKindEmail, Subject: new("private subject"), Body: new("private body"),
		EmailSummary: &crmcontracts.EmailSummary{DisplayStatus: crmcontracts.EmailAccessStatusWithheld, Preview: new("private preview")},
	}
	appointment.Id = openapi_types.UUID(ids.NewV7())
	note.Id = openapi_types.UUID(ids.NewV7())
	buried.Id = openapi_types.UUID(ids.NewV7())
	deal.ID = ids.NewV7()
	other := ids.NewV7()
	touches := map[ids.UUID]activities.DealActivityList{
		deal.ID: {Activities: []crmcontracts.Activity{appointment, note, buried}},
		other:   {Activities: []crmcontracts.Activity{appointment}},
	}
	in := homereview.Input{Subjects: &model.Subjects{}}
	filings := dealFilings(&in, []ids.UUID{deal.ID, other}, touches)
	if len(in.Subjects.Activities) != 3 {
		t.Fatalf("expected three distinct activities: %v", in.Subjects.Activities)
	}
	fact := reviewDeal(deal, reader, now, touches[deal.ID].Activities, filings, time.UTC)
	nameDealOwner(&fact, deal, map[ids.UUID]string{owner: "Sam Doe"})
	if fact.ReaderRole != "account_owner" || fact.Owner != "colleague Sam Doe" || fact.Due != "" || fact.Obligation {
		t.Fatalf("forecast on another owner's deal became a commitment: %+v", fact)
	}
	for _, want := range []string{"Proposal since 2026-01-06", "forecast close 2026-02-01", "7500.00 EUR", "Managed hosting", "2026-01-05 meeting", "status=booked", "[multiple deals]", "Sam Doe", "[author is deal owner]", "Please confirm capacity.", "withheld"} {
		if !strings.Contains(fact.Summary, want) {
			t.Errorf("missing %q in %s", want, fact.Summary)
		}
	}
	if strings.Contains(fact.Summary, "private") || strings.Contains(fact.Summary, "promise") || strings.Count(fact.Summary, "[multiple deals]") != 1 {
		t.Fatal(fact.Summary)
	}
}

func TestAColleaguesDatedCallbackDoesNotBelongToTheDealOwner(t *testing.T) {
	reader := ids.NewV7()
	due := time.Date(2026, 1, 5, 8, 0, 0, 0, time.UTC)
	task := crmcontracts.Activity{Kind: crmcontracts.ActivityKindTask, OccurredAt: due.AddDate(0, -2, 0), DueAt: &due, AssigneeId: new(openapi_types.UUID(ids.NewV7())), IsDone: new(false)}
	fact := reviewDeal(deals.HomeDeal{OwnerID: &reader}, reader, due, []crmcontracts.Activity{task}, nil, time.UTC)
	if !strings.Contains(fact.Summary, "another seller, done=false, due 2026-01-05") || fact.Obligation || fact.Due != "" {
		t.Fatal(fact)
	}
}

func TestUpcomingBookingEntersReviewWithoutAPastTouch(t *testing.T) {
	owner, meeting := ids.NewV7(), ids.NewV7()
	lead := contacts.HomeLead{OwnerID: &owner, UpcomingMeeting: &meeting, AssessmentStatus: "review", Source: "import"}
	if !leadConversation(lead, time.Time{}) {
		t.Fatal("booking missed")
	}
	if got := leadCitations(lead); len(got) != 1 || got[0] != meeting {
		t.Fatalf("citations %v", got)
	}
	lead.OwnerID = nil
	if leadConversation(lead, time.Time{}) {
		t.Fatal("unassigned booking entered personal review")
	}
}

func TestReviewKeepsTaskDateAcrossTimeZones(t *testing.T) {
	record := time.FixedZone("record", 3600)
	due := time.Date(2026, 1, 5, 22, 59, 59, 0, time.UTC)
	reader := ids.NewV7()
	now := due.In(time.FixedZone("viewer", 7*3600))
	task := activities.OpenTask{DueAt: &due}
	if got := reviewTask(task, reader, now, record).Due; got != "2026-01-05" {
		t.Fatalf("record date %s", got)
	}
	task.DueIntent = &crmcontracts.IntentTime{WallClock: "2026-01-06T23:59:59"}
	if got := reviewTask(task, reader, now, record).Due; got != "2026-01-06" {
		t.Fatalf("chosen day %s", got)
	}
	task.DueHasTime = true
	if got := reviewTask(task, reader, now, record).Due; got != due.Format(time.RFC3339) {
		t.Fatalf("timed task %s", got)
	}
}

func TestReviewDeferralAfterErasureIsBounded(t *testing.T) {
	last := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	d := reviewDay{local: last.Add(time.Hour), onShift: true, triggers: dayTriggers("day")}
	if d.canDefer() {
		t.Fatal("first review delayed")
	}
	d.used, d.last = 2, &last
	if !d.canDefer() {
		t.Fatal("did not wait for cleanup")
	}
	d.local = d.local.Add(10 * time.Minute)
	if d.canDefer() || d.nextTrigger() == "" {
		t.Fatal("cleanup starved review")
	}
}
