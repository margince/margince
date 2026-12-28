// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/employment"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// recipientContact is the contact behind one address, as far as the caller may read it.
type recipientContact struct {
	ID          ids.UUID `json:"id"`
	Name        string   `json:"name"`
	CompanyName *string  `json:"company_name"`
}

// recipientContactsSQL is a scheduled_send column: the readable live contacts
// behind the frozen recipients, keyed by address as the payload spells it.
func recipientContactsSQL(ctx context.Context, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "contact") {
		return "NULL::jsonb", nil
	}
	contactScope, err := auth.ScopeClauseFor(ctx, "contact", "c", arg)
	if err != nil {
		return "", err
	}
	company, err := recipientCompanySQL(ctx, arg)
	if err != nil {
		return "", err
	}
	return `(SELECT jsonb_object_agg(addressed.address,
	         jsonb_build_object('id', c.id, 'name', c.full_name, 'company_name', ` + company + `))
	  FROM jsonb_array_elements_text(COALESCE(NULLIF(scheduled_send.payload->'recipients', 'null'), '[]')) AS addressed(address)
	  JOIN contact_email ce ON ce.email = ` + correspondence.FoldSQL("addressed.address") + ` AND ce.archived_at IS NULL
	  JOIN contact c ON c.id = ce.contact_id AND c.archived_at IS NULL AND ` + orUnbounded(contactScope) + `)`, nil
}

// recipientCompanySQL names the current primary employer of contact c.
func recipientCompanySQL(ctx context.Context, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "relationship") || !auth.ReadGranted(ctx, "company") {
		return "NULL::text", nil
	}
	// Unrecorded, because a list without company names still answers.
	edgeCtx, err := auth.Unrecorded(ctx, "relationship", principal.ActionRead)
	if err != nil {
		return "", err
	}
	edgeScope, err := auth.EdgeReadScope(edgeCtx, "emp", arg)
	if err != nil {
		return "", err
	}
	companyScope, err := auth.ScopeClauseFor(ctx, "company", "co", arg)
	if err != nil {
		return "", err
	}
	return `(SELECT co.display_name FROM relationship emp
	    JOIN company co ON co.id = emp.company_id AND co.archived_at IS NULL AND ` + orUnbounded(companyScope) + `
	   WHERE emp.contact_id = c.id AND ` + employment.LiveCurrentPrimarySQL("emp") + ` AND ` + orUnbounded(edgeScope) + `)`, nil
}

// recipientContactsOnWire names the To line only. A blind copy named here
// would show beside the visible recipients.
func recipientContactsOnWire(row ScheduledSend) *[]commonapi.ScheduledSendRecipientContact {
	var out []commonapi.ScheduledSendRecipientContact
	for _, address := range ToRecipients(row.Recipients, row.Cc, row.Bcc) {
		held, ok := row.recipientContacts[address]
		if !ok {
			continue
		}
		entry := commonapi.ScheduledSendRecipientContact{Address: openapi_types.Email(address)}
		entry.Contact.Id = openapi_types.UUID(held.ID)
		entry.Contact.Name = held.Name
		entry.Contact.CompanyName = held.CompanyName
		out = append(out, entry)
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}
