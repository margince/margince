// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"fmt"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RecordQualifyingEvent records the assertion under the contact's write authority.
func (h Handlers) RecordQualifyingEvent(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	in, ok := decodeQualifyingEvent(w, r)
	if !ok {
		return
	}
	recorded, err := h.store.RecordQualifyingEvent(r.Context(), pathID[ids.ContactKind](id), in)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	writeQualifyingEventRecord(w, r, recorded)
}

// RecordLeadQualifyingEvent uses the lead's own write authority for the exchange.
func (h Handlers) RecordLeadQualifyingEvent(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	in, ok := decodeQualifyingEvent(w, r)
	if !ok {
		return
	}
	recorded, err := h.store.RecordLeadQualifyingEvent(r.Context(), pathID[ids.LeadKind](id), in)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	writeQualifyingEventRecord(w, r, recorded)
}

func decodeQualifyingEvent(w http.ResponseWriter, r *http.Request) (RecordQualifyingEventInput, bool) {
	var req complianceapi.RecordQualifyingEventRequest
	if !httperr.Decode(w, r, &req) {
		return RecordQualifyingEventInput{}, false
	}
	in := RecordQualifyingEventInput{
		Kind: string(req.Kind), Note: req.Note, OccurredAt: req.OccurredAt,
		AsksForQuote: req.AsksForQuote != nil && *req.AsksForQuote,
	}
	if deal := idArg[ids.DealKind](req.AboutDeal); deal != nil {
		in.AboutDeal = deal.UUID
	}
	return in, true
}

func writeQualifyingEventRecord(w http.ResponseWriter, r *http.Request, recorded QualifyingEvent) {
	writeQualifyingEventRecordAs(w, r, http.StatusCreated, recorded)
}

func writeQualifyingEventRecordAs(w http.ResponseWriter, r *http.Request, status int, recorded QualifyingEvent) {
	recordedID, err := ids.Parse(recorded.ID)
	if err != nil {
		writeConsentErr(w, r, fmt.Errorf("consent: the recorded exchange has no id: %w", err))
		return
	}
	out := complianceapi.QualifyingEventRecord{
		Id: openapi_types.UUID(recordedID), Kind: complianceapi.QualifyingEventRecordKind(recorded.Kind),
		OccurredAt: recorded.OccurredAt, AsksForQuote: recorded.AsksForQuote, Retracted: recorded.Retracted,
	}
	if recorded.Note != "" {
		note := recorded.Note
		out.Note = &note
	}
	httperr.WriteJSON(w, status, out)
}

// RetractQualifyingEvent keeps retraction under the same contact authority as recording.
func (h Handlers) RetractQualifyingEvent(w http.ResponseWriter, r *http.Request, id commonapi.Id, eventID openapi_types.UUID) {
	if err := h.store.RetractQualifyingEvent(r.Context(), pathID[ids.ContactKind](id), ids.UUID(eventID)); err != nil {
		writeConsentErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RetractLeadQualifyingEvent keeps retraction under the same lead authority as recording.
func (h Handlers) RetractLeadQualifyingEvent(w http.ResponseWriter, r *http.Request, id commonapi.Id, eventID openapi_types.UUID) {
	if err := h.store.RetractLeadQualifyingEvent(r.Context(), pathID[ids.LeadKind](id), ids.UUID(eventID)); err != nil {
		writeConsentErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// MarkContactKnownPersonally records the signed-in member's own mark. The member
// comes from the principal, never the body.
func (h Handlers) MarkContactKnownPersonally(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req complianceapi.MarkKnownPersonallyRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	marked, err := h.store.MarkKnownPersonally(r.Context(), pathID[ids.ContactKind](id), req.Note)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	writeQualifyingEventRecordAs(w, r, http.StatusOK, marked)
}

// UnmarkContactKnownPersonally takes back the signed-in member's own mark.
func (h Handlers) UnmarkContactKnownPersonally(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.store.UnmarkKnownPersonally(r.Context(), pathID[ids.ContactKind](id)); err != nil {
		writeConsentErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
