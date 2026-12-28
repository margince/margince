// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// uuidArgs widens a repeated uuid query parameter to the store's own shape.
// An absent parameter and an empty list are the same thing: no filter.
//
// A twin of the contacts module's own — a module never imports a sibling, and a
// four-line widening is not worth a platform seam of its own.
func uuidArgs(in *[]openapi_types.UUID) []ids.UUID {
	if in == nil {
		return nil
	}
	out := make([]ids.UUID, 0, len(*in))
	for _, v := range *in {
		out = append(out, ids.UUID(v))
	}
	return out
}

// dayArg widens an optional contract date to the store's calendar day.
func dayArg(day *openapi_types.Date) *time.Time {
	if day == nil {
		return nil
	}
	return &day.Time
}

// ListDeals implements GET /deals.
func (h Handlers) ListDeals(w http.ResponseWriter, r *http.Request, params dealsapi.ListDealsParams) {
	in := ListDealsInput{
		Cursor:          params.Cursor,
		Offset:          params.Offset,
		Limit:           params.Limit,
		IncludeArchived: params.IncludeArchived != nil && *params.IncludeArchived,
		Sort:            params.Sort,
		Query:           params.Q,
		CustomFilters:   httperr.CustomFieldFilters(r),
		TagIDs:          uuidArgs(params.TagId),
	}
	mode, err := storekit.ParseTagMode((*string)(params.TagMode))
	if err != nil {
		httperr.Write(w, r, httperr.Validation("tag_mode", "invalid", err.Error()))
		return
	}
	in.TagMode = mode
	in.PipelineID = idArg[ids.PipelineKind](params.PipelineId)
	in.StageID = idArg[ids.StageKind](params.StageId)
	in.OwnerID = idArg[ids.UserKind](params.OwnerId)
	in.OwnerTeamID = idArg[ids.TeamKind](params.OwnerTeamId)
	in.Unassigned = params.Unassigned
	in.CompanyID = idArg[ids.CompanyKind](params.CompanyId)
	in.ProjectID = idArg[ids.ProjectKind](params.ProjectId)
	in.PartnerCompanyID = idArg[ids.CompanyKind](params.PartnerCompanyId)
	in.PartnerSourced = params.PartnerSourced
	if params.PartnerAttribution != nil {
		a := string(*params.PartnerAttribution)
		in.PartnerAttribution = &a
	}
	in.Stalled = params.Stalled
	if params.Status != nil {
		s := string(*params.Status)
		in.Status = &s
	}
	if params.CommercialMotion != nil {
		motion := string(*params.CommercialMotion)
		in.CommercialMotion = &motion
	}
	if params.Priority != nil {
		priority := string(*params.Priority)
		in.Priority = &priority
	}
	in.AcquisitionSource = params.AcquisitionSource
	in.RangeFilters = RangeFilters{
		CloseFrom: dayArg(params.CloseFrom), CloseTo: dayArg(params.CloseTo),
		ValueMin: params.ValueMin, ValueMax: params.ValueMax,
		WinProbabilityMin: params.WinProbabilityMin, WinProbabilityMax: params.WinProbabilityMax,
		Currency: params.Currency, Country: params.Country,
	}
	in.LinkType = params.LinkType
	in.SourceSystem, in.SourceID = params.SourceSystem, params.SourceId
	if params.ListId != nil {
		member := ids.UUID(*params.ListId)
		in.MemberOf = &member
	}
	if err := narrowToList(r.Context(), &in, h.listMembers); err != nil {
		writeStoreErr(w, r, err)
		return
	}

	deals, page, err := h.store.ListDeals(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, dealsapi.DealListResponse{Data: deals, Page: page.PageInfo()})
}

// amountIsJudged leaves the amount's lower bound to the store, whose refusal
// answers amount_negative, the code the contract and the create form name.
func amountIsJudged(path string) bool { return path == amountField }

