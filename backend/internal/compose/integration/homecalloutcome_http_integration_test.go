// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// POST /home/call-outcomes and its undo, over the real HTTP app.

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// outcomeClock is the clock a test moves.
type outcomeClock struct {
	t  testing.TB
	mu sync.Mutex
	at time.Time
}

func (c *outcomeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at.IsZero() {
		return clocktest.Now(c.t)
	}
	return c.at
}

func (c *outcomeClock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

// outcomeApp is one seller with one open deal, its contact and its one call task.
type outcomeApp struct {
	t       *testing.T
	e       *apptest.AppEnv
	clock   *outcomeClock
	deal    string
	task    string
	contact string
	company string
	stages  apptest.SeededStages
	keys    int
}

// utc is a moment in a test week dated from the test clock. Day 4 is the first
// Monday at least a week ahead, so day 6 is its Wednesday.
func (a *outcomeApp) utc(day, hour, minute int) time.Time {
	now := clocktest.Now(a.t).UTC()
	start := time.Date(now.Year(), now.Month(), now.Day()+7, 0, 0, 0, 0, time.UTC)
	for start.Weekday() != time.Monday {
		start = start.AddDate(0, 0, 1)
	}
	return start.AddDate(0, 0, day-4).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
}

// newOutcomeApp sets the seller's day to 08:00 to 17:00 on weekdays in UTC.
func newOutcomeApp(t *testing.T) *outcomeApp {
	t.Helper()
	clock := &outcomeClock{t: t}
	e := apptest.SetupAppWithOptions(t, compose.WithCallOutcomeClockForTest(clock.now))
	e.BootstrapWorkspace(t)
	if status := e.Call(t, "PUT", "/v1/me/timezone", AnyMap{"timezone": "UTC", "source": "chosen"}, nil, nil); status != http.StatusOK {
		t.Fatalf("PUT timezone = %d, want 200", status)
	}
	if status := e.Call(t, "PUT", "/v1/me/working-hours", AnyMap{"start_time": "08:00", "end_time": "17:00", "days": []int{1, 2, 3, 4, 5}}, nil, nil); status != http.StatusOK {
		t.Fatalf("PUT working hours = %d, want 200", status)
	}
	a := &outcomeApp{t: t, e: e, clock: clock, stages: apptest.DiscoverSeededPipeline(t, e)}
	a.company = createdRecord(t, e, "/v1/companies", AnyMap{"display_name": "Kessler Optics", "source": "manual"})
	a.contact = a.employedContact("Dana Buyer", a.company)
	a.deal = createdRecord(t, e, "/v1/deals", AnyMap{
		"name": "Kessler lenses", "pipeline_id": a.stages.PipelineID, "stage_id": a.stages.Open, "source": "manual", "company_id": a.company,
	})
	a.task = a.newTask(a.deal, "Call Dana")
	return a
}

// ownedLead makes a lead the signed-in seller owns.
func (a *outcomeApp) ownedLead(body AnyMap) string {
	a.t.Helper()
	var me identityapi.MeResponse
	if status := a.e.Call(a.t, "GET", "/v1/me", nil, nil, &me); status != http.StatusOK {
		a.t.Fatalf("GET /v1/me = %d, want 200", status)
	}
	body["owner_id"] = me.User.Id.String()
	return createdRecord(a.t, a.e, "/v1/leads", body)
}

// employedContact makes a contact who works at the company.
func (a *outcomeApp) employedContact(name, company string) string {
	a.t.Helper()
	contact := createdRecord(a.t, a.e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": name})
	if company == "" {
		return contact
	}
	body := AnyMap{"kind": "employment", "contact_id": contact, "company_id": company, "source": "manual"}
	if status := a.e.Call(a.t, "POST", "/v1/relationships", body, nil, nil); status != http.StatusCreated {
		a.t.Fatalf("POST employment = %d, want 201", status)
	}
	return contact
}

// newTask makes an open task on the deal, overdue by half an hour.
func (a *outcomeApp) newTask(deal, subject string) string {
	a.t.Helper()
	return createdRecord(a.t, a.e, "/v1/tasks", AnyMap{
		"subject": subject, "source": "manual", "due_at": clocktest.Now(a.t).Add(-30 * time.Minute).Format(time.RFC3339), "due_has_time": true,
		"links": []AnyMap{{"entity_type": "deal", "entity_id": deal}, {"entity_type": "contact", "entity_id": a.contact}},
	})
}

// outcome posts one outcome with a fresh key and answers the status and the body.
func (a *outcomeApp) outcome(body AnyMap) (int, briefapi.CallOutcomeResult) {
	a.t.Helper()
	a.keys++
	return a.outcomeKeyed(body, fmt.Sprintf("press-%d", a.keys))
}

func (a *outcomeApp) outcomeKeyed(body AnyMap, key string) (int, briefapi.CallOutcomeResult) {
	a.t.Helper()
	var raw json.RawMessage
	status := a.e.Call(a.t, "POST", "/v1/home/call-outcomes", body, map[string]string{"Idempotency-Key": key}, &raw)
	var out briefapi.CallOutcomeResult
	if status == http.StatusOK {
		if err := json.Unmarshal(raw, &out); err != nil {
			a.t.Fatalf("decoding the outcome: %v", err)
		}
	}
	return status, out
}

func (a *outcomeApp) mustOutcome(body AnyMap) briefapi.CallOutcomeResult {
	a.t.Helper()
	status, out := a.outcome(body)
	if status != http.StatusOK {
		a.t.Fatalf("POST /home/call-outcomes %v = %d, want 200", body["outcome"], status)
	}
	return out
}

func (a *outcomeApp) onDeal(outcome string, more AnyMap) AnyMap {
	body := AnyMap{"item": AnyMap{"kind": "deal", "id": a.deal}, "task_id": a.task, "outcome": outcome}
	maps.Copy(body, more)
	return body
}

// activitiesOf lists the live activities of a kind on the deal.
func (a *outcomeApp) activitiesOf(kind string) []commonapi.Activity {
	a.t.Helper()
	var page struct {
		Data []commonapi.Activity `json:"data"`
	}
	path := "/v1/activities?kind=" + kind + "&entity_type=deal&entity_id=" + a.deal
	if status := a.e.Call(a.t, "GET", path, nil, nil, &page); status != http.StatusOK {
		a.t.Fatalf("GET %s = %d, want 200", path, status)
	}
	return page.Data
}

func (a *outcomeApp) taskNow() commonapi.Activity {
	a.t.Helper()
	var task commonapi.Activity
	if status := a.e.Call(a.t, "GET", "/v1/activities/"+a.task, nil, nil, &task); status != http.StatusOK {
		a.t.Fatalf("GET task = %d, want 200", status)
	}
	return task
}

func (a *outcomeApp) undo(receipt *briefapi.CallOutcomeReceipt) briefapi.CallOutcomeResult {
	a.t.Helper()
	if receipt == nil {
		a.t.Fatal("the outcome answered no receipt")
	}
	status, out := a.undoAs(a.e, receipt.CallId.String())
	if status != http.StatusOK {
		a.t.Fatalf("POST undo = %d, want 200", status)
	}
	return out
}

// undoAs posts an undo of the call as the signed-in seller of env, with a fresh key.
func (a *outcomeApp) undoAs(env *apptest.AppEnv, callID string) (int, briefapi.CallOutcomeResult) {
	a.t.Helper()
	a.keys++
	return a.undoKeyed(env, callID, fmt.Sprintf("undo-%d", a.keys))
}

func (a *outcomeApp) undoKeyed(env *apptest.AppEnv, callID, key string) (int, briefapi.CallOutcomeResult) {
	a.t.Helper()
	var raw json.RawMessage
	status := env.Call(a.t, "POST", "/v1/home/call-outcomes/undo", AnyMap{"call_id": callID}, map[string]string{"Idempotency-Key": key}, &raw)
	var out briefapi.CallOutcomeResult
	if status == http.StatusOK {
		if err := json.Unmarshal(raw, &out); err != nil {
			a.t.Fatalf("decoding the undo: %v", err)
		}
	}
	return status, out
}

func atInstant(got *time.Time, want time.Time) bool {
	return got != nil && got.Equal(want)
}

func TestACallThatReachedNobodyInsideTheBuyersWindowIsRetriedTwentyMinutesBeforeItEnds(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 10, 12))
	out := a.mustOutcome(a.onDeal("no_answer", AnyMap{"buyer_window_ends_at": a.utc(6, 11, 0).Format(time.RFC3339)}))
	if !atInstant(out.NextAttemptAt, a.utc(6, 10, 40)) || out.WindowCannotBeMet {
		t.Fatalf("next attempt %v (window missed %v), want 10:40", out.NextAttemptAt, out.WindowCannotBeMet)
	}
	if due := a.taskNow().DueAt; !atInstant(due, a.utc(6, 10, 40)) {
		t.Errorf("the task is due %v, want the next attempt 10:40", due)
	}
}

