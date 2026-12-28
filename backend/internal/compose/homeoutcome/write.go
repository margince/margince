// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// The writes of one outcome. Each goes through the module that owns the row.

import (
	"context"
	"fmt"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// writeTask moves the row's task, or makes the one task the outcome needs.
func (r *outcomeRun) writeTask(ctx context.Context) error {
	chg := r.plan.task
	if r.task == nil {
		return r.createTask(ctx, chg)
	}
	r.receipt.TaskID = new(r.task.Id.String())
	r.receipt.TaskVersionAfter = versionOf(*r.task)
	if chg.subject == nil && chg.due == nil && !chg.done {
		return nil
	}
	r.receipt.TaskBefore = imageOf(*r.task)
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
	r.receipt.TaskVersionAfter = versionOf(updated)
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
		SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")},
		Kind:       string(commonapi.ActivityKindTask), Subject: &subject, OccurredAt: &r.now,
		DueAt: &chg.due.At, DueHasTime: chg.due.HasTime, Source: "manual",
		AssigneeID: new(ids.From[ids.UserKind](r.user)), Links: r.linksOf(),
	}
	created, _, err := r.o.activities.LogActivity(ctx, in)
	if err != nil {
		return err
	}
	r.task = &created
	r.receipt.TaskID = new(created.Id.String())
	r.receipt.TaskCreated = true
	r.receipt.TaskVersionAfter = versionOf(created)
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
		links = append(links, activities.ActivityLinkInput{EntityType: string(commonapi.ActivityLinkEntityTypeContact), EntityID: *contact})
	}
	return links
}

// logCall writes the one call of this outcome, last, with the receipt on it.
// The task is its source, which is how the next outcome counts the unreached ones.
func (r *outcomeRun) logCall(ctx context.Context) error {
	subject := r.plan.callSubject
	raw, err := r.receipt.raw()
	if err != nil {
		return err
	}
	var body *string
	if r.in.text != "" {
		body = &r.in.text
	}
	var source *ids.UUID
	if r.task != nil {
		source = new(ids.UUID(r.task.Id))
	}
	// SentRecord masks credentials in the text, as for every outbound row.
	in := activities.SentRecord(activities.LogActivityInput{
		SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, ""), Body: systemtext.Prose(systemtext.Quote, "")},
		Kind:       string(commonapi.ActivityKindCall), Subject: &subject, Body: body, OccurredAt: &r.now, Source: "manual",
		Direction: new(string(commonapi.ActivityDirectionOutbound)), CallOutcome: &r.plan.callOutcome,
		Links: r.linksOf(), Raw: &raw, SourceActivityID: source,
	}).WithProductRaw()
	call, _, err := r.o.activities.LogActivity(ctx, in)
	if err != nil {
		return err
	}
	r.result.Receipt = &briefapi.CallOutcomeReceipt{CallId: call.Id, Item: r.in.item, Outcome: r.receipt.Outcome}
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
	if r.lead != nil {
		in := contacts.DisqualifyLeadInput{ReasonID: r.in.reasonID}
		if r.in.text != "" {
			in.Note = &r.in.text
		}
		lead, err := r.o.contacts.DisqualifyLead(ctx, ids.From[ids.LeadKind](ids.UUID(r.lead.Id)), in)
		if err != nil {
			return err
		}
		if leadVersion(lead) != r.receipt.LeadVersionAfter {
			return fmt.Errorf("homeoutcome: closing the lead left version %d, the receipt names %d", leadVersion(lead), r.receipt.LeadVersionAfter)
		}
		return nil
	}
	closed, err := r.o.deals.CloseLostConfirmed(ctx, ids.From[ids.DealKind](ids.UUID(r.deal.Id)), r.in.text)
	if err != nil {
		return err
	}
	r.receipt.StageBefore = new(closed.StageBefore.String())
	r.receipt.CloseHistoryID = new(closed.HistoryID.String())
	r.receipt.CloseAuditID = new(closed.AuditLogID.String())
	return nil
}

func leadVersion(l commonapi.Lead) int64 {
	if l.Version == nil {
		return 0
	}
	return int64(*l.Version)
}

// changeContact hands the task to the right contact.
func (r *outcomeRun) changeContact(ctx context.Context) error {
	r.receipt.ContactAfter = new(r.plan.newContact.String())
	if r.taskContact != nil {
		r.receipt.ContactBefore = new(r.taskContact.String())
	}
	if r.task == nil {
		return nil
	}
	relinked, err := r.o.activities.RelinkActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(r.task.Id)), activities.RelinkActivityInput{
		EntityType: string(commonapi.ActivityLinkEntityTypeContact), EntityID: *r.plan.newContact, ReplaceExistingOfType: true,
	})
	if err != nil {
		return err
	}
	r.receipt.TaskVersionAfter = versionOf(relinked)
	return nil
}

// leadCloseVersionSteps is how far one close moves the lead's version. The
// close is one UPDATE of the lead row. A change of that, or of the lead by any
// later write, shows in the version the undo compares.
const leadCloseVersionSteps = 1
