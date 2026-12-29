// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"net/http"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// ListLeads implements GET /leads.
func (h Handlers) ListLeads(w http.ResponseWriter, r *http.Request, params leadsapi.ListLeadsParams) {
	in := ListLeadsInput{
		Cursor:          params.Cursor,
		Offset:          params.Offset,
		Limit:           params.Limit,
		Query:           params.Q,
		IncludeArchived: params.IncludeArchived != nil && *params.IncludeArchived,
		CapturedByKind:  capturedByKindArg(params.CapturedByKind),
		AiWritten:       params.AiWritten,
		MinScore:        params.MinScore,
		ColleagueTest:   params.ColleagueTest,
		Source:          params.Source,
		Origin:          params.Origin,
		LeadFlow:        params.LeadFlow,
		SLAState:        params.SlaState,
		Sort:            params.Sort,
		TagIDs:          uuidArgs(params.TagId),
		FromContactID:   idArg[ids.ContactKind](params.FromContactId),
		CustomFilters:   httperr.CustomFieldFilters(r),
		CompanyID:       idArg[ids.CompanyKind](params.CompanyId),
		CompanyFacts: LeadCompanyFactFilters{
			Industry: enumArg(params.Industry), Country: params.Country, SizeBand: enumArg(params.SizeBand),
		},
		Partner: LeadPartnerFilter{
			CompanyID: idArg[ids.CompanyKind](params.PartnerCompanyId), Accepted: params.PartnerAccepted,
		},
	}
	if params.Source != nil {
		if err := provenance.AdmitRecordChannel(*params.Source); err != nil {
			httperr.Write(w, r, httperr.Validation(fieldSource, "invalid_source", err.Error()))
			return
		}
	}
	if params.Salutation != nil {
		word := string(*params.Salutation)
		in.Salutation = &word
	}

	mode, err := storekit.ParseTagMode((*string)(params.TagMode))
	if err != nil {
		httperr.Write(w, r, httperr.Validation("tag_mode", "invalid", err.Error()))
		return
	}
	in.TagMode = mode
	if params.Status != nil {
		s := string(*params.Status)
		in.Status = &s
	}
	in.OwnerID = idArg[ids.UserKind](params.OwnerId)
	in.OwnerTeamID = idArg[ids.TeamKind](params.OwnerTeamId)
	in.Unassigned = params.Unassigned
	if params.ListId != nil {
		if in.Membership, err = h.memberFilter(r.Context(), *params.ListId, leadEntity); err != nil {
			writeStoreErr(w, r, err)
			return
		}
	}

	leads, page, err := h.store.ListLeads(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, commonapi.LeadListResponse{Data: leads, Page: page.PageInfo()})
}

// CreateLead implements POST /leads.
func (h Handlers) CreateLead(w http.ResponseWriter, r *http.Request, _ leadsapi.CreateLeadParams) {
	var req leadsapi.CreateLeadRequest
	if !httperr.Decode(w, r, &req) {
		return
	}

	// A declared importer (auth.DeclaredImporter) may stamp the reserved
	// mirror: namespace, which is what gives an import its own replay
	// key. Everyone else gets the client door, an agent carrying that human's
	// grants included.
	mapInput := LeadCreationInput
	if auth.DeclaredImporter(r.Context()) {
		mapInput = leadCreateInputFromImporter
	}
	in, err := mapInput(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	lead, created, err := h.store.CreateLead(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	status := http.StatusCreated
	if !created {
		// Natural-key replay: same (source_system, source_id) returns the
		// existing row, not a duplicate (features/01 §6.2).
		status = http.StatusOK
	}
	w.Header().Set("Location", "/v1/leads/"+lead.Id.String())
	httperr.WriteJSON(w, status, lead)
}

// GetLead implements GET /leads/{id}.
func (h Handlers) GetLead(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	lead, err := h.store.GetLead(r.Context(), pathID[ids.LeadKind](id), storekit.IncludeArchived)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, lead)
}

// UpdateLead implements PATCH /leads/{id}.
func (h Handlers) UpdateLead(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ leadsapi.UpdateLeadParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req LeadUpdateRequest
	if !httperr.Decode(w, r, &req) {
		return
	}

	update := leadUpdateInput(req, ifVersion)
	update.Clear = httperr.ClearedFields(r)
	lead, err := h.store.UpdateLead(r.Context(), pathID[ids.LeadKind](id), update)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, lead)
}

