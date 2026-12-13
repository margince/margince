// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// One recorded call outcome, step by step. The plan says what the task, the
// call and the item change. The three writes then run in that order.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/calloutcome"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// What the call line of the timeline says, by outcome.
const (
	subjectNoAnswer      = "Call: no answer"
	subjectVoicemail     = "Call: voicemail left"
	subjectCallBackLater = "Call: call back agreed"
	subjectWrongPerson   = "Call: wrong person"
	subjectMeetingBooked = "Call: meeting booked"
	subjectFollowUpSet   = "Call: follow-up agreed"
	subjectNotInterested = "Call: not interested"
	// What a task made by an outcome is called when the row had none and the seller said nothing.
	taskCallAgain   = "Call again"
	taskCallBack    = "Call back"
	taskMeeting     = "Meeting"
	reasonNotAsking = "Not interested"
)

// outcomeTaskChange is what the outcome does to the row's task.
type outcomeTaskChange struct {
	subject *string
	due     *calloutcome.Entry
	done    bool
	// fallbackSubject names a task the outcome has to make.
	fallbackSubject string
}

// callPlan is what the outcome logs and changes.
type callPlan struct {
	callOutcome string
	callSubject string
	task        outcomeTaskChange
	newContact  *ids.UUID
	closeItem   bool
}

// outcomeRun is one outcome in flight.
type outcomeRun struct {
	o     Service
	in    callOutcomeInput
	user  ids.UUID
	now   time.Time
	hours calloutcome.Hours

	deal *crmcontracts.Deal
	lead *crmcontracts.Lead
	task *crmcontracts.Activity
	// taskContact is the contact the task named before the outcome.
	taskContact *ids.UUID

	plan    callPlan
	next    calloutcome.Next
	receipt crmcontracts.CallOutcomeReceipt
	result  crmcontracts.CallOutcomeResult
}

func (r *outcomeRun) record(ctx context.Context) (crmcontracts.CallOutcomeResult, error) {
	if err := r.loadItem(ctx); err != nil {
		return r.result, err
	}
	if err := r.loadTask(ctx); err != nil {
		return r.result, err
	}
	var err error
	if r.hours, err = r.o.workingHoursOf(ctx, r.user); err != nil {
		return r.result, err
	}
	r.result.Item = r.in.item
	if err := r.makePlan(ctx); err != nil {
		return r.result, err
	}
	if r.result.Status == crmcontracts.CallOutcomeResultStatusConfirmationNeeded {
		return r.finish(ctx)
	}
	if err := r.writeTask(ctx); err != nil {
		return r.result, err
	}
	if err := r.logCall(ctx); err != nil {
		return r.result, err
	}
	if err := r.changeItem(ctx); err != nil {
		return r.result, err
	}
	r.result.Status = crmcontracts.CallOutcomeResultStatusRecorded
	return r.finish(ctx)
}

func (r *outcomeRun) loadItem(ctx context.Context) error {
	id := ids.UUID(r.in.item.Id)
	if r.in.item.Kind == crmcontracts.CallOutcomeItemKindDeal {
		deal, err := r.o.deals.GetDeal(ctx, ids.From[ids.DealKind](id), storekit.LiveOnly)
		if err != nil {
			return err
		}
		if deal.Status != crmcontracts.DealStatusOpen {
			return httperr.Validation("item.id", "item_closed", "this deal is closed")
		}
		r.deal = &deal
		return nil
	}
	lead, err := r.o.contacts.GetLead(ctx, ids.From[ids.LeadKind](id), storekit.LiveOnly)
	if err != nil {
		return err
	}
	r.lead = &lead
	return nil
}

func (r *outcomeRun) loadTask(ctx context.Context) error {
	if r.in.taskID == nil {
		return nil
	}
	task, err := r.o.activities.GetActivity(ctx, ids.From[ids.ActivityKind](*r.in.taskID), storekit.LiveOnly)
	if err != nil {
		return err
	}
	if task.Kind != crmcontracts.ActivityKindTask || (task.IsDone != nil && *task.IsDone) || !linksTo(task, string(r.in.item.Kind), ids.UUID(r.in.item.Id)) {
		return httperr.Validation("task_id", "not_on_item", "this is not an open task of this row")
	}
	r.task = &task
	r.taskContact = firstLinked(task, string(crmcontracts.ActivityLinkEntityTypeContact))
	return nil
}

func linksTo(a crmcontracts.Activity, entityType string, id ids.UUID) bool {
	if a.Links == nil {
		return false
	}
	for _, link := range *a.Links {
		if string(link.EntityType) == entityType && ids.UUID(link.EntityId) == id {
			return true
		}
	}
	return false
}

func firstLinked(a crmcontracts.Activity, entityType string) *ids.UUID {
	if a.Links == nil {
		return nil
	}
	for _, link := range *a.Links {
		if string(link.EntityType) == entityType {
			return new(ids.UUID(link.EntityId))
		}
	}
	return nil
}

