// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"slices"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// standingNow is a Wednesday at 09:40 in the seller's zone.
var standingNow = time.Date(2026, 8, 26, 9, 40, 0, 0, time.UTC)

var nineToFiveHours = sellerHours{StartMinute: 9 * 60, EndMinute: 17 * 60, Days: []int{1, 2, 3, 4, 5}, Loc: time.UTC}

func standingFacts() facts {
	return facts{deal: openDeal(), now: standingNow, loc: time.UTC}
}

func requestTask(request crmcontracts.Activity, due time.Time) activities.OpenTask {
	at := due
	source := ids.UUID(request.Id)
	return activities.OpenTask{
		ID: ids.NewV7(), Subject: "Call back", DueAt: &at, DueHasTime: true,
		SourceSystem: activities.EmailRequestTaskSource, SourceActivityID: &source,
	}
}

func readinessFrom(activity ids.UUID, kind string, at time.Time) signals.Readiness {
	return signals.Readiness{SignalID: ids.NewV7(), ActivityID: activity, Kind: kind, At: at}
}

// standingOfFacts runs one deal through the same choice CurrentStandings makes.
func standingOfFacts(t *testing.T, f facts, x standingExtras) Standing {
	t.Helper()
	if x.hours.Loc == nil {
		x.hours = nineToFiveHours
	}
	id := ids.UUID(f.deal.Id)
	standings := map[ids.UUID]Standing{}
	err := chooseMoves(map[ids.UUID]facts{id: f}, map[ids.UUID]standingExtras{id: x}, true, map[ids.UUID]crmcontracts.DealStatusCardMove{}, standings)
	if err != nil {
		t.Fatalf("choose the move: %v", err)
	}
	return standings[id]
}

func TestARequestWithoutADateIsActNowForToday(t *testing.T) {
	f := standingFacts()
	request := inboundMail(standingNow.Add(-time.Hour))
	got := standingOfFacts(t, f, standingExtras{requests: []crmcontracts.Activity{request}})
	if got.State != StateActNow || got.Owner != OwnerBuyer || got.Source != (Source{Kind: SourceRequest, ActivityID: ids.UUID(request.Id)}) {
		t.Fatalf("an undated request = %+v, want Act now, the buyer's, citing the mail", got)
	}
	if got.DueAt == nil || !got.DueAt.Before(dayEnd(standingNow, time.UTC)) || got.DueHasTime {
		t.Fatalf("an undated request is due at %v (timed %v), want the end of today", got.DueAt, got.DueHasTime)
	}
}

func TestARequestDatedForALaterDayIsScheduledAndActNowOnItsDay(t *testing.T) {
	request := inboundMail(standingNow.Add(-time.Hour))
	monday := time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC)
	x := standingExtras{requests: []crmcontracts.Activity{request}, tasks: []activities.OpenTask{requestTask(request, monday)}}
	got := standingOfFacts(t, standingFacts(), x)
	if got.State != StateScheduled || got.DueAt == nil || !got.DueAt.Equal(monday) || got.Owner != OwnerBuyer {
		t.Fatalf("a request for next week = %+v, want Scheduled for %v", got, monday)
	}
	onTheDay := standingFacts()
	onTheDay.now = monday.Add(-time.Hour)
	if got := standingOfFacts(t, onTheDay, x); got.State != StateActNow {
		t.Fatalf("a request on its own day = %s, want Act now", got.State)
	}
}

func TestATimedRequestIsDueAtItsTimeAndLateAfterIt(t *testing.T) {
	request := inboundMail(standingNow.Add(-time.Hour))
	eleven := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)
	x := standingExtras{requests: []crmcontracts.Activity{request}, tasks: []activities.OpenTask{requestTask(request, eleven)}}
	got := standingOfFacts(t, standingFacts(), x)
	if got.State != StateActNow || got.DueAt == nil || !got.DueAt.Equal(eleven) || !got.DueHasTime {
		t.Fatalf("a request before 11:00 = %+v, want Act now due at 11:00", got)
	}
}

