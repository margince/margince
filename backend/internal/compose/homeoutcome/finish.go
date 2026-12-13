// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// The answer of a call outcome: the item as the transaction left it.

import (
	"context"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// finish counts the attempts and reads the item back. A write has stored the
// deal's new standing first, so the answer is the row the next read of Home shows.
func (r *outcomeRun) finish(ctx context.Context) (crmcontracts.CallOutcomeResult, error) {
	taskID := r.in.taskID
	if r.task != nil {
		taskID = new(ids.UUID(r.task.Id))
	}
	attempts, err := r.o.countUnreached(ctx, taskID)
	if err != nil {
		return r.result, err
	}
	r.result.Attempts = attempts
	r.result.ProposeEmail = r.next.ProposeEmail
	r.result.WindowCannotBeMet = r.next.WindowCannotBeMet
	if due := r.plan.task.due; due != nil {
		r.result.NextAttemptAt, r.result.NextAttemptHasTime = &due.At, &due.HasTime
	}
	wrote := r.result.Status == crmcontracts.CallOutcomeResultStatusRecorded
	if wrote {
		r.result.Receipt = &r.receipt
	}
	if err := r.o.readItem(ctx, r.user, &r.result, wrote); err != nil {
		return r.result, err
	}
	return r.result, nil
}

// readItem puts the item's row into the answer. A deal is read from its own
// standing, which restands it first when the transaction changed something.
func (o Service) readItem(ctx context.Context, user ids.UUID, res *crmcontracts.CallOutcomeResult, changed bool) error {
	id := ids.UUID(res.Item.Id)
	if res.Item.Kind == crmcontracts.CallOutcomeItemKindDeal {
		if changed {
			if err := o.restand(ctx, id); err != nil {
				return err
			}
		}
		row, err := o.rowOfDeal(ctx, user, id)
		res.Deal = row
		return err
	}
	lead, err := o.contacts.GetLead(ctx, ids.From[ids.LeadKind](id), storekit.IncludeArchived)
	res.Lead = &lead
	return err
}