// makePlan decides everything the outcome writes, before any write.
func (r *outcomeRun) makePlan(ctx context.Context) error {
	switch r.in.outcome {
	case crmcontracts.RecordCallOutcomeRequestOutcomeNoAnswer:
		return r.planUnreached(ctx, callNotReached, subjectNoAnswer)
	case crmcontracts.RecordCallOutcomeRequestOutcomeVoicemail:
		return r.planUnreached(ctx, callVoicemail, subjectVoicemail)
	case crmcontracts.RecordCallOutcomeRequestOutcomeCallBackLater:
		return r.planAgreed(callBackLater, subjectCallBackLater, nil, taskCallBack)
	case crmcontracts.RecordCallOutcomeRequestOutcomeMeetingBooked:
		return r.planAgreed(callReached, subjectMeetingBooked, r.subjectOf(r.in.text), taskMeeting)
	case crmcontracts.RecordCallOutcomeRequestOutcomeFollowUpSet:
		return r.planAgreed(callReached, subjectFollowUpSet, r.subjectOf(r.in.text), r.in.text)
	case crmcontracts.RecordCallOutcomeRequestOutcomeWrongPerson:
		r.plan = callPlan{callOutcome: callPutThrough, callSubject: subjectWrongPerson, newContact: r.in.contactID}
		return nil
	default:
		return r.planNotInterested()
	}
}

func (r *outcomeRun) subjectOf(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func (r *outcomeRun) planUnreached(ctx context.Context, callOutcome, subject string) error {
	prior, err := r.o.countUnreached(ctx, r.in.taskID)
	if err != nil {
		return err
	}
	r.next, err = calloutcome.NextAttempt(r.now, prior+1, r.hours, r.in.windowEnd)
	if err != nil {
		return err
	}
	r.plan = callPlan{
		callOutcome: callOutcome, callSubject: subject,
		task: outcomeTaskChange{due: &calloutcome.Entry{At: r.next.At.UTC(), HasTime: true}, fallbackSubject: taskCallAgain},
	}
	return nil
}

func (r *outcomeRun) planAgreed(callOutcome, callSubject string, taskSubject *string, fallback string) error {
	entry, err := calloutcome.AdmitEntry(r.now, r.hours.Loc, r.in.at, r.in.hasTime)
	if err != nil {
		if errors.Is(err, calloutcome.ErrInvalidTime) {
			return httperr.Validation("at", "invalid_time", "enter a time that has not passed")
		}
		return err
	}
	r.plan = callPlan{
		callOutcome: callOutcome, callSubject: callSubject,
		task: outcomeTaskChange{subject: taskSubject, due: &entry, fallbackSubject: fallback},
	}
	return nil
}

func (r *outcomeRun) planNotInterested() error {
	reason := r.in.text
	if reason == "" {
		reason = reasonNotAsking
	}
	if r.deal != nil && !r.in.confirmed {
		r.result.Status = crmcontracts.CallOutcomeResultStatusConfirmationNeeded
		r.result.CloseProposal = &struct {
			Reason string `json:"reason"`
		}{Reason: reason}
		return nil
	}
	r.plan = callPlan{callOutcome: callReached, callSubject: subjectNotInterested, closeItem: true, task: outcomeTaskChange{done: true}}
	r.in.text = reason
	return nil
}

// countUnreached counts the calls that ended without the buyer and name the task as their source.
func (o Service) countUnreached(ctx context.Context, taskID *ids.UUID) (int, error) {
	if taskID == nil {
		return 0, nil
	}
	source := ids.From[ids.ActivityKind](*taskID)
	limit := unreachedCallCap
	calls, _, err := o.activities.ListActivities(ctx, activities.ListActivitiesInput{
		Kinds: []string{string(crmcontracts.ActivityKindCall)}, SourceActivityID: &source, Limit: &limit,
	})
	if err != nil {
		return 0, err
	}
	count := 0
	for _, call := range calls {
		if call.CallOutcome == nil {
			continue
		}
		switch string(*call.CallOutcome) {
		case callNotReached, callVoicemail:
			count++
		}
	}
	return count, nil
}

func taskStateOf(a crmcontracts.Activity) *crmcontracts.CallOutcomeTaskState {
	state := crmcontracts.CallOutcomeTaskState{DueAt: a.DueAt}
	if a.Subject != nil {
		state.Subject = *a.Subject
	}
	state.DueHasTime = a.DueHasTime != nil && *a.DueHasTime
	state.IsDone = a.IsDone != nil && *a.IsDone
	return &state
}

// writeTask moves the row's task, or makes the one task the outcome needs.
func (r *outcomeRun) writeTask(ctx context.Context) error {
	chg := r.plan.task
	if r.task == nil {
		return r.createTask(ctx, chg)
	}
	if chg.subject == nil && chg.due == nil && !chg.done {
		return nil
	}
	r.receipt.TaskId = new(r.task.Id)
	r.receipt.TaskBefore = taskStateOf(*r.task)
	in := activities.UpdateActivityInput{Subject: chg.subject}
	if chg.due != nil {
		in.DueAt, in.DueHasTime = &chg.due.At, &chg.due.HasTime
	}
	if chg.done {
		in.IsDone = new(true)
	}
	if r.task.Version != nil {
		in.IfVersion = new(int64(*r.task.Version))
	}
	updated, err := r.o.activities.UpdateActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(r.task.Id)), in)
	if err != nil {
		return err
	}
	r.task = &updated
	r.receipt.TaskAfter = taskStateOf(updated)
	return nil
}