func TestACallThatReachedNobodyTooCloseToTheWindowsEndSaysTheWindowCannotBeMet(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 10, 50))
	out := a.mustOutcome(a.onDeal("voicemail", AnyMap{"buyer_window_ends_at": a.utc(6, 11, 0).Format(time.RFC3339)}))
	if !out.WindowCannotBeMet {
		t.Fatal("a window that ends in ten minutes was reported as met")
	}
	if out.NextAttemptAt == nil || !out.NextAttemptAt.After(a.utc(6, 11, 0)) {
		t.Errorf("the next attempt %v is not the ordinary time after the window", out.NextAttemptAt)
	}
}

func TestTheSecondAttemptAfterAFridayAfternoonCallFallsOnMondayInWorkingHours(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(8, 16, 0))
	out := a.mustOutcome(a.onDeal("no_answer", nil))
	if !atInstant(out.NextAttemptAt, a.utc(11, 11, 0)) {
		t.Fatalf("second attempt %v, want Monday 11:00: one working hour on Friday and three on Monday from 08:00", out.NextAttemptAt)
	}
}

func TestThreeUnreachedCallsCountOnOneTaskAndTheThirdProposesAnEmail(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	first := a.mustOutcome(a.onDeal("no_answer", nil))
	a.clock.set(a.utc(6, 13, 30))
	second := a.mustOutcome(a.onDeal("voicemail", nil))
	a.clock.set(a.utc(7, 8, 30))
	third := a.mustOutcome(a.onDeal("no_answer", nil))

	if first.Attempts != 1 || second.Attempts != 2 || third.Attempts != 3 {
		t.Fatalf("attempts %d, %d, %d, want 1, 2, 3", first.Attempts, second.Attempts, third.Attempts)
	}
	if !atInstant(first.NextAttemptAt, a.utc(6, 13, 0)) {
		t.Errorf("second attempt %v, want four working hours after 09:00", first.NextAttemptAt)
	}
	if !atInstant(second.NextAttemptAt, a.utc(7, 8, 0)) {
		t.Errorf("third attempt %v, want the start of the next working day", second.NextAttemptAt)
	}
	if first.ProposeEmail || second.ProposeEmail || !third.ProposeEmail {
		t.Errorf("email proposed %v, %v, %v, want only on the third", first.ProposeEmail, second.ProposeEmail, third.ProposeEmail)
	}
	if calls := a.activitiesOf("call"); len(calls) != 3 {
		t.Errorf("%d calls on the deal, want one per outcome", len(calls))
	}
}

