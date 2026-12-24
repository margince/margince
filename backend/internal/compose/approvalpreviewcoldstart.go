// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

func (r approvalPreviewReader) coldStartPreview(ctx context.Context, approval commonapi.Approval, out *commonapi.ApprovalPreview) (*commonapi.ApprovalPreview, error) {
	out.Version, out.State = 2, previewIncompleteState
	raw, err := json.Marshal(approval.ProposedChange)
	if err != nil {
		return nil, err
	}
	source, fields, err := contacts.UnmarshalColdStartFields(raw)
	if err != nil || source == "" || len(fields) == 0 {
		return out, nil //nolint:nilerr // Invalid stored proposal fields are represented by an incomplete preview.
	}
	plan, err := contacts.NewStore(r.db).PreviewColdStart(ctx, contacts.ApplyColdStartProfileInput{SourceURL: source, Fields: fields})
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	details := []commonapi.ApprovalPreviewDetail{previewLinkDetail("read_source_url", source)}
	effects := []string{"apply_company_read"}
	if plan.QueuesVATCheck {
		effects = append(effects, "queue_vat_check")
	}
	if plan.Creates {
		details = append(details, previewDetail("display_name", plan.Name), previewDetail("creation_primary_domain", plan.Domain))
		effects = append(effects, "create_company_record")
	} else {
		target, err := r.referenceValue(ctx, refColCompany, plan.Read.Company.Id.String())
		if previewUnavailable(err) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		details = append(details, commonapi.ApprovalPreviewDetail{Field: refColCompany, Value: target})
		if plan.Read.Company.Version == nil {
			return out, nil
		}
		out.CurrentVersion = new(int(*plan.Read.Company.Version))
	}
	details, effects, err = r.coldStartDuplicate(ctx, plan, details, effects)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, column := range plan.Read.Columns {
		out.Changes = append(out.Changes, commonapi.ApprovalPreviewChange{Field: column.Field, Before: readPreviewText(column.Before), After: readPreviewText(column.After)})
	}
	details = append(details, companyReadEvidenceDetails(plan.Read.Profiles, "read_profile_field")...)
	out.Details, out.Effects, out.State = &details, &effects, previewReadyState
	return out, nil
}

func (r approvalPreviewReader) coldStartDuplicate(ctx context.Context, plan contacts.ColdStartPreview, details []commonapi.ApprovalPreviewDetail, effects []string) ([]commonapi.ApprovalPreviewDetail, []string, error) {
	if plan.ReviewCompanyID != nil {
		duplicate, err := r.referenceValue(ctx, refColCompany, plan.ReviewCompanyID.String())
		if previewUnavailable(err) {
			return details, effects, err
		}
		if err != nil {
			return details, effects, err
		}
		details = append(details, commonapi.ApprovalPreviewDetail{Field: previewCreationDuplicate, Value: duplicate})
		effects = append(effects, "queue_duplicate_review")
	}
	return details, effects, nil
}