func (r *outcomeRun) createTask(ctx context.Context, chg outcomeTaskChange) error {
	if chg.due == nil {
		return nil
	}
	subject := chg.fallbackSubject
	if chg.subject != nil {
		subject = *chg.subject
	}
	in := activities.LogActivityInput{
		Kind: string(crmcontracts.ActivityKindTask), Subject: &subject, OccurredAt: &r.now,
		DueAt: &chg.due.At, DueHasTime: chg.due.HasTime, Source: "manual",
		AssigneeID: new(ids.From[ids.UserKind](r.user)), Links: r.linksOf(),
	}
	created, _, err := r.o.activities.LogActivity(ctx, in)
	if err != nil {
		return err
	}
	r.task = &created
	r.receipt.TaskId = new(created.Id)
	r.receipt.CreatedTaskId = new(created.Id)
	r.receipt.TaskAfter = taskStateOf(created)
	return nil
}

// linksOf is where a new activity of this outcome is filed: the item and the contact.
func (r *outcomeRun) linksOf() []activities.ActivityLinkInput {
	links := []activities.ActivityLinkInput{{EntityType: string(r.in.item.Kind), EntityID: ids.UUID(r.in.item.Id)}}
	contact := r.in.contactID
	if contact == nil {
		contact = r.taskContact
	}
	if contact != nil {
		links = append(links, activities.ActivityLinkInput{EntityType: string(crmcontracts.ActivityLinkEntityTypeContact), EntityID: *contact})
	}
	return links
}

// logCall writes the one call of this outcome. The task is its source, which
// is how the next outcome counts the unreached ones.
func (r *outcomeRun) logCall(ctx context.Context) error {
	subject := r.plan.callSubject
	in := activities.LogActivityInput{
		Kind: string(crmcontracts.ActivityKindCall), Subject: &subject, OccurredAt: &r.now, Source: "manual",
		Direction: new(string(crmcontracts.ActivityDirectionOutbound)), CallOutcome: &r.plan.callOutcome,
		Links: r.linksOf(),
	}
	if r.in.text != "" {
		in.Body = &r.in.text
	}
	if r.task != nil {
		in.SourceActivityID = new(ids.UUID(r.task.Id))
	}
	call, _, err := r.o.activities.LogActivity(ctx, in)
	if err != nil {
		return err
	}
	r.receipt.CallId = call.Id
	r.receipt.Item = r.in.item
	r.receipt.Outcome = crmcontracts.CallOutcomeReceiptOutcome(r.in.outcome)
	return nil
}

// changeItem closes the deal or lead, or hands the task to the right contact.
func (r *outcomeRun) changeItem(ctx context.Context) error {
	if r.plan.newContact != nil {
		return r.changeContact(ctx)
	}
	if !r.plan.closeItem {
		return nil
	}
	r.receipt.Closed = new(true)
	if r.lead != nil {
		_, err := r.o.contacts.DisqualifyLead(ctx, ids.From[ids.LeadKind](ids.UUID(r.lead.Id)), contacts.DisqualifyLeadInput{Note: &r.in.text})
		return err
	}
	return r.closeDeal(ctx)
}

func (r *outcomeRun) closeDeal(ctx context.Context) error {
	dealID := ids.From[ids.DealKind](ids.UUID(r.deal.Id))
	var lost ids.StageID
	err := database.WithTx(ctx, r.o.pool, func(tx pgx.Tx) (err error) {
		lost, err = r.o.deals.LostStageOfTx(ctx, tx, dealID)
		return err
	})
	if err != nil {
		return err
	}
	if r.deal.StageId != nil {
		r.receipt.StageBeforeId = new(*r.deal.StageId)
	}
	reason := r.in.text
	_, err = r.o.deals.AdvanceDeal(ctx, dealID, deals.AdvanceDealInput{ToStageID: lost, LostReason: &reason})
	return err
}

func (r *outcomeRun) changeContact(ctx context.Context) error {
	r.receipt.ContactAfterId = new(openapi_types.UUID(*r.plan.newContact))
	if r.taskContact != nil {
		r.receipt.ContactBeforeId = new(openapi_types.UUID(*r.taskContact))
	}
	if r.task == nil {
		return nil
	}
	r.receipt.TaskId = new(r.task.Id)
	_, err := r.o.activities.RelinkActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(r.task.Id)), activities.RelinkActivityInput{
		EntityType: string(crmcontracts.ActivityLinkEntityTypeContact), EntityID: *r.plan.newContact, ReplaceExistingOfType: true,
	})
	return err
}
