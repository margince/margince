// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Who may record a call outcome and take it back, and what an undo may touch.

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// colleague signs in a second seller with the stock rep role.
func (a *outcomeApp) colleague() (*apptest.AppEnv, string) {
	a.t.Helper()
	const email, password = "colleague@call-outcome.test", "call-outcome-colleague-password"
	a.e.DescribeCompany(a.t)
	id := createdRecord(a.t, a.e, "/v1/users", AnyMap{"email": email, "display_name": "Cora Colleague", "role": "rep"})
	apptest.SetPasswordByLink(a.t, a.e, id, password)
	return a.e.AsSecondSeat(a.t, email, password), id
}

func (a *outcomeApp) outcomeAs(env *apptest.AppEnv, body AnyMap) int {
	a.t.Helper()
	a.keys++
	return env.Call(a.t, "POST", "/v1/home/call-outcomes", body, map[string]string{"Idempotency-Key": fmt.Sprintf("other-%d", a.keys)}, nil)
}

func TestAColleagueWhoNeitherOwnsTheDealNorHoldsItsTaskCannotRecordOnItsRow(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	colleague, _ := a.colleague()
	if status := a.outcomeAs(colleague, a.onDeal("no_answer", nil)); status != http.StatusForbidden && status != http.StatusNotFound {
		t.Errorf("a colleague's outcome on another seller's row answered %d, want 403 or 404", status)
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Errorf("%d calls were logged by a refused colleague", len(calls))
	}
}

func TestAWrongContactOfAnotherCompanyOrOfNoCompanyIsRefused(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	elsewhere := createdRecord(t, a.e, "/v1/companies", AnyMap{"display_name": "Elsewhere GmbH", "source": "manual"})
	for name, contact := range map[string]string{
		"of another company": a.employedContact("Otto Other", elsewhere),
		"of no company":      a.employedContact("Nora Nobody", ""),
	} {
		if status, _ := a.outcome(a.onDeal("wrong_contact", AnyMap{"contact_id": contact})); status != http.StatusUnprocessableEntity {
			t.Errorf("a contact %s answered %d, want 422", name, status)
		}
	}
	if got := contactLinkOf(a.taskNow()); got != a.contact {
		t.Errorf("the task names contact %s after refused outcomes, want %s", got, a.contact)
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Errorf("%d calls were logged by refused outcomes", len(calls))
	}
}

func TestAnUndoOfAnotherSellersCallDoesNothing(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	out := a.mustOutcome(a.onDeal("no_answer", nil))
	colleague, _ := a.colleague()
	if status, _ := a.undoAs(colleague, out.Receipt.CallId.String()); status != http.StatusNotFound {
		t.Errorf("another seller's undo answered %d, want 404", status)
	}
	if calls := a.activitiesOf("call"); len(calls) != 1 {
		t.Errorf("%d calls after another seller's undo, want 1", len(calls))
	}
	if due := a.taskNow().DueAt; !atInstant(due, *out.NextAttemptAt) {
		t.Errorf("the task is due %v after another seller's undo, want %v", due, out.NextAttemptAt)
	}
}

func TestAConsumedReceiptUnderANewKeyDoesNothingToALaterOutcome(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	first := a.mustOutcome(a.onDeal("no_answer", nil))
	a.undo(first.Receipt)
	a.clock.set(a.utc(6, 9, 30))
	second := a.mustOutcome(a.onDeal("no_answer", nil))

	status, again := a.undoAs(a.e, first.Receipt.CallId.String())
	if status != http.StatusOK || again.Status != briefapi.CallOutcomeResultStatusNothingToUndo {
		t.Fatalf("a second undo answered %d %s, want 200 nothing_to_undo", status, again.Status)
	}
	if due := a.taskNow().DueAt; !atInstant(due, *second.NextAttemptAt) {
		t.Errorf("the task is due %v, want the later outcome's %v", due, second.NextAttemptAt)
	}
	if calls := a.activitiesOf("call"); len(calls) != 1 {
		t.Errorf("%d calls, want the later outcome's one", len(calls))
	}
}

