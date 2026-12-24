// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// Narrowing the company page to one body of work.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// projectScope renders the body-of-work narrowing as one more WHERE term on
// the activity alias `a`, or nothing when the page is unscoped. Every
// activity-reading section goes through it — timeline, last touch, next
// steps, next meeting, the since-last-visit count — so the page cannot show
// one project's rows beside another project's date or task.
func (o AssembleOptions) projectScope(arg func(any) int) string {
	if o.ProjectID == nil {
		return ""
	}
	return " AND " + activities.ActivityWithinProject(arg(*o.ProjectID))
}

// partyScope narrows an activity read to the rows the draft's recipient is a
// party to (activities.ContactIsPartySQL), or nothing when no recipient is set.
func (o AssembleOptions) partyScope(arg func(any) int) string {
	if o.PartyContactID == nil {
		return ""
	}
	return " AND " + activities.ContactIsPartySQL(fmt.Sprintf("$%d", arg(*o.PartyContactID)))
}

// recipientTaskScope keeps the open tasks filed under the draft's recipient. A
// task has no parties, and one filed only on the company or a deal may be a
// colleague's matter.
func (o AssembleOptions) recipientTaskScope(arg func(any) int) string {
	if o.PartyContactID == nil {
		return ""
	}
	return fmt.Sprintf(` AND EXISTS (SELECT 1 FROM activity_link rl
		WHERE rl.activity_id = a.id AND rl.entity_type = 'contact' AND rl.contact_id = $%d)`, arg(*o.PartyContactID))
}

// admit gates the narrowing and reports it. The scope is a read of the
// project, checked before any section filters on it — and as the whole
// read's refusal, not a section's: a page narrowed to a project the caller
// may not see has no honest sections at all. The report beside it is what
// lets a surface say how much of the account the narrowing kept.
func (o AssembleOptions) admit(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, out *companiesapi.Company360) error {
	if o.ProjectID == nil {
		return nil
	}
	if err := activities.RequireProjectScope(ctx, tx, *o.ProjectID); err != nil {
		return err
	}
	scope, err := activities.ReadProjectScope(ctx, tx, *o.ProjectID, func(arg func(any) int) string {
		return activities.CompanyLinkedActivityExists(arg(companyID))
	})
	if err != nil {
		return err
	}
	wired := scope.Wire()
	out.Scope = &wired
	return nil
}
