// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Contract request → store input mappings, in ONE place: the HTTP
// handlers and the SoR provider (the MCP surface's door) both decode the
// same crm.yaml shapes, and a defaulting rule that lived in only one of
// them would make the two surfaces silently disagree.

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	pipelinesapi "github.com/margince/margince/backend/internal/contracts/pipelines"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// RequiredFieldError maps to 422 on both surfaces.
type RequiredFieldError struct{ Field string }

func (e *RequiredFieldError) Error() string { return e.Field + " is required" }

// FieldFault names the missing required field, on every surface.
func (e *RequiredFieldError) FieldFault() (field, code, message string) {
	return e.Field, "required", e.Error()
}

// pathID asserts a contract path id as entity K's id — the widening
// point between the wire and the typed store surface (the route already
// names the entity, so the assertion lives here, not in the store).
func pathID[K ids.EntityKind](id commonapi.Id) ids.ID[K] {
	return ids.From[K](ids.UUID(id))
}

// idArg asserts an optional wire UUID (body field or query parameter)
// as entity K's id; nil stays nil.
func idArg[K ids.EntityKind](u *openapi_types.UUID) *ids.ID[K] {
	if u == nil {
		return nil
	}
	v := ids.From[K](ids.UUID(*u))
	return &v
}

// requireBodyID refuses a required non-pointer id the body simply omitted.
//
// The rule, the message and the wire shape live in ONE place for the whole tree
// (httperr.RequireBodyID) — eight modules need it, and eleven copies of the same
// three lines is eleven places for one refusal to be spelled differently. This
// stays as the module's local name for it because it is what converts the
// generated contract type: httperr deliberately does not import the contracts.
//
// RequiredFieldError is still the module's own error for a required non-id FIELD
// (a deal without a name, a line item without a description) — a different claim
// with a different reader.
func requireBodyID(field string, id openapi_types.UUID) error {
	return httperr.RequireBodyID(field, ids.UUID(id))
}

// advanceDealInput maps the advance body onto the store input.
//
// It exists so the guard sits in a mapping both transports could share rather
// than inside the HTTP handler. The MCP twin (advance_deal) is guarded at
// Registry.Invoke and the agent gate resolves this tool's tier before the handler
// runs, so `to_stage_id` has three readers — and one rule with three spellings is
// three chances for a caller to be told something different for one mistake.
func advanceDealInput(req dealsapi.AdvanceDealRequest, ifVersion *int64) (AdvanceDealInput, error) {
	// Unchecked, the zero UUID travels to the stage lookup, whose composite
	// WHERE matches nothing and answers a bare not-found — for a deal that is in
	// the URL and exists, sending the caller hunting for a stage it never named.
	if err := requireBodyID(advanceTargetField, req.ToStageId); err != nil {
		return AdvanceDealInput{}, err
	}
	in := AdvanceDealInput{
		BillingMonths: req.BillingMonths, ConfirmedBillingTotalMinor: req.ConfirmedBillingTotalMinor,
		ReferencesFromRequest:    true,
		ToStageID:                pathID[ids.StageKind](req.ToStageId),
		LostReason:               req.LostReason,
		LostReasonCode:           req.LostReasonCode,
		IfVersion:                ifVersion,
		WonWithoutContractDetail: req.WonWithoutContractDetail,
	}
	if req.WorkStartsOn != nil {
		in.WorkStartsOn = &req.WorkStartsOn.Time
	}
	if req.BillingModel != nil {
		in.BillingModel = new(string(*req.BillingModel))
	}
	if req.WonWithoutContractReason != nil {
		reason := string(*req.WonWithoutContractReason)
		in.WonWithoutContractReason = &reason
	}
	return in, nil
}

