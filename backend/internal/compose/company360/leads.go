// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

func (a *assembly) readLeads() error {
	data, page, err := a.svc.contacts.ListLeads(a.ctx, contacts.ListLeadsInput{
		CompanyID: &a.companyID, Limit: new(5),
	})
	if err != nil {
		return err
	}
	a.out.Leads = &commonapi.LeadListResponse{Data: data, Page: page.PageInfo()}
	return nil
}
