// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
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
	direction := commonapi.ActivityDirectionInbound
	name := "Sam"
	mail := commonapi.Activity{
		Kind: commonapi.ActivityKindEmail, Direction: &direction,
		Voice: &commonapi.ActivityVoice{Author: &commonapi.ActivityAuthor{Kind: commonapi.ActivityAuthorKindColleague, DisplayName: &name}},
	}
	fact := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []commonapi.Activity{mail}, nil, nil, time.UTC, time.UTC))
	if !strings.Contains(fact, "SENT") || !strings.Contains(fact, "by Sam (colleague)") || strings.Contains(fact, entryReceived) {
		t.Fatalf("internal reply attributed to a customer: %q", fact)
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
	// The enquiry owed a reply leads, then the newest exchange; the lead with no messages is last.
	named := map[string]homereview.Fact{}
	order := make([]string, 0, len(in.Facts))
	for _, f := range in.Facts {
		for _, l := range leads[len(leads)-4:] {
			if f.Record == l.ID.String() {
				named[l.Name] = f
				order = append(order, l.Name)
			}
		}
	}
	if strings.Join(order, ",") != "inquiry,waiting,follow-up,due" {
		t.Fatalf("lead order %v", order)
	}
	if strings.Contains(named["inquiry"].Summary, "linked task") || named["due"].Due != "2026-01-05" || !strings.Contains(named["due"].Summary, "due 2026-01-05") {
		t.Fatal(named["due"].Summary)
	}
	if !strings.Contains(named["waiting"].Summary, "no action due") || named["follow-up"].Due != "" {
		t.Fatalf("unexpected waiting or follow-up advice: %+v", in.Facts[1:])
	}
	for name, f := range named {
		if f.Obligation != (name == "inquiry" || name == "follow-up") {
			t.Fatalf("%s obligation = %t", name, f.Obligation)
		}
	}
	for i, f := range in.Facts {
		if in.Subjects.Leads[i].String() != f.Record {
			t.Fatalf("review source %d does not match the visible lead", i)
		}
	}
}