// moveDealPipelineInput maps the move-pipeline body onto the store input. The
// zero UUID would otherwise reach the lookups and answer a bare not-found.
func moveDealPipelineInput(req dealsapi.MoveDealPipelineRequest, ifVersion *int64) (MoveDealPipelineInput, error) {
	if err := requireBodyID(movePipelineField, req.PipelineId); err != nil {
		return MoveDealPipelineInput{}, err
	}
	return MoveDealPipelineInput{PipelineID: pathID[ids.PipelineKind](req.PipelineId), IfVersion: ifVersion}, nil
}

// stageCreateInput maps the create-stage body onto the store input. A stage
// without a pipeline has nowhere to be: unguarded, the zero UUID reaches the
// pipeline probe and answers not-found for a pipeline the caller never named.
func stageCreateInput(req pipelinesapi.CreateStageRequest) (CreateStageInput, error) {
	if err := requireBodyID("pipeline_id", req.PipelineId); err != nil {
		return CreateStageInput{}, err
	}
	in := CreateStageInput{
		PipelineID:     pathID[ids.PipelineKind](req.PipelineId),
		Name:           req.Name,
		Position:       req.Position,
		WinProbability: req.WinProbability,
	}
	if req.NameTranslations != nil {
		in.NameTranslations = labeltranslation.FromWire(req.NameTranslations)
	}
	if req.Semantic != nil {
		in.Semantic = string(*req.Semantic)
	}
	return in, nil
}

// DealCreationInput shares request admission between HTTP creation and approval review.
func DealCreationInput(req dealsapi.CreateDealRequest) (CreateDealInput, error) {
	return dealCreateInputAdmitting(req, false)
}

// Only declared human importers may stamp reserved source namespaces.
// The provider uses the ordinary mapper even when acting for an importer.
func dealCreateInputFromImporter(req dealsapi.CreateDealRequest) (CreateDealInput, error) {
	return dealCreateInputAdmitting(req, true)
}

func dealCreateInputAdmitting(req dealsapi.CreateDealRequest, importer bool) (CreateDealInput, error) {
	name, err := httperr.RequireNonBlank("name", req.Name)
	if err != nil {
		return CreateDealInput{}, err
	}
	req.Name = name
	source, err := httperr.RequireNonBlank("source", req.Source)
	if err != nil {
		return CreateDealInput{}, err
	}
	req.Source = source
	// Provenance first, and before the structural checks below: a caller writing
	// the importer's namespace is claiming to BE the importer, and that is refused
	// on the attempt rather than only on an otherwise-complete body. Answering
	// "pipeline_id is required" to a forged-provenance write would tell the caller
	// how to make the forgery land.
	if err := provenance.RefuseWireAdmitting(req.Source, req.SourceSystem, importer); err != nil {
		return CreateDealInput{}, err
	}
	if err := provenance.AdmitRecordSource(req.Source); err != nil {
		return CreateDealInput{}, err
	}
	author, err := storekit.AdmitSourceAuthor(req.SourceAuthorId, req.SourceAuthorName, req.SourceSystem, importer)
	if err != nil {
		return CreateDealInput{}, err
	}
	if err := provenance.AdmitSourceID(req.SourceSystem, req.SourceId); err != nil {
		return CreateDealInput{}, err
	}
	// A deal is born INTO a stage of a pipeline, and neither is defaultable here:
	// which pipeline a workspace means is a config question, and guessing would
	// file deals somewhere nobody chose. Unchecked, both zero UUIDs travel to
	// ensureOpenBirthStage, whose composite lookup answers a bare ErrNotFound
	// naming neither.
	if err := requireBodyID("pipeline_id", req.PipelineId); err != nil {
		return CreateDealInput{}, err
	}
	if err := requireBodyID("stage_id", req.StageId); err != nil {
		return CreateDealInput{}, err
	}
	in := CreateDealInput{
		ReferencesFromRequest: true,
		Name:                  req.Name,
		AmountMinor:           req.AmountMinor,
		ExpectedArrMinor:      req.ExpectedArrMinor,
		Currency:              req.Currency,
		PipelineID:            pathID[ids.PipelineKind](req.PipelineId),
		StageID:               pathID[ids.StageKind](req.StageId),
		Source:                req.Source,
		SourceSystem:          req.SourceSystem,
		SourceID:              req.SourceId,
		Author:                author,
		CompanyID:             idArg[ids.CompanyKind](req.CompanyId),
		PartnerCompanyID:      idArg[ids.CompanyKind](req.PartnerCompanyId),
		ProjectID:             idArg[ids.ProjectKind](req.ProjectId),
		OwnerID:               idArg[ids.UserKind](req.OwnerId),
		CustomFields:          req.AdditionalProperties,
	}
	if req.PartnerAttribution != nil {
		attribution := string(*req.PartnerAttribution)
		in.PartnerAttribution = &attribution
	}
	in.Description = req.Description
	if req.CommercialMotion != nil {
		motion := string(*req.CommercialMotion)
		in.CommercialMotion = &motion
	}
	if req.Priority != nil {
		priority := string(*req.Priority)
		in.Priority = &priority
	}
	in.AcquisitionSource = req.AcquisitionSource
	if req.WorkStartsOn != nil {
		in.WorkStartsOn = &req.WorkStartsOn.Time
	}
	if req.ExpectedCloseDate != nil {
		in.ExpectedClose = &req.ExpectedCloseDate.Time
	}
	return in, nil
}

