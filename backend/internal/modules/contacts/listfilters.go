// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// What an enumeration of this module's records may be narrowed by.
//
// The NAMES are not authored here. They are the contract's own list-operation
// parameters, which `backend/tools/gen-recordfields` reads off crm.yaml for the
// agent surface to publish; what this file adds is the half the contract cannot
// know — which of them this store can actually answer, and the field each one
// narrows. The composition root publishes the intersection, so a filter
// declared by the contract and answered by no store is offered by neither.
//
// A contract parameter absent below is absent on purpose, and absent is not
// the same as unanswerable. What this set decides is narrower than what a store
// can answer: which names a TOOL publishes. Every one of them is rendered into
// the tool listing each step of a run re-sends, so growing it is the
// catalog-budget decision, not something a store learning to bind one more
// filter settles on its own.
//
// `tag` and `domain` narrow through link predicates over rows this module holds
// in another table rather than through a column of its own, which is why they
// read as store detail rather than as filters. A caller cannot see the
// difference, and it is not one the vocabulary makes: what a name has to be is
// answerable, not cheap to answer. `min_score` is a threshold rather than an
// equality match, and the only one here — it is why the binding set spells a
// number at all.

import (
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

const filterExtensionRelationshipType = "extension_relationship_type"

// The filter names this module answers, spelled once each. They are wire names
// — a caller's query parameter — which is why they are not the column
// constants they happen to match today.
const (
	filterOwnerID          = "owner_id"
	filterRelationshipType = "relationship_type"
	filterStatus           = "status"
	filterTag              = "tag_id"
	filterFromContact      = "from_contact_id"
	filterTagMode          = "tag_mode"
	filterDomain           = "domain"
	filterMinScore         = "min_score"
	filterPartnerRole      = "partner_role"
	filterPartnerKind      = "partner_kind"
	filterPartnerStage     = "partner_stage"
	filterStageMeaning     = "stage_meaning"
	// filterPartnerStageMeaning is the company list's spelling: on a company
	// the stage is the partner programme's, so the word says so.
	filterPartnerStageMeaning = "partner_stage_meaning"
	filterCertStatus          = "cert_status"
	filterCompanyID           = "company_id"
	filterOwnerTeamID         = "owner_team_id"
	filterUnassigned          = "unassigned"
	filterSharedWithMe        = "shared_with_me"
	filterIncludeArchived     = "include_archived"
	filterSort                = "sort"
	filterCapturedByKind      = "captured_by_kind"
	filterAiWritten           = "ai_written"
	filterIndustry            = "industry"
	filterSizeBand            = "size_band"
	filterDormancy            = "dormancy"
	filterSource              = "source"
	filterLeadFlow            = "lead_flow"
	filterOrigin              = "origin"
	filterSLAState            = "sla_state"
	filterListID              = "list_id"
	filterIncludeAnchor       = "include_anchor"
	filterSourceSystem        = "source_system"
	filterSourceID            = "source_id"
	filterRelationshipMark    = "relationship_mark"
	filterEmployees           = "with_employees"
	filterSalutation          = "salutation"
	filterPartnerAccepted     = "partner_accepted"
	filterRelatedTo           = "related_to"
	filterColleagueTest       = "colleague_test"
)

var contactListFilters = storekit.FilterSet[ListContactsInput]{
	filterEmployees:  storekit.FilterFlag(func(in *ListContactsInput, v *bool) { in.WithEmployees = *v }),
	filterSalutation: storekit.FilterWord(func(in *ListContactsInput, v *string) { in.Salutation = v }),
	filterListID: storekit.FilterID(func(in *ListContactsInput, id *ids.ID[ids.ListKind]) {
		member := id.UUID
		in.MemberOf = &member
	}),
	filterOwnerID:          storekit.FilterID(func(in *ListContactsInput, id *ids.UserID) { in.OwnerID = id }),
	filterOwnerTeamID:      storekit.FilterID(func(in *ListContactsInput, id *ids.TeamID) { in.OwnerTeamID = id }),
	filterUnassigned:       storekit.FilterFlag(func(in *ListContactsInput, v *bool) { in.Unassigned = v }),
	filterSharedWithMe:     storekit.FilterFlag(func(in *ListContactsInput, v *bool) { in.SharedWithMe = v }),
	filterCompanyID:        storekit.FilterID(func(in *ListContactsInput, id *ids.CompanyID) { in.CompanyID = id }),
	filterRelatedTo:        storekit.FilterID(func(in *ListContactsInput, id *ids.ContactID) { in.RelatedTo = id }),
	filterIncludeArchived:  storekit.FilterFlag(func(in *ListContactsInput, v *bool) { in.IncludeArchived = *v }),
	filterSort:             storekit.FilterWord(func(in *ListContactsInput, v *string) { in.Sort = v }),
	filterCapturedByKind:   storekit.FilterWord(func(in *ListContactsInput, v *string) { in.CapturedByKind = v }),
	filterAiWritten:        storekit.FilterFlag(func(in *ListContactsInput, v *bool) { in.AiWritten = v }),
	filterRelationshipMark: storekit.FilterWord(func(in *ListContactsInput, v *string) { in.RelationshipMark = v }),
	filterTag:              storekit.FilterIDList[ids.TagKind](func(in *ListContactsInput, v []ids.UUID) { in.TagIDs = v }),
	filterTagMode: storekit.FilterWord(func(in *ListContactsInput, v *string) {
		in.TagMode = tagModeOrDefault(v)
	}),
}

var companyListFilters = storekit.FilterSet[ListCompaniesInput]{
	filterListID: storekit.FilterID(func(in *ListCompaniesInput, id *ids.ID[ids.ListKind]) {
		member := id.UUID
		in.MemberOf = &member
	}),
	filterOwnerTeamID:     storekit.FilterID(func(in *ListCompaniesInput, id *ids.TeamID) { in.OwnerTeamID = id }),
	filterUnassigned:      storekit.FilterFlag(func(in *ListCompaniesInput, v *bool) { in.Unassigned = v }),
	filterIncludeArchived: storekit.FilterFlag(func(in *ListCompaniesInput, v *bool) { in.IncludeArchived = *v }),
	filterIncludeAnchor:   storekit.FilterFlag(func(in *ListCompaniesInput, v *bool) { in.IncludeAnchor = *v }),
	filterSort:            storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Sort = v }),
	filterCapturedByKind:  storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.CapturedByKind = v }),
	filterAiWritten:       storekit.FilterFlag(func(in *ListCompaniesInput, v *bool) { in.AiWritten = v }),
	filterIndustry:        storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Industry = v }),
	filterSizeBand:        storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.SizeBand = v }),
	filterDomain:          storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Domain = v }),
	filterStatus:          storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Status = OneStatus(v) }),
	filterOwnerID:         storekit.FilterID(func(in *ListCompaniesInput, id *ids.UserID) { in.OwnerID = id }),
	filterRelationshipType: storekit.FilterWord(
		func(in *ListCompaniesInput, v *string) { in.RelationshipType = v }),
	filterExtensionRelationshipType: storekit.FilterWord(
		func(in *ListCompaniesInput, v *string) { in.ExtensionRelationshipType = v }),
	filterSourceSystem: storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.SourceSystem = v }),
	filterSourceID:     storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.SourceID = v }),
	filterTag:          storekit.FilterIDList[ids.TagKind](func(in *ListCompaniesInput, v []ids.UUID) { in.TagIDs = v }),
	filterTagMode: storekit.FilterWord(func(in *ListCompaniesInput, v *string) {
		in.TagMode = tagModeOrDefault(v)
	}),
	filterPartnerKind:         storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Partner.Kind = v }),
	filterPartnerStage:        storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Partner.Stage = v }),
	filterPartnerStageMeaning: storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Partner.Meaning = v }),
	filterDormancy:            storekit.FilterWord(func(in *ListCompaniesInput, v *string) { in.Dormancy = v }),
}

