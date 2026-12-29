// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Contract request → store input, and store row → contract response, for
// relationship edges — in ONE place, because two surfaces now decode these
// shapes: the HTTP handlers and the SoR provider the MCP tool surface comes
// through. While the mapping was inline in the handler there was only one
// caller and one place to be wrong; there are two now, and a defaulting rule in
// only one of them makes the surfaces silently disagree.
//
// Extracting it found a defect that had been live on the REST path the whole
// time: the create handler never read `project_id`, and the response never
// rendered it. So `POST /v1/relationships` with kind=project_stakeholder — a
// member of the contract's own kind enum — lost its project endpoint on the way
// in and died on rel_project_stakeholder_shape, blaming a pair the caller had
// supplied. Copying that into the provider would have shipped it twice.

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	relationshipsapi "github.com/margince/margince/backend/internal/contracts/relationships"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// The wire names of the two nullable dates a patch may clear.
const (
	wireStartedAt = "started_at"
	wireEndedAt   = "ended_at"
)

// relationshipCreateInput maps the contract create body onto the store input.
// Every endpoint the body declares travels, including project_id: which pair a
// kind needs is the rel_*_shape CHECKs' rule, and dropping a field here turns
// their refusal into a lie about what the caller sent.
func relationshipCreateInput(req relationshipsapi.CreateRelationshipRequest) (CreateRelationshipInput, error) {
	if err := refuseUnknownEmploymentStatus(req.EmploymentStatus); err != nil {
		return CreateRelationshipInput{}, err
	}
	source, err := httperr.RequireNonBlank("source", req.Source)
	if err != nil {
		return CreateRelationshipInput{}, err
	}
	in := CreateRelationshipInput{
		ReferencesFromRequest: true,
		Kind:                  string(req.Kind),
		Role:                  req.Role,
		Source:                source,
		// Passed through as the pointer, not collapsed to a bool: the store
		// decides the flag only for a caller who omitted it, and an omitted
		// field and an explicit false are different requests.
		IsCurrentPrimary:      req.IsCurrentPrimary,
		EmploymentStatus:      enumArg(req.EmploymentStatus),
		StartedPrecision:      enumArg(req.StartedPrecision),
		EndedPrecision:        enumArg(req.EndedPrecision),
		ContactID:             idArg[ids.ContactKind](req.ContactId),
		CompanyID:             idArg[ids.CompanyKind](req.CompanyId),
		CounterpartyCompanyID: idArg[ids.CompanyKind](req.CounterpartyCompanyId),
		CounterpartyContactID: idArg[ids.ContactKind](req.CounterpartyContactId),
		DealID:                idArg[ids.DealKind](req.DealId),
		ProjectID:             idArg[ids.ProjectKind](req.ProjectId),
	}
	// The two dates are wire DATES and store timestamps, so each needs its
	// Time lifted out; a nil date stays nil, which the store reads as "not
	// stated" rather than as the zero instant.
	if req.StartedAt != nil {
		in.StartedAt = &req.StartedAt.Time
	}
	if req.EndedAt != nil {
		in.EndedAt = &req.EndedAt.Time
	}
	return in, nil
}

// relationshipUpdateInput maps the contract patch onto the store input. The
// patch carries no endpoints at all — an edge's ends are what it IS, so moving
// one is a new edge and an archive, never an update — which is why this takes
// the version pin the create mapper has no use for.
func relationshipUpdateInput(req relationshipsapi.UpdateRelationshipRequest, ifVersion *int64, cleared []string) (UpdateRelationshipInput, error) {
	if err := refuseUnknownEmploymentStatus(req.EmploymentStatus); err != nil {
		return UpdateRelationshipInput{}, err
	}
	in := UpdateRelationshipInput{
		Role:             req.Role,
		IsCurrentPrimary: req.IsCurrentPrimary,
		EmploymentStatus: enumArg(req.EmploymentStatus),
		StartedPrecision: enumArg(req.StartedPrecision),
		EndedPrecision:   enumArg(req.EndedPrecision),
		IfVersion:        ifVersion,
		ClearStartedAt:   req.ClearStartedAt != nil && *req.ClearStartedAt,
		ClearEndedAt:     req.ClearEndedAt != nil && *req.ClearEndedAt,
	}
	if req.StartedAt != nil {
		in.StartedAt = &req.StartedAt.Time
	}
	if req.EndedAt != nil {
		in.EndedAt = &req.EndedAt.Time
	}
	// A role with nothing visible in it is a cleared role, not an empty title.
	if in.Role != nil && !values.HasVisibleText(*in.Role) {
		in.Role, in.ClearRole = nil, true
	}
	for _, field := range cleared {
		switch field {
		case fieldRole:
			in.ClearRole = true
		case wireStartedAt:
			in.ClearStartedAt = true
		case wireEndedAt:
			in.ClearEndedAt = true
		default:
			return UpdateRelationshipInput{}, &storekit.NotClearableError{Field: field}
		}
	}
	return in, nil
}

// wireRelationship renders one edge for the wire. Every endpoint column the row
// holds is rendered, project_id included: an edge that read back without the
// endpoint that defines it left both surfaces describing a
// project_stakeholder seat that named no project.
func wireRelationship(rel relationshipRow) commonapi.Relationship {
	out := commonapi.Relationship{
		Id:         openapi_types.UUID(rel.ID),
		Kind:       commonapi.RelationshipKind(rel.Kind),
		Source:     rel.Source,
		CapturedBy: &rel.CapturedBy,
		CreatedAt:  rel.CreatedAt,
		UpdatedAt:  rel.UpdatedAt,
		ArchivedAt: rel.ArchivedAt,
		Role:       rel.Role,
		CanArchive: rel.CanArchive,
		CanUpdate:  rel.CanUpdate,
	}
	version := commonapi.RowVersion(rel.Version)
	out.Version = &version
	out.IsCurrentPrimary = &rel.IsCurrentPrimary
	out.EmploymentStatus = wireEnum[commonapi.RelationshipEmploymentStatus](rel.EmploymentStatus)
	out.StartedPrecision = wireEnum[commonapi.RelationshipStartedPrecision](rel.StartedPrecision)
	out.EndedPrecision = wireEnum[commonapi.RelationshipEndedPrecision](rel.EndedPrecision)
	out.ContactId = (*openapi_types.UUID)(untypedPtr(rel.ContactID))
	out.CompanyId = (*openapi_types.UUID)(untypedPtr(rel.CompanyID))
	out.CounterpartyCompanyId = (*openapi_types.UUID)(untypedPtr(rel.CounterpartyCompanyID))
	out.CounterpartyContactId = (*openapi_types.UUID)(untypedPtr(rel.CounterpartyContact))
	out.DealId = (*openapi_types.UUID)(untypedPtr(rel.DealID))
	out.ProjectId = (*openapi_types.UUID)(untypedPtr(rel.ProjectID))
	if rel.StartedAt != nil {
		out.StartedAt = &openapi_types.Date{Time: *rel.StartedAt}
	}
	if rel.EndedAt != nil {
		out.EndedAt = &openapi_types.Date{Time: *rel.EndedAt}
	}
	return out
}

// The database constraint validates stored enums; preserve an omitted assertion.
func wireEnum[T ~string](value *string) *T {
	if value == nil {
		return nil
	}
	out := T(*value)
	return &out
}

func refuseUnknownEmploymentStatus[T interface {
	~string
	Valid() bool
}](status *T) error {
	if status != nil && !(*status).Valid() {
		return &EmploymentImportError{Field: employmentStatusField, Message: "Choose current or former, or omit employment_status when no further status is known."}
	}
	return nil
}