func TestAnUndoWithTheSameKeyAndAnotherCallIsRefused(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	first := a.mustOutcome(a.onDeal("no_answer", nil))
	a.clock.set(a.utc(6, 13, 30))
	second := a.mustOutcome(a.onDeal("no_answer", nil))
	if status, _ := a.undoKeyed(a.e, second.Receipt.CallId.String(), "one-key"); status != http.StatusOK {
		t.Fatalf("the first undo answered %d, want 200", status)
	}
	if status, _ := a.undoKeyed(a.e, first.Receipt.CallId.String(), "one-key"); status != http.StatusConflict {
		t.Errorf("the same key with another call answered %d, want 409", status)
	}
	if calls := a.activitiesOf("call"); len(calls) != 1 {
		t.Errorf("%d calls, want the one the refused undo left", len(calls))
	}
}

func TestAnUndoAfterALaterClosureLeavesThatClosureAlone(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	closed := a.mustOutcome(a.onDeal("not_interested", AnyMap{"text": "Bought elsewhere", "confirmed": true}))
	a.e.Call(t, "POST", "/v1/deals/"+a.deal+"/advance", AnyMap{"to_stage_id": a.stages.Open}, nil, nil)
	if status := a.e.Call(t, "POST", "/v1/deals/"+a.deal+"/advance", AnyMap{"to_stage_id": a.stages.Lost, "lost_reason": "Lost again"}, nil, nil); status != http.StatusOK {
		t.Fatalf("closing the deal again answered %d, want 200", status)
	}
	a.undo(closed.Receipt)
	var deal commonapi.Deal
	a.e.Call(t, "GET", "/v1/deals/"+a.deal, nil, nil, &deal)
	if deal.Status != commonapi.DealStatusLost {
		t.Errorf("the deal is %s after the undo of an earlier close, want the later closure to stand", deal.Status)
	}
}

func TestAnUndoAfterAChangedAssigneeLeavesTheTaskAlone(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	out := a.mustOutcome(a.onDeal("no_answer", nil))
	_, colleague := a.colleague()
	if status := a.e.Call(t, "PATCH", "/v1/activities/"+a.task, AnyMap{"assignee_id": colleague}, nil, nil); status != http.StatusOK {
		t.Fatalf("reassigning the task answered %d, want 200", status)
	}
	a.undo(out.Receipt)
	task := a.taskNow()
	if !atInstant(task.DueAt, *out.NextAttemptAt) {
		t.Errorf("the task is due %v after the undo, want the outcome's time %v kept", task.DueAt, out.NextAttemptAt)
	}
	if task.AssigneeId == nil || task.AssigneeId.String() != colleague {
		t.Errorf("the task is assigned to %v, want the colleague", task.AssigneeId)
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Errorf("%d calls remain, want the call taken back", len(calls))
	}
}

func TestAnOmittedTaskIdWithAnOpenTaskUsesItAndCreatesNoSecond(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	body := a.onDeal("follow_up_set", AnyMap{"text": "Send the signing copy", "at": clocktest.Now(a.t).Add(2 * time.Hour).Format(time.RFC3339), "at_has_time": true})
	delete(body, "task_id")
	a.mustOutcome(body)
	tasks := a.activitiesOf("task")
	if len(tasks) != 1 || tasks[0].Id.String() != a.task {
		t.Fatalf("%d tasks on the deal, want only the one that existed", len(tasks))
	}
	if tasks[0].Subject == nil || *tasks[0].Subject != "Send the signing copy" {
		t.Errorf("the existing task reads %v, want the promise", tasks[0].Subject)
	}
}

func TestATimedCallTaskLaterTodayStaysScheduledUntilItsInstant(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	out := a.mustOutcome(a.onDeal("no_answer", nil))
	if !atInstant(out.NextAttemptAt, a.utc(6, 13, 0)) {
		t.Fatalf("next attempt %v, want 13:00", out.NextAttemptAt)
	}
	if out.Deal == nil || out.Deal.State != commonapi.HomeDealRowStateScheduled {
		t.Fatalf("the row is %+v at 09:00 with the call due at 13:00, want scheduled", out.Deal)
	}
	a.clock.set(a.utc(6, 13, 0))
	later := a.mustOutcome(a.onDeal("not_interested", nil))
	if later.Deal == nil || later.Deal.State != commonapi.HomeDealRowStateActNow {
		t.Errorf("the row is %+v at 13:00, want act_now", later.Deal)
	}
}