// A review has room for a set number of leads. A new website enquiry that
// waits for our reply must not be the one left out behind old quiet leads.
func TestANewEnquiryOwedAReplyIsReviewedAheadOfOldQuietLeads(t *testing.T) {
	now := time.Date(2026, 1, 6, 9, 0, 0, 0, time.UTC)
	reader := ids.NewV7()
	var leads []contacts.HomeLead
	for i := range 30 {
		outbound, inbound := now.AddDate(0, 0, -40-i), now.AddDate(0, 0, -39-i)
		leads = append(leads, contacts.HomeLead{
			ID: ids.NewV7(), Name: fmt.Sprintf("old %d", i), Source: string(provenance.RecordSourceWebform), OwnerID: &reader, LastInboundAt: &inbound, LastOutboundAt: &outbound,
		})
	}
	asked := now.Add(-time.Hour)
	enquiry := contacts.HomeLead{ID: ids.NewV7(), Name: "new enquiry", Source: string(provenance.RecordSourceWebform), OwnerID: &reader, OwesReply: true, LastInboundAt: &asked}
	leads = append(leads, enquiry)
	in := homereview.Input{Reader: "rep", Revision: "1", Day: "2026-01-06", Subjects: &model.Subjects{}}
	includeLeads(&in, leads, reader, now, time.UTC)
	if len(in.Facts) <= 25 || in.Facts[0].Record != enquiry.ID.String() || slices.ContainsFunc(in.Facts, func(f homereview.Fact) bool { return f.Obligation }) {
		t.Fatalf("%d leads are visible, some may be obligations, so the review's lead room is never reached", len(in.Facts))
	}
	review, err := homereview.Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.Evidence, "new enquiry") {
		t.Fatalf("the new enquiry was left out of the review: %.400s", review.Evidence)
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
	var fact homereview.Fact
	mail := commonapi.Activity{Kind: commonapi.ActivityKindEmail, Body: new(request)}
	if e := touchEntry(&fact, mail, touchText, time.UTC); len(fact.BuyerEvidence) != 0 || !strings.Contains(e.Text, request) {
		t.Fatal("outreach became buyer evidence")
	}
	if e := touchEntry(&fact, mail, touchBuyer, time.UTC); len(fact.BuyerEvidence) != 1 || fact.BuyerEvidence[0] != request || strings.Contains(e.Text, request) {
		t.Fatal("inbound words missing or copied twice")
	}
	mail.Body = new("No thank you.\n\n> Please price a network audit.")
	touchEntry(&fact, mail, touchBuyer, time.UTC)
	if len(fact.BuyerEvidence) != 2 || strings.Contains(fact.BuyerEvidence[1], request) {
		t.Fatal("quoted seller words became a buyer request")
	}
	mail.EmailSummary = &commonapi.EmailSummary{DisplayStatus: commonapi.EmailAccessStatusWithheld}
	fact = homereview.Fact{}
	if e := touchEntry(&fact, mail, touchBuyer, time.UTC); len(fact.BuyerEvidence) != 0 || strings.Contains(e.Text, request) {
		t.Fatal("withheld mail entered the review")
	}
	mail.Body = nil
	mail.EmailSummary = &commonapi.EmailSummary{Preview: new("No thanks. > Please price a network audit.")}
	if e := touchEntry(&fact, mail, touchBuyer, time.UTC); len(fact.BuyerEvidence) != 0 || strings.Contains(e.Text, request) {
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
	appointment := commonapi.Activity{
		Kind: commonapi.ActivityKindMeeting, OccurredAt: entered, OccurredPrecision: "day",
		MeetingStatus: new(commonapi.ActivityMeetingStatusBooked),
	}
	note := commonapi.Activity{
		Kind: commonapi.ActivityKindEmail, Body: new("Please confirm capacity.\n\n> We promise to deliver."),
		Voice: &commonapi.ActivityVoice{Author: &commonapi.ActivityAuthor{
			UserId: new(openapi_types.UUID(owner)), Kind: commonapi.ActivityAuthorKindColleague, DisplayName: new("Sam Doe"),
		}},
	}
	buried := commonapi.Activity{
		Kind: commonapi.ActivityKindEmail, Subject: new("private subject"), Body: new("private body"),
		EmailSummary: &commonapi.EmailSummary{DisplayStatus: commonapi.EmailAccessStatusWithheld, Preview: new("private preview")},
	}
	appointment.Id = openapi_types.UUID(ids.NewV7())
	note.Id = openapi_types.UUID(ids.NewV7())
	buried.Id = openapi_types.UUID(ids.NewV7())
	deal.ID = ids.NewV7()
	other := ids.NewV7()
	touches := map[ids.UUID]activities.DealActivityList{
		deal.ID: {Activities: []commonapi.Activity{appointment, note, buried}},
		other:   {Activities: []commonapi.Activity{appointment}},
	}
	in := homereview.Input{Subjects: &model.Subjects{}}
	filings := dealFilings(&in, []ids.UUID{deal.ID, other}, touches, nil)
	if len(in.Subjects.Activities) != 3 {
		t.Fatalf("expected three distinct activities: %v", in.Subjects.Activities)
	}
	fact := reviewDeal(deal, reader, now, touches[deal.ID].Activities, filings, nil, time.UTC, time.UTC)
	nameDealOwner(&fact, deal, map[ids.UUID]string{owner: "Sam Doe"})
	text := factText(fact)
	if fact.ReaderRole != "account_owner" || fact.Owner != "colleague Sam Doe" || fact.Due != "" || fact.Obligation {
		t.Fatalf("forecast on another owner's deal became a commitment: %+v", fact)
	}
	for _, want := range []string{"Proposal since 2026-01-06", "forecast close 2026-02-01", "7500.00 EUR", "Managed hosting", "MEETING 2026-01-05, meeting", "status=booked", "[multiple deals]", "Sam Doe", "[author is deal owner]", "Please confirm capacity.", "withheld"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "private") || strings.Contains(text, "promise") || strings.Count(text, "[multiple deals]") != 1 {
		t.Fatal(text)
	}
}

func TestAColleaguesDatedCallbackDoesNotBelongToTheDealOwner(t *testing.T) {
	reader := ids.NewV7()
	due := time.Date(2026, 1, 5, 8, 0, 0, 0, time.UTC)
	task := commonapi.Activity{Kind: commonapi.ActivityKindTask, OccurredAt: due.AddDate(0, -2, 0), DueAt: &due, AssigneeId: new(openapi_types.UUID(ids.NewV7())), IsDone: new(false)}
	fact := reviewDeal(deals.HomeDeal{OwnerID: &reader}, reader, due, []commonapi.Activity{task}, nil, nil, time.UTC, time.UTC)
	if !strings.Contains(factText(fact), "another seller, done=false, due 2026-01-05") || fact.Obligation || fact.Due != "" {
		t.Fatal(fact)
	}
	deal := deals.HomeDeal{ID: ids.NewV7(), OwnerID: &reader}
	history := map[ids.UUID]activities.DealActivityList{deal.ID: {Activities: []commonapi.Activity{task}}}
	for name, want := range map[string]string{"Sam Doe": "colleague Sam Doe", "sam@example.org": "another seller"} {
		input := homereview.Input{Subjects: &model.Subjects{}}
		filings := dealFilings(&input, []ids.UUID{deal.ID}, history, map[ids.UUID]string{ids.UUID(*task.AssigneeId): name})
		text := factText(reviewDeal(deal, reader, due, history[deal.ID].Activities, filings, nil, time.UTC, time.UTC))
		if !strings.Contains(text, "assigned to "+want) || strings.Contains(text, "@") {
			t.Fatalf("task assignee: %s", text)
		}
	}
}

// factText is a fact as the reviewer reads it: the summary, then each entry.
func factText(f homereview.Fact) string {
	var b strings.Builder
	b.WriteString(f.Summary)
	for _, e := range f.Entries {
		fmt.Fprintf(&b, "\n%s (%s): %s", e.Head, e.Record, e.Text)
	}
	return b.String()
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
	if text := reviewTask(task, reader, now, record).Summary; !strings.Contains(text, "due at end of day") {
		t.Fatalf("date-only task lost its timing: %s", text)
	}
	if got := reviewTask(task, reader, now, record).Due; got != "2026-01-05" {
		t.Fatalf("record date %s", got)
	}
	task.DueIntent = &commonapi.IntentTime{WallClock: "2026-01-06T23:59:59"}
	if got := reviewTask(task, reader, now, record).Due; got != "2026-01-06" {
		t.Fatalf("chosen day %s", got)
	}
	task.DueHasTime = true
	if got := reviewTask(task, reader, now, record).Due; got != due.In(now.Location()).Format(time.RFC3339) {
		t.Fatalf("timed task %s", got)
	}
}

func TestReviewDeferralAfterErasureIsBounded(t *testing.T) {
	start := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	if cleanupActive(start, nil, nil) || !cleanupActive(start, &start, &start) {
		t.Fatal("expected a delay only for a fresh erasure")
	}
	if cleanupActive(start.Add(2*time.Minute), &start, &start) {
		t.Fatal("quiet period ended")
	}
	end := start.Add(10 * time.Minute)
	if cleanupActive(end, &start, &end) {
		t.Fatal("cleanup starved review")
	}
}

func TestReviewRefusalUsesTheActualRemainingWaitAndTheLocalDay(t *testing.T) {
	t.Parallel()
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	last := time.Date(2026, 3, 29, 1, 58, 0, 0, zone)
	day := reviewDay{local: last.Add(8 * time.Minute), lastRequest: &last, extras: []string{"one", "two"}, requested: 1}
	check := func(daily bool, want time.Time) {
		t.Helper()
		_, err := day.manual(reviewStamp{})
		limit, ok := err.(*RefreshLimit)
		if !ok || limit.Daily != daily || limit.RetryAfter != want.Sub(day.local) {
			t.Fatalf("wanted limit daily=%t until %s, got %#v", daily, want, err)
		}
	}
	check(false, last.Add(10*time.Minute))
	day.local = last.Add(10 * time.Minute)
	if got, err := day.manual(reviewStamp{}); err != nil || got != "two" {
		t.Fatalf("at cooldown boundary: %s %v", got, err)
	}
	day.requested = 2
	reset := time.Date(2026, 3, 30, 0, 0, 0, 0, zone)
	check(true, reset)
	day.local = last.Add(14 * time.Minute)
	check(true, reset)
	day.requested = 1
	last = reset.Add(-4 * time.Minute)
	day.local = last.Add(time.Minute)
	check(false, reset)
}

func TestADailyLimitLastsUntilTheNextDayWhenMidnightIsSkipped(t *testing.T) {
	t.Parallel()
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	day := reviewDay{local: time.Date(2026, 9, 5, 22, 0, 0, 0, zone)}
	_, err = day.manual(reviewStamp{})
	limit, ok := err.(*RefreshLimit)
	if !ok || !limit.Daily || limit.RetryAfter != 2*time.Hour {
		t.Fatalf("wanted a two hour wait until 6 September, got %#v", err)
	}
}

func TestHiddenReviewSharesTheRemainingHoursWithTheReader(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	last, manual := now.Add(-time.Hour), now.Add(-14*time.Minute)
	for _, onShift := range []bool{false, true} {
		for _, used := range []int{2, 5, reviewsPerDay} {
			day := reviewDay{local: now, last: &last, lastRequest: &manual, onShift: onShift, used: used, triggers: dayTriggers("day"), manualHours: dayTriggers("day/manual"), extras: []string{"a", "b", "c"}, requested: 3, lastSucceeded: true}
			var hidden reviewStamp
			visible := reviewStamp{revision: ids.NewV7(), valid: true}
			if _, err := day.manual(visible); err == nil {
				t.Fatal("a visible review exceeded the manual limit")
			}
			key, err := day.manual(hidden)
			if used == reviewsPerDay {
				if err == nil || day.automatic(hidden) != "" {
					t.Fatal("recovery exceeded the daily budget")
				}
				continue
			}
			if err != nil || key != day.manualHours[used] {
				t.Fatalf("next hour %d: %q, %v", used, key, err)
			}
			day.used++
			day.latest = key
			day.last = &now
			if !day.requestedRun(key) || day.requestedRun(day.manualHours[used-1]) || day.admits(day.triggers[used-1], hidden) {
				t.Fatalf("unexpected admission for hour %d on shift %t", used, onShift)
			}
			if _, err := day.manual(hidden); err == nil {
				t.Fatal("spent a second hour immediately")
			}
		}
	}
}

func TestChangedAccessDropsPriorLeadAdviceBeforeReview(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	var prior publication
	prior.Reader, prior.Day = "rep", now.Format(time.DateOnly)
	prior.UsedTools, prior.LeadSources = true, true
	prior.Reads = []homereview.ReadProof{{Ref: "r1", Kind: "activity", Digest: "original"}}
	prior.LeadEvidence = map[string]string{"lead:1": "old"}
	body, err := json.Marshal(prior)
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range []bool{false, true} {
		stamp := reviewStamp{}
		if changed {
			stamp.access[0] = 1
		}
		in := homereview.Input{Reader: "rep", Day: prior.Day}
		if err := bindReview(&in, stamp, now, body); err != nil {
			t.Fatal(err)
		}
		if (in.Prior == nil) != changed {
			t.Fatalf("changed=%t prior=%+v", changed, in.Prior)
		}
	}
}

func TestHiddenHomeCanRecoverAfterTheLastWorkingHourSlot(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 4, 6, 15, 0, 0, 0, time.UTC)
	last := now.Add(-20 * time.Minute)
	day := reviewDay{local: now, last: &last, onShift: true, lastSucceeded: true, used: reviewsPerDay}
	day.keys("Monday")
	hidden := reviewStamp{revision: ids.NewV7()}
	hidden.access[0] = 1
	if got := day.automatic(hidden); got != day.recovery[0] {
		t.Fatalf("no recovery after final slot: %q", got)
	}
	hidden.proof.Access = hidden.access
	hidden.proof.Advice = true
	if day.automatic(hidden) != "" {
		t.Fatal("spent a recovery on readable advice")
	}
}