// refuseClosingFields answers the first closing field a patch carries.
func refuseClosingFields(req dealsapi.UpdateDealRequest) error {
	switch {
	case req.Status != nil:
		//nolint:goconst // a wire field name; filterStatus names a query parameter, a different vocabulary
		return &ClosingViaPatchError{Field: "status"}
	case req.LostReason != nil:
		return &ClosingViaPatchError{Field: "lost_reason"}
	case req.FxRateToBase != nil:
		return &ClosingViaPatchError{Field: "fx_rate_to_base"}
	case req.FxRateDate != nil:
		return &ClosingViaPatchError{Field: "fx_rate_date"}
	}
	return nil
}

func dealUpdateInput(req dealsapi.UpdateDealRequest, ifVersion *int64) UpdateDealInput {
	in := UpdateDealInput{
		BillingMonths: req.BillingMonths, ConfirmedBillingTotalMinor: req.ConfirmedBillingTotalMinor,
		Name:             req.Name,
		AmountMinor:      req.AmountMinor,
		ExpectedArrMinor: req.ExpectedArrMinor,
		Currency:         req.Currency,
		CompanyID:        idArg[ids.CompanyKind](req.CompanyId),
		ProjectID:        idArg[ids.ProjectKind](req.ProjectId),
		OwnerID:          idArg[ids.UserKind](req.OwnerId),
		PartnerCompanyID: idArg[ids.CompanyKind](req.PartnerCompanyId),
		IfVersion:        ifVersion,
		CustomFields:     req.AdditionalProperties,
	}
	if req.BillingModel != nil {
		model := string(*req.BillingModel)
		in.BillingModel = &model
	}
	if req.PartnerAttribution != nil {
		attribution := string(*req.PartnerAttribution)
		in.PartnerAttribution = &attribution
	}
	if req.WorkStartsOn != nil {
		in.WorkStartsOn = &req.WorkStartsOn.Time
	}
	if req.ExpectedCloseDate != nil {
		in.ExpectedClose = &req.ExpectedCloseDate.Time
	}
	in.Description = req.Description
	if req.CommercialMotion != nil {
		motion := string(*req.CommercialMotion)
		in.CommercialMotion = &motion
	}
	if req.Priority != nil {
		priority := string(*req.Priority)
		in.Priority = &priority
	}
	in.AcquisitionSource = req.AcquisitionSource
	in.WinProbability = req.WinProbability
	if req.WaitUntil != nil {
		in.WaitUntil = &req.WaitUntil.Time
	}
	return in
}
