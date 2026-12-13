// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// What an outcome logs and changes, decided before any write.

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/internal/compose/calloutcome"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// What the call line of the timeline says, by outcome.
const (
	subjectNoAnswer      = "Call: no answer"
	subjectVoicemail     = "Call: voicemail left"
	subjectCallBackLater = "Call: call back agreed"
	subjectWrongContact  = "Call: wrong contact"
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
	// openDeal turns the lead into a contact with a deal after the call is logged.
	openDeal bool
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
		return r.planMeeting()
	case crmcontracts.RecordCallOutcomeRequestOutcomeFollowUpSet:
		return r.planAgreed(callReached, subjectFollowUpSet, r.subjectOf(r.in.text), r.in.text)
	case crmcontracts.RecordCallOutcomeRequestOutcomeWrongContact:
		r.plan = callPlan{callOutcome: callPutThrough, callSubject: subjectWrongContact, newContact: r.in.contactID}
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

// planMeeting plans a booked meeting. On a lead the seller may ask to turn it into a contact with a deal.
func (r *outcomeRun) planMeeting() error {
	if err := r.planAgreed(callReached, subjectMeetingBooked, r.subjectOf(r.in.text), taskMeeting); err != nil {
		return err
	}
	r.plan.openDeal = r.in.openDeal && r.lead != nil
	r.receipt.OpensDeal = r.plan.openDeal
	return nil
}

func (r *outcomeRun) planNotInterested() error {
	reason := r.in.text
	if reason == "" && r.deal != nil {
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