func TestTwoOpenRequestsStayInActNowAndShowTheEarlierOneWithACount(t *testing.T) {
	first, second := inboundMail(standingNow.Add(-3*time.Hour)), inboundMail(standingNow.Add(-time.Hour))
	noon := time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC)
	x := standingExtras{
		requests: []crmcontracts.Activity{second, first},
		tasks:    []activities.OpenTask{requestTask(second, noon)},
	}
	got := standingOfFacts(t, standingFacts(), x)
	if got.State != StateActNow || got.MoreRequests != 1 {
		t.Fatalf("two open requests = %+v, want Act now with one more", got)
	}
	if got.Source.ActivityID != ids.UUID(second.Id) {
		t.Fatalf("the row cites %v, want the request due first, the one dated for noon", got.Source.ActivityID)
	}
	x.tasks = nil
	got = standingOfFacts(t, standingFacts(), x)
	if got.Source.ActivityID != ids.UUID(first.Id) || got.MoreRequests != 1 {
		t.Fatalf("two undated requests cite %v with %d more, want the older mail and one more", got.Source.ActivityID, got.MoreRequests)
	}
}

func TestAnOverdueSellerPromiseIsActNowAndSortsByItsOriginalDueTime(t *testing.T) {
	late := time.Date(2026, 8, 20, 8, 0, 0, 0, time.UTC)
	later := time.Date(2026, 8, 24, 8, 0, 0, 0, time.UTC)
	x := standingExtras{tasks: []activities.OpenTask{
		{ID: ids.NewV7(), Subject: "Send contract", DueAt: &later, DueHasTime: true},
		{ID: ids.NewV7(), Subject: "Send offer", DueAt: &late, DueHasTime: true},
	}}
	got := standingOfFacts(t, standingFacts(), x)
	if got.State != StateActNow || got.Owner != OwnerSeller || !got.DueAt.Equal(late) {
		t.Fatalf("overdue promises = %+v, want Act now by the first due time", got)
	}
}

func TestAMeetingOnALaterDayIsScheduledAndOnItsDayActNow(t *testing.T) {
	f := standingFacts()
	next := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	f.nextMeeting = booked(next)
	if got := standingOfFacts(t, f, standingExtras{}); got.State != StateScheduled || got.Owner != OwnerSeller || got.Source.Kind != SourceMeeting {
		t.Fatalf("a meeting next week = %+v, want Scheduled", got)
	}
	f.nextMeeting = booked(standingNow.Add(4 * time.Hour))
	if got := standingOfFacts(t, f, standingExtras{}); got.State != StateActNow {
		t.Fatalf("a meeting this afternoon = %s, want Act now", got.State)
	}
}

func TestAMeetingHeldAndNotFollowedUpIsActNow(t *testing.T) {
	f := standingFacts()
	f.followUps = []activities.AwaitingReply{{ActivityID: ids.NewV7(), SentAt: standingNow.Add(-20 * time.Hour), Recipients: []ids.UUID{ids.NewV7()}}}
	got := standingOfFacts(t, f, standingExtras{})
	if got.State != StateActNow || got.Source.Kind != SourceFollowUp {
		t.Fatalf("a held meeting with no follow-up = %+v, want Act now", got)
	}
}

func TestTwoSeparatePiecesOfReadinessMakeASuggestion(t *testing.T) {
	callAt, mailAt := standingNow.Add(-72*time.Hour), standingNow.Add(-48*time.Hour)
	call, mail := ids.NewV7(), ids.NewV7()
	both := []signals.Readiness{
		readinessFrom(mail, buyerreadiness.LegalCleared, mailAt),
		readinessFrom(call, buyerreadiness.BudgetConfirmed, callAt),
	}
	got := standingOfFacts(t, standingFacts(), standingExtras{readiness: both})
	if got.State != StateSuggested || got.Owner != OwnerMargince || got.Source.Kind != SourceReadiness || len(got.Readiness) != 2 {
		t.Fatalf("budget and legal = %+v, want Suggested by Margince", got)
	}
	if got.DueAt == nil || !got.DueHasTime || got.DueAt.Before(standingNow) {
		t.Fatalf("the suggestion carries the time %v, want a time of day from now on", got.DueAt)
	}
	if one := standingOfFacts(t, standingFacts(), standingExtras{readiness: both[:1]}); one.State != StateWaiting {
		t.Fatalf("one readiness signal = %s, want Waiting", one.State)
	}
}

func TestTwoSentencesOfOneMailAreOnePieceOfReadiness(t *testing.T) {
	mail := ids.NewV7()
	x := standingExtras{readiness: []signals.Readiness{
		readinessFrom(mail, buyerreadiness.BudgetConfirmed, standingNow.Add(-time.Hour)),
		readinessFrom(mail, buyerreadiness.StartDateAsked, standingNow.Add(-time.Hour)),
	}}
	if got := standingOfFacts(t, standingFacts(), x); got.State == StateSuggested || len(got.Readiness) != 1 {
		t.Fatalf("two sentences of one mail = %s with %d pieces, want not Suggested and one piece", got.State, len(got.Readiness))
	}
}