func TestAClientCannotWriteTheReservedReceiptKeyOnAnActivity(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	body := AnyMap{
		"kind": "call", "subject": "Forged", "source": "manual", "direction": "outbound",
		"links": []AnyMap{{"entity_type": "deal", "entity_id": a.deal}},
		"raw":   AnyMap{"call_outcome_receipt": AnyMap{"actor": "x", "task_id": a.task}},
	}
	if status := a.e.Call(t, "POST", "/v1/activities", body, nil, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("a client write of the receipt key answered %d, want 422", status)
	}
	if calls := a.activitiesOf("call"); len(calls) != 0 {
		t.Errorf("%d calls exist after the refused write, want none", len(calls))
	}
}

func TestAnUndoRefusesAReceiptThatDoesNotMatchItsCall(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	a.clock.set(a.utc(6, 9, 0))
	moved := a.mustOutcome(a.onDeal("no_answer", nil))
	var me identityapi.MeResponse
	a.e.Call(t, "GET", "/v1/me", nil, nil, &me)
	var call struct {
		ID string `json:"id"`
	}
	create := AnyMap{
		"kind": "call", "subject": "Plain call", "source": "manual", "direction": "outbound",
		"links": []AnyMap{{"entity_type": "deal", "entity_id": a.deal}},
	}
	if status := a.e.Call(t, "POST", "/v1/activities", create, nil, &call); status != http.StatusCreated {
		t.Fatalf("POST call = %d, want 201", status)
	}
	receipt := `{"call_outcome_receipt": {"actor": "` + me.User.Id.String() + `", "item": {"kind": "deal", "id": "` + a.deal + `"}, "outcome": "no_answer", "task_id": "` + a.task + `", "task_before": {"subject": "Forged", "due_has_time": false, "is_done": true}}}`
	if _, err := a.e.Owner.Exec(t.Context(), `UPDATE activity SET raw = $2::jsonb WHERE id = $1`, call.ID, receipt); err != nil {
		t.Fatal(err)
	}
	if status, _ := a.undoAs(a.e, call.ID); status != http.StatusNotFound {
		t.Errorf("an undo of a call whose receipt names a task it never had answered %d, want 404", status)
	}
	if task := a.taskNow(); !atInstant(task.DueAt, *moved.NextAttemptAt) || (task.IsDone != nil && *task.IsDone) {
		t.Errorf("the task is %+v after the refused undo, want it as the real outcome left it", task)
	}
}

func TestAnUndoOfAConfirmedCloseBringsTheWinProbabilityOverrideBack(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	if _, err := a.e.Owner.Exec(t.Context(), `UPDATE deal SET win_probability_override = 40, win_probability_set_by = 'human' WHERE id = $1`, a.deal); err != nil {
		t.Fatal(err)
	}
	override := func() (*int, *string) {
		var value *int
		var by *string
		if err := a.e.Owner.QueryRow(t.Context(), `SELECT win_probability_override, win_probability_set_by FROM deal WHERE id = $1`, a.deal).Scan(&value, &by); err != nil {
			t.Fatal(err)
		}
		return value, by
	}
	closed := a.mustOutcome(a.onDeal("not_interested", AnyMap{"text": "Bought elsewhere", "confirmed": true}))
	if value, _ := override(); value != nil {
		t.Fatalf("the close left the override at %d, the test needs it cleared first", *value)
	}
	a.undo(closed.Receipt)
	if value, by := override(); value == nil || *value != 40 || by == nil || *by != "human" {
		t.Errorf("the override is %v set by %v after the undo, want 40 set by human", value, by)
	}
}

// An archived task that does not belong to the row's item answers as a live
// one that is not the row's. A 409 would tell the caller that a record
// they may not see exists and is archived.
func TestAnArchivedTaskOfAnotherRowAnswers422Not409(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	other := createdRecord(t, a.e, "/v1/deals", AnyMap{"name": "Other", "pipeline_id": a.stages.PipelineID, "stage_id": a.stages.Open, "source": "manual"})
	task := a.newTask(other, "Call somebody else")
	mustCall(t, a.e, "DELETE", "/v1/activities/"+task, nil, http.StatusOK, nil)
	body := a.onDeal("no_answer", nil)
	body["task_id"] = task
	if status, _ := a.outcome(body); status != http.StatusUnprocessableEntity {
		t.Errorf("an archived task of another deal answered %d, want 422", status)
	}
}