func TestAMeetingBookedForTodayKeepsTheDealInActNowAndOneForALaterDayMakesItScheduled(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	today := a.mustOutcome(a.onDeal("meeting_booked", AnyMap{"at": clocktest.Now(a.t).Format(time.RFC3339), "at_has_time": false}))
	if today.Deal == nil || today.Deal.State != commonapi.HomeDealRowStateActNow {
		t.Fatalf("a meeting today leaves the deal %+v, want act_now", today.Deal)
	}
	later := a.mustOutcome(a.onDeal("meeting_booked", AnyMap{"at": clocktest.Now(a.t).AddDate(0, 0, 3).Format(time.RFC3339), "at_has_time": false}))
	if later.Deal == nil || later.Deal.State != commonapi.HomeDealRowStateScheduled {
		t.Fatalf("a meeting in three days leaves the deal %+v, want scheduled", later.Deal)
	}
}

func TestACallbackTodayStaysInActNowAndACallbackInThreeDaysIsScheduled(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	today := a.mustOutcome(a.onDeal("call_back_later", AnyMap{"at": clocktest.Now(a.t).Format(time.RFC3339), "at_has_time": false}))
	if today.Deal == nil || today.Deal.State != commonapi.HomeDealRowStateActNow {
		t.Fatalf("a callback today leaves the deal %+v, want act_now", today.Deal)
	}
	later := a.mustOutcome(a.onDeal("call_back_later", AnyMap{"at": clocktest.Now(a.t).AddDate(0, 0, 3).Format(time.RFC3339), "at_has_time": false}))
	if later.Deal == nil || later.Deal.State != commonapi.HomeDealRowStateScheduled {
		t.Fatalf("a callback in three days leaves the deal %+v, want scheduled", later.Deal)
	}
}