// Partner lists by kind, stage, stage meaning and certification, the dials GET
// /partners publishes. There is no text index behind a partner, so these are
// the whole vocabulary rather than a narrowing of a broader search.
var partnerListFilters = storekit.FilterSet[ListPartnersInput]{
	filterPartnerKind: storekit.FilterWord(func(in *ListPartnersInput, v *string) { in.PartnerKind = v }),
	filterPartnerRole: storekit.FilterWord(func(in *ListPartnersInput, v *string) {
		if in.PartnerKind == nil {
			in.PartnerKind = v
		}
	}),
	partnerFieldStage:  storekit.FilterWord(func(in *ListPartnersInput, v *string) { in.RelationshipStage = v }),
	filterStageMeaning: storekit.FilterWord(func(in *ListPartnersInput, v *string) { in.StageMeaning = v }),
	filterCertStatus:   storekit.FilterWord(func(in *ListPartnersInput, v *string) { in.CertStatus = v }),
	filterSort:         storekit.FilterWord(func(in *ListPartnersInput, v *string) { in.Sort = v }),
}

var leadListFilters = storekit.FilterSet[ListLeadsInput]{
	filterSalutation: storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.Salutation = v }),
	filterListID: storekit.FilterID(func(in *ListLeadsInput, id *ids.ID[ids.ListKind]) {
		member := id.UUID
		in.MemberOf = &member
	}),
	filterOwnerTeamID:     storekit.FilterID(func(in *ListLeadsInput, id *ids.TeamID) { in.OwnerTeamID = id }),
	filterUnassigned:      storekit.FilterFlag(func(in *ListLeadsInput, v *bool) { in.Unassigned = v }),
	filterIncludeArchived: storekit.FilterFlag(func(in *ListLeadsInput, v *bool) { in.IncludeArchived = *v }),
	filterSort:            storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.Sort = v }),
	filterCapturedByKind:  storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.CapturedByKind = v }),
	filterAiWritten:       storekit.FilterFlag(func(in *ListLeadsInput, v *bool) { in.AiWritten = v }),
	filterSource:          storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.Source = v }),
	filterLeadFlow:        storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.LeadFlow = v }),
	filterOrigin:          storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.Origin = v }),
	filterSLAState: storekit.FilterWord(func(in *ListLeadsInput, v *string) {
		state := leadsapi.ListLeadsParamsSlaState(*v)
		in.SLAState = &state
	}),
	filterMinScore:      storekit.FilterNumber(func(in *ListLeadsInput, v *int) { in.MinScore = v }),
	filterColleagueTest: storekit.FilterFlag(func(in *ListLeadsInput, v *bool) { in.ColleagueTest = v }),
	filterOwnerID:       storekit.FilterID(func(in *ListLeadsInput, id *ids.UserID) { in.OwnerID = id }),
	filterStatus:        storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.Status = v }),
	filterTag:           storekit.FilterIDList[ids.TagKind](func(in *ListLeadsInput, v []ids.UUID) { in.TagIDs = v }),
	filterTagMode: storekit.FilterWord(func(in *ListLeadsInput, v *string) {
		in.TagMode = tagModeOrDefault(v)
	}),
	filterFromContact:     storekit.FilterID(func(in *ListLeadsInput, id *ids.ContactID) { in.FromContactID = id }),
	filterCompanyID:       storekit.FilterID(func(in *ListLeadsInput, id *ids.CompanyID) { in.CompanyID = id }),
	filterIndustry:        storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.CompanyFacts.Industry = v }),
	filterCountry:         storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.CompanyFacts.Country = v }),
	filterSizeBand:        storekit.FilterWord(func(in *ListLeadsInput, v *string) { in.CompanyFacts.SizeBand = v }),
	leadPartnerField:      storekit.FilterID(func(in *ListLeadsInput, id *ids.CompanyID) { in.Partner.CompanyID = id }),
	filterPartnerAccepted: storekit.FilterFlag(func(in *ListLeadsInput, v *bool) { in.Partner.Accepted = v }),
}

// ListFilters names what SearchEntity can narrow one entity type by. An entity
// type this module lists by nothing answers an empty vocabulary rather than
// nil, so a caller reads "no filters here" instead of "no such record type".
func (p *Provider) ListFilters(t datasource.EntityType) []string {
	switch t {
	case datasource.EntityContact:
		return append(contactListFilters.Names(), datasource.CustomFieldPrefix)
	case datasource.EntityCompany:
		return append(companyListFilters.Names(), datasource.CustomFieldPrefix)
	case datasource.EntityLead:
		return append(leadListFilters.Names(), datasource.CustomFieldPrefix)
	case datasource.EntityPartner:
		return partnerListFilters.Names()
	default:
		return nil
	}
}

// tagModeOrDefault reads a stored mode, falling back to `any`.
//
// A saved view is not a request: it has no caller to refuse to, and a view
// that stopped opening because somebody hand-edited its mode would be worse
// than one that opens on the contract's own default.
func tagModeOrDefault(raw *string) storekit.TagMode {
	mode, err := storekit.ParseTagMode(raw)
	if err != nil {
		return storekit.TagModeAny
	}
	return mode
}