// AssignLeads serves POST /leads/assign-bulk: hand a named set of leads to one
// owner, each answering for itself.
//
// 200 with per-row outcomes rather than an error for a partly refused run:
// the refusals ARE the result here, and a 4xx carrying no body would leave the
// screen unable to say which of forty leads did not move.
func (h Handlers) AssignLeads(w http.ResponseWriter, r *http.Request) {
	var req leadsapi.AssignLeadsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	owner, err := bulkOwner(r, req.OwnerId)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	in := AssignLeadsInput{OwnerID: owner, Leads: make([]AssignLeadItem, 0, len(req.Leads))}
	for _, item := range req.Leads {
		if err := httperr.RequireBodyID("leads.id", ids.UUID(item.Id)); err != nil {
			writeStoreErr(w, r, err)
			return
		}
		in.Leads = append(in.Leads, AssignLeadItem{
			ID:        ids.From[ids.LeadKind](ids.UUID(item.Id)),
			IfVersion: item.Version,
		})
	}
	outcomes, err := h.store.AssignLeads(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	results := make([]leadsapi.AssignLeadOutcome, 0, len(outcomes))
	for _, o := range outcomes {
		results = append(results, leadsapi.AssignLeadOutcome{
			LeadId:  openapi_types.UUID(o.LeadID.UUID),
			Outcome: o.Outcome,
			Version: o.Version,
		})
	}
	httperr.WriteJSON(w, http.StatusOK, leadsapi.AssignLeadsResult{Results: results})
}

// bulkOwner reads the run's destination. An explicit null is the unassigned
// queue; an absent owner is refused, naming the field, as an absent lead id is.
func bulkOwner(r *http.Request, sent *openapi_types.UUID) (*ids.UserID, error) {
	if _, present := httperr.PresentField(r, "owner_id"); present && sent == nil {
		return nil, nil //nolint:nilnil // no owner is the answer: the leads go back to the unassigned queue
	}
	var id ids.UUID
	if sent != nil {
		id = ids.UUID(*sent)
	}
	if err := httperr.RequireBodyID("owner_id", id); err != nil {
		return nil, err
	}
	owner := ids.From[ids.UserKind](id)
	return &owner, nil
}

// PromoteLead: POST /leads/{id}/promote — the lead graduates into the
// clean core on genuine engagement (features/01 §6.4). The 🟡
// agent-triggered path waits on the approvals machinery; today's callers
// are human sessions.
func (h Handlers) PromoteLead(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ leadsapi.PromoteLeadParams) {
	var req leadsapi.PromoteLeadRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// cold_outbound_no_reply is not in the enum BY DESIGN — an outbound
	// touch with no response never promotes (the anti-pollution line).
	if !req.Trigger.Valid() {
		httperr.Write(w, r, httperr.Validation("trigger", "trigger_not_allowed",
			"promotion needs genuine engagement: inbound_reply, meeting_booked, meeting_held or human_qualify"))
		return
	}

	in := PromotionRequestInput(req)

	out, err := h.store.QualifyLead(r.Context(), pathID[ids.LeadKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	leadID := id
	httperr.WriteJSON(w, http.StatusOK, leadsapi.PromoteLeadResponse{
		LeadId: &leadID, Merged: out.Merged, Contact: out.Contact, DealId: (*openapi_types.UUID)(out.DealID),
	})
}

// LinkLeadCompany serves POST /leads/{id}/link-company.
func (h Handlers) LinkLeadCompany(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req leadsapi.LinkLeadCompanyRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.LinkLeadCompany(r.Context(), pathID[ids.LeadKind](id), ids.From[ids.CompanyKind](ids.UUID(req.CompanyId)))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// GetLeadSettings serves GET /leads/settings.
func (h Handlers) GetLeadSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.GetLeadSettings(r.Context())
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	out.Locks = h.settingLocks(r.Context(), LeadSettingsSurface()...)
	httperr.WriteJSON(w, http.StatusOK, out)
}

// UpdateLeadSettings serves PATCH /leads/settings (admin/ops, human only).
func (h Handlers) UpdateLeadSettings(w http.ResponseWriter, r *http.Request) {
	var req leadsapi.UpdateLeadSettingsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := UpdateLeadSettingsInput{
		FirstResponseEnabled: req.FirstResponseEnabled, FirstResponseTargetMinutes: req.FirstResponseTargetMinutes,
		FirstResponseBusinessHours: req.FirstResponseBusinessHours,
	}
	// A JSON null decodes to a nil pointer and reads as "not supplied", so the
	// explicit "nobody answers for the queue" is carried by the cleared-fields
	// list rather than by the value.
	for _, cleared := range httperr.ClearedFields(r) {
		if cleared == "unassigned_escalation_user_id" {
			in.ClearUnassignedEscalation = true
		}
	}
	if req.UnassignedEscalationUserId != nil {
		seat := ids.From[ids.UserKind](ids.UUID(*req.UnassignedEscalationUserId))
		in.UnassignedEscalationUserID = &seat
	}
	out, err := h.store.UpdateLeadSettings(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	out.Locks = h.settingLocks(r.Context(), LeadSettingsSurface()...)
	httperr.WriteJSON(w, http.StatusOK, out)
}

// PreviewLeadPromotion serves GET /leads/{id}/promote-preview — what
// promotion would do, without doing it (ADR-0119/A170).
func (h Handlers) PreviewLeadPromotion(w http.ResponseWriter, r *http.Request, id commonapi.Id, params leadsapi.PreviewLeadPromotionParams) {
	options := PromotionPreviewOptions{DealsCursor: params.DealsCursor, CreateCompany: params.CreateCompany != nil && *params.CreateCompany}
	preview, err := h.store.PreviewLeadPromotionWithOptions(r.Context(), pathID[ids.LeadKind](id), options)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, preview)
}

// DemoteLead serves POST /leads/{id}/demote — the audited reverse of
// promotion (formulas §26).
func (h Handlers) DemoteLead(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ leadsapi.DemoteLeadParams) {
	var req leadsapi.DemoteLeadRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		httperr.Write(w, r, httperr.Validation("reason", "required",
			"say why the promotion is being reversed; the reason is recorded in the audit trail"))
		return
	}
	out, err := h.store.DemoteLead(r.Context(), pathID[ids.LeadKind](id), req.Reason)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ReopenLead puts a disqualified lead back on the open ladder — POST
// /leads/{id}/reopen, the reverse of the disqualify below.
//
// No body. What a reopen restores is read from the trail rather than supplied,
// so there is nothing for a caller to say beyond which lead.
func (h Handlers) ReopenLead(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ leadsapi.ReopenLeadParams) {
	lead, err := h.store.ReopenLead(r.Context(), pathID[ids.LeadKind](id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, lead)
}

// DisqualifyLead: DELETE /leads/{id} — the one path where
// "disqualified ⇒ archived" is enforced.
// DisqualifyLead: DELETE /leads/{id}. The body is optional on the wire — an
// agent's governed call sends none — so an empty body is "no reason", not a
// malformed request.
func (h Handlers) DisqualifyLead(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var in DisqualifyLeadInput
	if r.ContentLength != 0 {
		var req leadsapi.DisqualifyLeadRequest
		if !httperr.Decode(w, r, &req) {
			return
		}
		if req.ReasonId != nil {
			reason := ids.UUID(*req.ReasonId)
			in.ReasonID = &reason
		}
		in.Note = req.Note
		in.DormantVersion = req.DormantVersion
	}
	lead, err := h.store.DisqualifyLead(r.Context(), pathID[ids.LeadKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, lead)
}