func TestAnOpenRequestMakesActNowAndKeepsTheSuggestionInTheDetail(t *testing.T) {
	request := inboundMail(standingNow.Add(-time.Hour))
	x := standingExtras{
		requests: []crmcontracts.Activity{request},
		readiness: []signals.Readiness{
			readinessFrom(ids.NewV7(), buyerreadiness.BudgetConfirmed, standingNow.Add(-72*time.Hour)),
			readinessFrom(ids.NewV7(), buyerreadiness.LegalCleared, standingNow.Add(-48*time.Hour)),
		},
	}
	got := standingOfFacts(t, standingFacts(), x)
	if got.State != StateActNow || len(got.Readiness) != 2 {
		t.Fatalf("a question and two readiness pieces = %s with %d pieces, want Act now carrying both", got.State, len(got.Readiness))
	}
}

func TestASuggestionLapsesOnceTheSellerHasBeenInTouchSince(t *testing.T) {
	f := standingFacts()
	sent := crmcontracts.ActivityDirectionOutbound
	reply := act(crmcontracts.ActivityKindEmail, standingNow.Add(-time.Hour))
	reply.Direction = &sent
	f.lastExchange = &reply
	x := standingExtras{readiness: []signals.Readiness{
		readinessFrom(ids.NewV7(), buyerreadiness.BudgetConfirmed, standingNow.Add(-72*time.Hour)),
		readinessFrom(ids.NewV7(), buyerreadiness.LegalCleared, standingNow.Add(-48*time.Hour)),
	}}
	if got := standingOfFacts(t, f, x); got.State == StateSuggested {
		t.Fatal("a suggestion stood after the seller had written since")
	}
}

func TestAReviewRequestWithNoOpenRequestIsReview(t *testing.T) {
	f := standingFacts()
	f.requests = []crmcontracts.Activity{inboundMail(standingNow.Add(-2 * time.Hour))}
	got := standingOfFacts(t, f, standingExtras{})
	if got.State != StateReview || got.Source.Kind != SourceReview || got.EventAt == nil {
		t.Fatalf("a request awaiting review = %+v, want Review", got)
	}
}

func TestADealWithNothingDatedIsWaitingAndCitesTheLastExchange(t *testing.T) {
	f := standingFacts()
	last := inboundMail(standingNow.Add(-24 * time.Hour))
	f.lastExchange = &last
	got := standingOfFacts(t, f, standingExtras{})
	if got.State != StateWaiting || got.Owner != OwnerBuyer || got.Source.ActivityID != ids.UUID(last.Id) {
		t.Fatalf("a quiet deal = %+v, want Waiting on the buyer, citing the last exchange", got)
	}
	closed := standingFacts()
	closed.deal.Status = crmcontracts.DealStatusLost
	if got := standingOfFacts(t, closed, standingExtras{}); got.State != StateWaiting {
		t.Fatalf("a closed deal = %s, want Waiting", got.State)
	}
}

func TestStandingsListActNowByDueTimeThenSuggestedReviewScheduledWaiting(t *testing.T) {
	at := func(h int) *time.Time { v := time.Date(2026, 8, 26, h, 0, 0, 0, time.UTC); return &v }
	list := []Standing{
		{DealID: ids.NewV7(), State: StateWaiting},
		{DealID: ids.NewV7(), State: StateScheduled, DueAt: at(15)},
		{DealID: ids.NewV7(), State: StateReview, EventAt: at(8)},
		{DealID: ids.NewV7(), State: StateReview, EventAt: at(9)},
		{DealID: ids.NewV7(), State: StateSuggested, EventAt: at(7)},
		{DealID: ids.NewV7(), State: StateActNow, DueAt: at(16)},
		{DealID: ids.NewV7(), State: StateActNow, DueAt: at(11)},
	}
	want := []State{StateActNow, StateActNow, StateSuggested, StateReview, StateReview, StateScheduled, StateWaiting}
	slices.SortStableFunc(list, Compare)
	for i, state := range want {
		if list[i].State != state {
			t.Fatalf("position %d is %s, want %s", i, list[i].State, state)
		}
	}
	if !list[0].DueAt.Before(*list[1].DueAt) || !list[3].EventAt.After(*list[4].EventAt) {
		t.Fatal("Act now is not soonest first, or Review is not newest first")
	}
}

