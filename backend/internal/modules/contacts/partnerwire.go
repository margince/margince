// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// How a partner row meets the wire: the kinds and their deprecated single
// role, the stage's label and meaning, and the activation stamp.

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// wirePartner maps the row and withholds nothing. wirePartners applies the
// role's masks around it, and a read reaches for that. A record mapped here
// alone carries the margin tier a masked seat may not have.
func wirePartner(p partnerRow, stages map[string]partnerStageFacts) commonapi.Partner {
	out := commonapi.Partner{
		CompanyId:  openapi_types.UUID(p.CompanyID.UUID),
		CertStatus: commonapi.PartnerCertStatus(p.CertStatus),
		CreatedAt:  p.CreatedAt,
		UpdatedAt:  p.UpdatedAt,
		ArchivedAt: p.ArchivedAt,
	}
	version := commonapi.RowVersion(p.Version)
	out.Version = &version
	kinds := make([]commonapi.PartnerKind, 0, len(p.PartnerKinds))
	for _, kind := range p.PartnerKinds {
		kinds = append(kinds, commonapi.PartnerKind(kind))
	}
	out.PartnerKinds = &kinds
	if role := legacyPartnerRole(p.PartnerKinds); role != nil {
		legacy := commonapi.PartnerPartnerRole(*role)
		out.PartnerRole = &legacy
	}
	if p.MarginTier != nil {
		tier := commonapi.PartnerMarginTier(*p.MarginTier)
		out.MarginTier = &tier
	}
	out.RelationshipStage = &p.RelationshipStage
	if facts, ok := stages[p.RelationshipStage]; ok {
		out.StageLabel, out.StageLabelKey, out.StageMeaning = &facts.label, facts.labelKey, &facts.meaning
	}
	wirePartnerActivation(&out, p.Activation)
	out.NextStep = p.NextStep
	if p.NextStepDueAt != nil {
		out.NextStepDueAt = &openapi_types.Date{Time: *p.NextStepDueAt}
	}
	if p.ServedSegments != nil {
		segments := p.ServedSegments
		out.ServedSegments = &segments
	}
	metrics := commonapi.PartnerGateMetrics{CertifiedStaff: new(int32(p.CertifiedStaff))}
	if p.RetentionRate != nil {
		metrics.RetentionRate = new(int32(*p.RetentionRate))
	}
	out.GateMetrics = &metrics
	return out
}

// wirePartnerActivation copies the activation stamp onto the record.
func wirePartnerActivation(out *commonapi.Partner, a partnerActivation) {
	out.ActivatedAt, out.ActivatedBy = a.At, a.By
	if a.Basis != nil {
		basis := commonapi.PartnerActivationBasis(*a.Basis)
		out.ActivationBasis = &basis
	}
	if a.LeadID != nil {
		lead := openapi_types.UUID(*a.LeadID)
		out.ActivationLeadId = &lead
	}
	if a.DealID != nil {
		deal := openapi_types.UUID(*a.DealID)
		out.ActivationDealId = &deal
	}
}
