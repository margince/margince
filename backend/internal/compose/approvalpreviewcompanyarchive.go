// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (r approvalPreviewReader) archiveChildDetails(ctx context.Context, kind string, raw json.RawMessage) ([]commonapi.ApprovalPreviewDetail, error) {
	if kind == string(recordTypeContact) {
		return contactArchiveDetails(raw)
	}
	var company companiesapi.Company
	if err := json.Unmarshal(raw, &company); err != nil {
		return nil, err
	}
	if company.Domains == nil || company.RelationshipTypes == nil {
		return nil, apperrors.ErrInvalidArgument
	}
	var out []commonapi.ApprovalPreviewDetail
	for _, domain := range *company.Domains {
		out = append(out, previewDetail("archive_domain", domain.Domain))
	}
	for _, relation := range *company.RelationshipTypes {
		out = append(out, previewDetail("archive_company_type", string(relation)))
		if relation == companiesapi.CompanyRelationshipTypes(recordTypePartner) {
			if _, err := contacts.NewStore(r.db).GetPartner(ctx, ids.From[ids.CompanyKind](ids.UUID(company.Id))); err != nil {
				return nil, err
			}
			out = append(out, previewDetail("archive_partner", company.DisplayName))
		}
	}
	return out, nil
}
