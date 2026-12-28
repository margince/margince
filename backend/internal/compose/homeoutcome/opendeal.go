// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// A booked meeting on a lead can turn the lead into a contact with a deal. The
// lead qualification does that. It makes or finds the contact, opens the deal
// through the deals module and retires the lead. It runs in the transaction
// this write already holds. So the call, the task, the contact, the deal and
// the retired lead land together or not at all.

import (
	"context"
	"errors"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// openDeal qualifies the lead into a contact with a deal and files the meeting
// task under that deal, so the deal shows the meeting. The retry of a lost
// answer carries the same Idempotency-Key and gets the first answer. A retry
// under another key finds the lead retired and opens nothing.
func (r *outcomeRun) openDeal(ctx context.Context) error {
	if !r.plan.openDeal {
		return nil
	}
	out, err := r.o.contacts.QualifyLead(ctx, ids.From[ids.LeadKind](ids.UUID(r.lead.Id)), contacts.PromoteLeadInput{
		Trigger: string(contacts.TriggerHumanQualify),
		Deal:    &contacts.QualifyDealInput{},
	})
	if err != nil {
		return err
	}
	if out.DealID == nil {
		return errors.New("homeoutcome: qualifying the lead opened no deal")
	}
	//nolint:staticcheck // ST1003: ContactId and DealId are the generated contract's spelling; renamed, the literal would not assign to it
	r.result.Opened = &struct {
		ContactId openapi_types.UUID `json:"contact_id"`
		DealId    openapi_types.UUID `json:"deal_id"`
	}{ContactId: openapi_types.UUID(out.Contact.Id), DealId: openapi_types.UUID(*out.DealID)}
	return r.fileTaskUnder(ctx, *out.DealID)
}

// fileTaskUnder adds the deal to the links of the row's task.
func (r *outcomeRun) fileTaskUnder(ctx context.Context, deal ids.UUID) error {
	if r.task == nil {
		return nil
	}
	if _, err := r.o.activities.RelinkActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(r.task.Id)), activities.RelinkActivityInput{
		EntityType: string(commonapi.ActivityLinkEntityTypeDeal), EntityID: deal,
	}); err != nil {
		return fmt.Errorf("homeoutcome: filing the meeting under the new deal: %w", err)
	}
	return nil
}