func TestAFollowUpUpdatesTheExistingTaskAndCreatesNone(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	when := clocktest.Now(a.t).Add(2 * time.Hour)
	out := a.mustOutcome(a.onDeal("follow_up_set", AnyMap{"text": "Send the signing copy", "at": when.Format(time.RFC3339), "at_has_time": true}))

	tasks := a.activitiesOf("task")
	if len(tasks) != 1 {
		t.Fatalf("%d tasks on the deal, want the one that existed", len(tasks))
	}
	task := a.taskNow()
	if task.Subject == nil || *task.Subject != "Send the signing copy" || task.DueAt == nil || task.DueAt.Truncate(time.Second).UTC() != when.Truncate(time.Second) {
		t.Fatalf("the task reads %v due %v, want the promise and its time", task.Subject, task.DueAt)
	}
	if task.DueHasTime == nil || !*task.DueHasTime {
		t.Error("the promised time of day was stored as a day")
	}
	if out.Deal == nil {
		t.Fatal("the answer holds no deal row")
	}
}

func TestAFollowUpOnARowWithoutATaskMakesTheOneTask(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.e.Call(t, "DELETE", "/v1/activities/"+a.task, nil, nil, nil)
	body := a.onDeal("follow_up_set", AnyMap{"text": "Send the signing copy", "at": clocktest.Now(a.t).Add(time.Hour).Format(time.RFC3339), "at_has_time": true})
	delete(body, "task_id")
	a.mustOutcome(body)
	tasks := a.activitiesOf("task")
	if len(tasks) != 1 || tasks[0].Id.String() == a.task {
		t.Errorf("%d tasks on the deal after the outcome, want the one it made and not the archived fixture", len(tasks))
	}
}

func TestATimeThatIsNoDayAndTimeIsRefusedAndNothingIsLogged(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	cases := map[string]AnyMap{
		"no time at all":         a.onDeal("call_back_later", nil),
		"a time already past":    a.onDeal("call_back_later", AnyMap{"at": clocktest.Now(a.t).Add(-2 * time.Hour).Format(time.RFC3339), "at_has_time": true}),
		"a day already past":     a.onDeal("meeting_booked", AnyMap{"at": clocktest.Now(a.t).AddDate(0, 0, -2).Format(time.RFC3339), "at_has_time": false}),
		"a promise with no time": a.onDeal("follow_up_set", AnyMap{"text": "Send the signing copy"}),
		"a promise with no text": a.onDeal("follow_up_set", AnyMap{"at": clocktest.Now(a.t).Add(time.Hour).Format(time.RFC3339), "at_has_time": true}),
	}
	for name, body := range cases {
		if status, _ := a.outcome(body); status != http.StatusUnprocessableEntity {
			t.Errorf("%s answered %d, want 422", name, status)
		}
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Errorf("%d calls were logged by refused outcomes", len(calls))
	}
}