func TestHistoricalLeadNotesAreReviewedOnceWithoutCreatingWork(t *testing.T) {
	now := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	reader, note := ids.NewV7(), ids.NewV7()
	old := now.AddDate(-1, 0, 0)
	lead := contacts.HomeLead{ID: ids.NewV7(), OwnerID: &reader, Source: "import", Name: "Casey", AssessmentStatus: "review", ActivityIDs: []ids.UUID{note}, LastActivityAt: &old}
	dormant := contacts.HomeLead{ID: ids.NewV7(), OwnerID: &reader, Source: "import", AssessmentStatus: "dormant"}
	in := homereview.Input{Reader: reader.String(), Day: now.Format(time.DateOnly), Revision: "review", Subjects: &model.Subjects{}}
	includeLeads(&in, []contacts.HomeLead{dormant, lead}, reader, now, time.UTC)
	if len(in.Facts) != 1 || !in.Facts[0].HistoryOnly || in.Facts[0].Obligation || in.Facts[0].Record != lead.ID.String() {
		t.Fatalf("historical evidence: %+v", in.Facts)
	}
	a := commonapi.Activity{Id: openapi_types.UUID(note), OccurredAt: old, Kind: "note", Body: new("Alex met Casey at the conference. They agreed to stay in touch.")}
	addLeadEntries(&in.Facts[0], lead, map[ids.UUID]commonapi.Activity{note: a}, now, nil)
	review, err := homereview.Prepare(in, now)
	if err != nil || !strings.Contains(review.Evidence, "stay in touch") {
		t.Fatalf("missing note: %v", err)
	}
	result, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","lead_intent":"prospect","lead_engagement":"colleague","what_happened":"Alex met Casey last October.","why":"They agreed to stay in touch.","next_step":"Ask Alex about further contact."}]}`))
	if err != nil || len(result.Decisions) != 1 {
		t.Fatalf("review: %+v %v", result, err)
	}
	in.Prior = &result
	next := now.AddDate(0, 0, 1)
	in.Day = next.Format(time.DateOnly)
	lead.Score, lead.ScoreReason = 10, new("department_lead_title")
	lead.Version++
	in.Facts = nil
	in.Subjects = &model.Subjects{}
	includeLeads(&in, []contacts.HomeLead{dormant, lead}, reader, next, time.UTC)
	if len(in.Facts) != 1 {
		t.Fatalf("rescoring added unrelated leads to the review: %+v", in.Facts)
	}
	addLeadEntries(&in.Facts[0], lead, map[ids.UUID]commonapi.Activity{note: a}, next, nil)
	cached, err := homereview.Prepare(in, next)
	if err != nil || cached.NeedsModel() {
		t.Fatalf("unchanged history was not reused: %v", err)
	}
	saved, err := cached.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || len(saved.Decisions) != 1 || saved.Decisions[0].Engagement != "colleague" || saved.Decisions[0].LeadReason() != "Alex met Casey last October. They agreed to stay in touch. Ask Alex about further contact." || saved.First != "" {
		t.Fatalf("cached advice: %+v %v", saved, err)
	}
	in.Facts[0].Entries[0].Text = "Casey wants a quote."
	changed, err := homereview.Prepare(in, next)
	if err != nil || !changed.NeedsModel() {
		t.Fatalf("change missed: %v", err)
	}
}

func TestRollingWindowReservesSupersededRetry(t *testing.T) {
	now := time.Date(2026, time.January, 10, 12, 0, 0, 0, time.UTC)
	later := now.Add(time.Minute)
	window := reviewWindow{limit: later, retryAt: now}
	trigger, err := window.allowedTrigger(now, "manual", "retry", true)
	limit, ok := err.(*RefreshLimit)
	if trigger != "" || !ok || limit.RetryAfter != time.Minute {
		t.Fatalf("manual refresh got %q, %v, want a one-minute wait", trigger, err)
	}
	for _, tc := range []struct {
		at         time.Time
		slot, want string
	}{
		{now.Add(-time.Second), "regular", ""},
		{now, "regular", "retry"},
		{later, "regular", "regular"},
		{later, "", "retry"},
	} {
		got, err := window.allowedTrigger(tc.at, tc.slot, "retry", false)
		if err != nil || got != tc.want {
			t.Errorf("at %v with %q got %q, %v, want %q", tc.at, tc.slot, got, err, tc.want)
		}
	}
}