// CreateDeal implements POST /deals.
func (h Handlers) CreateDeal(w http.ResponseWriter, r *http.Request, _ dealsapi.CreateDealParams) {
	var req dealsapi.CreateDealRequest
	if !httperr.DecodeJudged(w, r, &req, amountIsJudged) {
		return
	}
	// A declared importer (auth.DeclaredImporter) may stamp the reserved
	// mirror: namespace; everyone else, an agent carrying that human's
	// grants included, gets the closed door.
	mapInput := DealCreationInput
	if auth.DeclaredImporter(r.Context()) {
		mapInput = dealCreateInputFromImporter
	}
	in, err := mapInput(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}

	deal, err := h.store.CreateDeal(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/deals/"+deal.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, deal)
}

// GetDeal implements GET /deals/{id}.
func (h Handlers) GetDeal(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	deal, err := h.store.GetDeal(r.Context(), pathID[ids.DealKind](id), storekit.IncludeArchived)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, deal)
}

// UpdateDeal implements PATCH /deals/{id}.
func (h Handlers) UpdateDeal(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.UpdateDealParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req dealsapi.UpdateDealRequest
	if !httperr.DecodeJudged(w, r, &req, amountIsJudged) {
		return
	}

	if err := refuseClosingFields(req); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	update := dealUpdateInput(req, ifVersion)
	update.Clear = httperr.ClearedFields(r)
	deal, err := h.store.UpdateDeal(r.Context(), pathID[ids.DealKind](id), update)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, deal)
}

// AdvanceDeal is the stage-move verb. Won/lost derives from the target
// stage's semantic server-side; the request's optional status field is
// advisory and never trusted over the pipeline configuration.
func (h Handlers) AdvanceDeal(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.AdvanceDealParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req dealsapi.AdvanceDealRequest
	if !httperr.Decode(w, r, &req) {
		return
	}

	in, err := advanceDealInput(req, ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	advanced, err := h.store.AdvanceDeal(r.Context(), pathID[ids.DealKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	wire, err := advanced.Wire()
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wire)
}

// MoveDealPipeline moves an open deal to another pipeline through the stage
// advance path, so the same gates, history and audit rows apply.
func (h Handlers) MoveDealPipeline(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.MoveDealPipelineParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req dealsapi.MoveDealPipelineRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := moveDealPipelineInput(req, ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	moved, err := h.store.MoveDealToPipeline(r.Context(), pathID[ids.DealKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	wire, err := moved.Wire()
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wire)
}

// UndoDealPipelineMove puts a deal back where its latest move to another
// pipeline took it from.
func (h Handlers) UndoDealPipelineMove(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.UndoDealPipelineMoveParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	undone, err := h.store.UndoDealPipelineMove(r.Context(), pathID[ids.DealKind](id), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	wire, err := undone.Wire()
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wire)
}

// CorrectDealCloseDay moves a closed deal's close day. The store refuses an
// agent; the contract's human-only mark refuses it at the gate first.
func (h Handlers) CorrectDealCloseDay(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.CorrectDealCloseDayParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req dealsapi.CorrectDealCloseDayRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	deal, err := h.store.CorrectCloseDay(r.Context(), pathID[ids.DealKind](id),
		CorrectCloseDayInput{ClosedOn: req.ClosedOn.Time, IfVersion: ifVersion})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, deal)
}

// MergeDeal serves POST /deals/{id}/merge: it merges this deal (A, the path id)
// into target_id (B, the survivor) and returns the survivor.
func (h Handlers) MergeDeal(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.MergeDealParams) {
	var req dealsapi.MergeDealJSONBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	survivor, err := h.store.MergeDeal(r.Context(), pathID[ids.DealKind](id), ids.From[ids.DealKind](ids.UUID(req.TargetId)), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, survivor)
}

// ArchiveDeal retires one deal and the edges hanging off it, honouring
// If-Match where the caller named a version.
func (h Handlers) ArchiveDeal(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ dealsapi.ArchiveDealParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	deal, err := h.store.ArchiveDeal(r.Context(), pathID[ids.DealKind](id), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, deal)
}