func TestNotInterestedOnADealProposesTheCloseAndClosesNothingUntilConfirmed(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	proposed := a.mustOutcome(a.onDeal("not_interested", AnyMap{"text": "Bought elsewhere"}))
	if proposed.Status != briefapi.CallOutcomeResultStatusConfirmationNeeded || proposed.CloseProposal == nil || proposed.CloseProposal.Reason != "Bought elsewhere" {
		t.Fatalf("answer %+v, want a close proposal with the reason", proposed)
	}
	var deal commonapi.Deal
	a.e.Call(t, "GET", "/v1/deals/"+a.deal, nil, nil, &deal)
	if deal.Status != commonapi.DealStatusOpen {
		t.Fatalf("the deal is %s after an unconfirmed proposal", deal.Status)
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Fatalf("%d calls logged by a proposal", len(calls))
	}

	closed := a.mustOutcome(a.onDeal("not_interested", AnyMap{"text": "Bought elsewhere", "confirmed": true}))
	if closed.Status != briefapi.CallOutcomeResultStatusRecorded || closed.Deal != nil {
		t.Fatalf("answer %+v, want a recorded close with no open row", closed)
	}
	a.e.Call(t, "GET", "/v1/deals/"+a.deal, nil, nil, &deal)
	if deal.Status != commonapi.DealStatusLost || deal.LostReason == nil || *deal.LostReason != "Bought elsewhere" {
		t.Fatalf("the deal is %s with reason %v, want lost with the reason", deal.Status, deal.LostReason)
	}
	if task := a.taskNow(); task.IsDone == nil || !*task.IsDone {
		t.Error("the task of a closed deal is still open")
	}
}