func TestASuggestedCallFallsInsideTheSellersWorkingHours(t *testing.T) {
	friday := time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct{ now, want time.Time }{
		"inside the hours, on the next quarter": {standingNow, time.Date(2026, 8, 26, 9, 45, 0, 0, time.UTC)},
		"before the hours":                      {time.Date(2026, 8, 26, 6, 10, 0, 0, time.UTC), time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)},
		"after the hours":                       {friday.Add(18 * time.Hour), time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC)},
		"on a Sunday":                           {time.Date(2026, 8, 30, 11, 0, 0, 0, time.UTC), time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC)},
	} {
		if got := nextWorkingMoment(c.now, nineToFiveHours); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestTheMoveActsOnTheSameObligationAsTheSource(t *testing.T) {
	f := standingFacts()
	f.nextMeeting = booked(standingNow.Add(24 * time.Hour))
	request := inboundMail(standingNow.Add(-time.Hour))
	f.currentRequests = []crmcontracts.Activity{request}
	due := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)
	x := standingExtras{requests: []crmcontracts.Activity{request}, tasks: []activities.OpenTask{requestTask(request, due)}}
	got := standingOfFacts(t, f, x)
	if got.State != StateActNow || got.Source.Kind != SourceRequest {
		t.Fatalf("a request due today with a meeting tomorrow = %+v, want Act now on the request", got)
	}
	named, ok := NamedActivity(got.Move)
	if !ok || named != ids.UUID(request.Id) {
		t.Fatalf("the move names %v (%s), want the request %v it cites", named, got.Move.Action, request.Id)
	}
	meetingOnly := standingOfFacts(t, f, standingExtras{})
	if meetingOnly.Source.Kind != SourceMeeting || meetingOnly.Move.Action != ActionOpenMeetingBrief {
		t.Fatalf("with only the meeting the row is %+v, want the meeting and its brief", meetingOnly)
	}
}

func TestACutReadStillShowsTheEarliestRequestAndSaysItIsAFloor(t *testing.T) {
	var newest []crmcontracts.Activity
	for i := range 8 {
		newest = append(newest, inboundMail(standingNow.Add(-time.Duration(i+1)*time.Hour)))
	}
	oldest := inboundMail(standingNow.Add(-48 * time.Hour))
	early := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	x := standingExtras{requests: newest, tasks: []activities.OpenTask{requestTask(oldest, early)}, cut: true}
	got := standingOfFacts(t, standingFacts(), x)
	if got.Source.ActivityID != ids.UUID(oldest.Id) || !got.DueAt.Equal(early) {
		t.Fatalf("the row cites %v due %v, want the oldest request due first", got.Source.ActivityID, got.DueAt)
	}
	if got.MoreRequests < 8 || !got.MoreRequestsAtLeast {
		t.Fatalf("more requests = %d (floor %v), want at least 8 flagged as a floor", got.MoreRequests, got.MoreRequestsAtLeast)
	}
}

func TestARequestWhoseReminderIsAColleaguesIsNotOurs(t *testing.T) {
	request := inboundMail(standingNow.Add(-time.Hour))
	held := true
	request.EmailSummary = &crmcontracts.EmailSummary{RequestHasReminder: &held}
	got := standingOfFacts(t, standingFacts(), standingExtras{requests: []crmcontracts.Activity{request}})
	if got.State == StateActNow {
		t.Fatalf("a request with its reminder on a colleague = %+v, want it off this seat's list", got)
	}
}

func TestAClosedDealIsNeverSuggested(t *testing.T) {
	f := standingFacts()
	f.deal.Status = crmcontracts.DealStatusWon
	a, b := ids.NewV7(), ids.NewV7()
	x := standingExtras{readiness: []signals.Readiness{
		readinessFrom(a, buyerreadiness.BudgetConfirmed, standingNow.Add(-2*time.Hour)),
		readinessFrom(b, buyerreadiness.LegalCleared, standingNow.Add(-time.Hour)),
	}}
	if got := standingOfFacts(t, f, x); got.State == StateSuggested {
		t.Fatalf("a won deal with two pieces of readiness = %s, want no suggestion", got.State)
	}
}

