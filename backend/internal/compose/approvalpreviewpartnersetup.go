// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

const operationSetUpPartner = "set_up_partner"

type partnerSetUpPreviewRequest struct {
	PartnerKinds      []string `json:"partner_kinds"`
	PartnerRole       *string  `json:"partner_role"`
	RelationshipStage *string  `json:"relationship_stage"`
	NextStep          *string  `json:"next_step"`
	NextStepDueAt     *string  `json:"next_step_due_at"`
	CompanyID         *string  `json:"company_id"`
	ApprovalID        *string  `json:"approval_id"`
}

// decodePartnerSetUpPreview reads an approval's edited payload by the tool's own
// rules: a closed set of members, the contract's vocabularies and a real date.
// An edit that adds a margin tier, or says what execution would refuse, is not
// a payload the preview may call ready.
func decodePartnerSetUpPreview(approval commonapi.Approval) (partnerSetUpPreviewRequest, bool, error) {
	var request partnerSetUpPreviewRequest
	args, err := commercialArguments(approval)
	if err != nil {
		return request, false, err
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return request, false, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return request, false, nil //nolint:nilerr // A malformed stored request is shown as incomplete.
	}
	if request.PartnerKinds == nil && request.PartnerRole != nil {
		if !companiesapi.SetUpPartnerRequestPartnerRole(*request.PartnerRole).Valid() {
			return request, false, nil
		}
		request.PartnerKinds = []string{*request.PartnerRole}
	}
	if len(request.PartnerKinds) == 0 {
		return request, false, nil
	}
	for _, kind := range request.PartnerKinds {
		if !commonapi.PartnerKind(kind).Valid() {
			return request, false, nil
		}
	}
	if due := request.NextStepDueAt; due != nil {
		if _, err := time.Parse(time.DateOnly, *due); err != nil {
			return request, false, nil //nolint:nilerr // A malformed stored due date is shown as incomplete.
		}
	}
	return request, true, nil
}

// partnerSetUpPreview shows the terms a program would start with. The margin
// tier is listed as an effect, because it is the part left for a human.
// The company's version does not move when a program is set up. So the preview
// asks the store whether one exists now, and a program set up while the
// approval waited makes it not ready.
func (r approvalPreviewReader) partnerSetUpPreview(ctx context.Context, approval commonapi.Approval, out *commonapi.ApprovalPreview) (*commonapi.ApprovalPreview, error) {
	out.Version, out.State = 2, previewIncompleteState
	if approval.TargetEntityId == nil || approval.TargetVersion == nil {
		return out, nil
	}
	request, valid, err := decodePartnerSetUpPreview(approval)
	if previewUnavailable(err) || (err == nil && !valid) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	company := ids.UUID(*approval.TargetEntityId)
	record, err := r.records.Read(ctx, datasource.EntityRef{Type: datasource.EntityCompany, ID: company})
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.CurrentVersion = new(int(record.Version))
	if record.Version != int64(*approval.TargetVersion) {
		out.State = previewStaleState
		return out, nil
	}
	err = contacts.NewStore(r.db).CheckPartnerSetUp(ctx, ids.From[ids.CompanyKind](company), request.RelationshipStage)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	details := []commonapi.ApprovalPreviewDetail{previewDetail("partner_kinds", strings.Join(request.PartnerKinds, ","))}
	for _, optional := range []struct {
		field string
		value *string
	}{
		{"partner_stage", request.RelationshipStage}, {"partner_next_step", request.NextStep}, {"partner_next_step_due_at", request.NextStepDueAt},
	} {
		if optional.value != nil {
			details = append(details, previewDetail(optional.field, *optional.value))
		}
	}
	out.Details, out.Effects, out.State = &details, &[]string{"partner_margin_tier_unset"}, previewReadyState
	return out, r.currentEvidence(ctx, approval, out)
}