func TestNotInterestedOnALeadClosesItAtOnce(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	out := a.mustOutcome(AnyMap{"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "not_interested", "text": "No budget", "reason_id": a.noInterestReasonID()})
	if out.Lead == nil || out.Lead.Status != commonapi.LeadStatusDisqualified {
		t.Fatalf("the lead is %+v, want disqualified", out.Lead)
	}
}

func TestTheSameKeyTwiceLogsOneCallAndADifferentKeyLogsAnother(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	body := a.onDeal("no_answer", nil)
	first, firstOut := a.outcomeKeyed(body, "one-press")
	second, secondOut := a.outcomeKeyed(body, "one-press")
	if first != http.StatusOK || second != http.StatusOK {
		t.Fatalf("statuses %d and %d, want 200 and 200", first, second)
	}
	if firstOut.Receipt == nil || secondOut.Receipt == nil || firstOut.Receipt.CallId != secondOut.Receipt.CallId {
		t.Fatalf("the retry answered another call: %+v and %+v", firstOut.Receipt, secondOut.Receipt)
	}
	if calls := a.activitiesOf("call"); len(calls) != 1 {
		t.Fatalf("%d calls after the same key twice, want 1", len(calls))
	}
	if status, _ := a.outcomeKeyed(a.onDeal("voicemail", nil), "one-press"); status != http.StatusConflict {
		t.Errorf("the same key with another body answered %d, want 409", status)
	}
	a.mustOutcome(body)
	if calls := a.activitiesOf("call"); len(calls) != 2 {
		t.Errorf("%d calls after a second press with a new key, want 2", len(calls))
	}
}

func TestAWrongContactMovesTheTaskToTheRightContactAndUndoPutsTheOldOneBack(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	right := a.employedContact("Rita Right", a.company)
	out := a.mustOutcome(a.onDeal("wrong_contact", AnyMap{"contact_id": right}))
	if got := contactLinkOf(a.taskNow()); got != right {
		t.Fatalf("the task names contact %s, want the right one %s", got, right)
	}
	a.undo(out.Receipt)
	if got := contactLinkOf(a.taskNow()); got != a.contact {
		t.Fatalf("after undo the task names contact %s, want the former %s", got, a.contact)
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Errorf("%d calls remain after undo", len(calls))
	}
}

func contactLinkOf(task commonapi.Activity) string {
	if task.Links == nil {
		return ""
	}
	for _, link := range *task.Links {
		if link.EntityType == commonapi.ActivityLinkEntityTypeContact {
			return link.EntityId.String()
		}
	}
	return ""
}

func TestUndoRemovesTheCallAndRestoresTheTaskTime(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	before := a.taskNow().DueAt
	a.clock.set(a.utc(6, 9, 0))
	out := a.mustOutcome(a.onDeal("no_answer", nil))
	if due := a.taskNow().DueAt; SameInstant(due, before) {
		t.Fatal("the outcome did not move the task")
	}
	undone := a.undo(out.Receipt)
	if undone.Status != briefapi.CallOutcomeResultStatusUndone || undone.Attempts != 0 {
		t.Fatalf("undo answered %s with %d attempts, want undone with 0", undone.Status, undone.Attempts)
	}
	if due := a.taskNow().DueAt; !SameInstant(due, before) {
		t.Errorf("the task is due %v after undo, want %v", due, before)
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Errorf("%d calls remain after undo", len(calls))
	}
	a.undo(out.Receipt)
}

func TestUndoOfAnEarlierCallKeepsTheTimeALaterCallSet(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	first := a.mustOutcome(a.onDeal("no_answer", nil))
	a.clock.set(a.utc(6, 13, 30))
	second := a.mustOutcome(a.onDeal("no_answer", nil))

	undone := a.undo(first.Receipt)
	if undone.Attempts != 1 {
		t.Errorf("%d attempts after taking one of two calls back, want 1", undone.Attempts)
	}
	if due := a.taskNow().DueAt; !atInstant(due, *second.NextAttemptAt) {
		t.Errorf("the task is due %v, want the later call's %v", due, second.NextAttemptAt)
	}
}

func TestUndoOfAConfirmedCloseReopensTheDealAndTheTask(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	closed := a.mustOutcome(a.onDeal("not_interested", AnyMap{"text": "Bought elsewhere", "confirmed": true}))
	undone := a.undo(closed.Receipt)
	if undone.Deal == nil {
		t.Fatal("the reopened deal has no row")
	}
	var deal commonapi.Deal
	a.e.Call(t, "GET", "/v1/deals/"+a.deal, nil, nil, &deal)
	if deal.Status != commonapi.DealStatusOpen {
		t.Errorf("the deal is %s after undo, want open", deal.Status)
	}
	if task := a.taskNow(); task.IsDone != nil && *task.IsDone {
		t.Error("the task stays done after the close was taken back")
	}
}

func TestUndoOfALeadCloseReopensTheLead(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	before := a.leadNow(lead)
	closed := a.mustOutcome(AnyMap{"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "not_interested", "text": "No budget", "reason_id": a.noInterestReasonID()})
	if a.leadNow(lead).FirstResponseAt == nil {
		t.Fatal("closing the lead did not stamp its first reply")
	}
	undone := a.undo(closed.Receipt)
	if undone.Lead == nil || undone.Lead.Status == commonapi.LeadStatusDisqualified {
		t.Fatalf("the lead is %+v after undo, want open again", undone.Lead)
	}
	after := a.leadNow(lead)
	if after.FirstResponseAt != nil || after.SlaState != before.SlaState {
		t.Errorf("after undo the first reply is %v and the SLA state %v, want %v and %v", after.FirstResponseAt, after.SlaState, before.FirstResponseAt, before.SlaState)
	}
}

func TestUndoOfAReachedCallOnALeadTakesTheFirstReplyBackAndKeepsALaterOne(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	before := a.leadNow(lead)
	reached := a.mustOutcome(a.leadMeeting(lead, nil))
	if a.leadNow(lead).FirstResponseAt == nil {
		t.Fatal("a reached call did not meet the first reply deadline")
	}
	a.undo(reached.Receipt)
	after := a.leadNow(lead)
	if after.FirstResponseAt != nil || after.SlaState != before.SlaState {
		t.Errorf("after undo the first reply is %v and the SLA state %v, want %v and %v", after.FirstResponseAt, after.SlaState, before.FirstResponseAt, before.SlaState)
	}
	// A reached call that only repeats an earlier reply must leave that reply in place.
	a.mustOutcome(a.leadMeeting(lead, nil))
	first := a.leadNow(lead).FirstResponseAt
	if first == nil {
		t.Fatal("the earlier reached call did not meet the first reply deadline")
	}
	again := a.mustOutcome(a.leadMeeting(lead, nil))
	a.undo(again.Receipt)
	if got := a.leadNow(lead).FirstResponseAt; got == nil || !got.Equal(*first) {
		t.Errorf("after undo the first reply is %v, want the earlier call's %v", got, first)
	}
}

func TestAnOutcomeOnATaskThatIsNotOnTheRowIsRefused(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	other := createdRecord(t, a.e, "/v1/deals", AnyMap{"name": "Other", "pipeline_id": a.stages.PipelineID, "stage_id": a.stages.Open, "source": "manual"})
	body := a.onDeal("no_answer", nil)
	body["task_id"] = a.newTask(other, "Call somebody else")
	if status, _ := a.outcome(body); status != http.StatusUnprocessableEntity {
		t.Errorf("a task of another deal answered %d, want 422", status)
	}
}