func TestTwoRequestsForLaterDaysAreScheduledWithACount(t *testing.T) {
	first, second := inboundMail(standingNow.Add(-3*time.Hour)), inboundMail(standingNow.Add(-time.Hour))
	monday, tuesday := time.Date(2026, 8, 31, 9, 0, 0, 0, time.UTC), time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	x := standingExtras{
		requests: []crmcontracts.Activity{second, first},
		tasks:    []activities.OpenTask{requestTask(first, monday), requestTask(second, tuesday)},
	}
	got := standingOfFacts(t, standingFacts(), x)
	if got.State != StateScheduled || got.Source.ActivityID != ids.UUID(first.Id) || got.MoreRequests != 1 {
		t.Fatalf("two requests for later days = %+v, want Scheduled on the earlier one with one more", got)
	}
}

func TestAColleaguesRequestIsNotCountedAfterAFullRead(t *testing.T) {
	ours, theirs := inboundMail(standingNow.Add(-time.Hour)), inboundMail(standingNow.Add(-2*time.Hour))
	held := true
	theirs.EmailSummary = &crmcontracts.EmailSummary{RequestHasReminder: &held}
	got := standingOfFacts(t, standingFacts(), standingExtras{requests: []crmcontracts.Activity{ours, theirs}})
	if got.Source.ActivityID != ids.UUID(ours.Id) || got.MoreRequests != 0 {
		t.Fatalf("our request beside a colleague's = %+v, want ours cited and none more", got)
	}
}

func TestAReviewRowActsOnTheRequestItCites(t *testing.T) {
	f := standingFacts()
	request := inboundMail(standingNow.Add(-2 * time.Hour))
	f.requests = []crmcontracts.Activity{request}
	task := activities.OpenTask{ID: ids.NewV7(), Subject: "Send the deck"}
	f.openTasks = []activities.OpenTask{task}
	got := standingOfFacts(t, f, standingExtras{tasks: []activities.OpenTask{task}})
	if got.State != StateReview {
		t.Fatalf("a request awaiting review beside an undated task = %+v, want Review", got)
	}
	if named, ok := NamedActivity(got.Move); !ok || named != ids.UUID(request.Id) {
		t.Fatalf("the Review row's move names %v (%s), want the request %v it cites", named, got.Move.Action, request.Id)
	}
}

func TestACitedRequestBeyondTheReadGetsNoMoveForAnotherTask(t *testing.T) {
	var newest []crmcontracts.Activity
	for i := range 8 {
		newest = append(newest, inboundMail(standingNow.Add(-time.Duration(i+1)*time.Hour)))
	}
	oldest := inboundMail(standingNow.Add(-48 * time.Hour))
	early := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	f := standingFacts()
	f.requests = newest
	sellerTask := activities.OpenTask{ID: ids.NewV7(), Subject: "Send the deck"}
	f.openTasks = []activities.OpenTask{sellerTask}
	x := standingExtras{requests: newest, tasks: []activities.OpenTask{requestTask(oldest, early), sellerTask}, cut: true}
	got := standingOfFacts(t, f, x)
	if got.Source.ActivityID != ids.UUID(oldest.Id) {
		t.Fatalf("the row cites %v, want the oldest request due first", got.Source.ActivityID)
	}
	if named, ok := NamedActivity(got.Move); got.Move.Action != ActionNone && (!ok || named != ids.UUID(oldest.Id)) {
		t.Fatalf("the move names %v (%s), want none or the cited request %v", named, got.Move.Action, oldest.Id)
	}
}

func TestASuggestedCallStartsOnTheQuarterHourWhenTheHoursDoNot(t *testing.T) {
	hours := sellerHours{StartMinute: 8*60 + 35, EndMinute: 17 * 60, Days: []int{1, 2, 3, 4, 5}, Loc: time.UTC}
	friday := time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct{ now, want time.Time }{
		"before the hours": {time.Date(2026, 8, 26, 6, 10, 0, 0, time.UTC), time.Date(2026, 8, 26, 8, 45, 0, 0, time.UTC)},
		"after the hours":  {friday.Add(18 * time.Hour), time.Date(2026, 8, 31, 8, 45, 0, 0, time.UTC)},
	} {
		if got := nextWorkingMoment(c.now, hours); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := nextWorkingMoment(time.Date(2026, 8, 26, 6, 10, 0, 0, time.UTC), nineToFiveHours); got.Hour() != 9 || got.Minute() != 0 {
		t.Errorf("an aligned start moved to %v, want 09:00", got)
	}
}
