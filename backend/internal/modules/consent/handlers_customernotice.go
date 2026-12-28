// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// ListExistingCustomerNotices serves GET /existing-customer-notices.
func (h Handlers) ListExistingCustomerNotices(w http.ResponseWriter, r *http.Request) {
	notices, err := h.store.CustomerNotices(r.Context())
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	data := make([]complianceapi.ExistingCustomerNotice, 0, len(notices))
	for _, n := range notices {
		data = append(data, wireCustomerNotice(n))
	}
	httperr.WriteJSON(w, http.StatusOK, map[string]any{keyData: data})
}

// DeclareExistingCustomerNotice serves POST /existing-customer-notices.
func (h Handlers) DeclareExistingCustomerNotice(w http.ResponseWriter, r *http.Request) {
	var req complianceapi.DeclareExistingCustomerNoticeRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	purposes := make([]ids.UUID, 0, len(req.PurposeIds))
	for _, p := range req.PurposeIds {
		purposes = append(purposes, ids.UUID(p))
	}
	notice, err := h.store.DeclareCustomerNotice(r.Context(), DeclareNoticeInput{
		LegalEntityID:     ids.UUID(req.LegalEntityId),
		CustomerGroup:     req.CustomerGroup,
		CollectionChannel: req.CollectionChannel,
		NoticeText:        req.NoticeText,
		EffectiveFrom:     req.EffectiveFrom,
		EffectiveUntil:    req.EffectiveUntil,
		EvidenceReference: optional.OrEmpty(req.EvidenceReference),
		EvidenceDatedAt:   req.EvidenceDatedAt,
		PurposeIDs:        purposes,
		Now:               time.Now(),
	})
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wireCustomerNotice(notice))
}

// WithdrawExistingCustomerNotice serves POST /existing-customer-notices/{id}/withdraw.
func (h Handlers) WithdrawExistingCustomerNotice(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req complianceapi.WithdrawExistingCustomerNoticeJSONBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	notice, err := h.store.WithdrawCustomerNotice(r.Context(), ids.UUID(id), req.Reason)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireCustomerNotice(notice))
}

func wireCustomerNotice(n CustomerNotice) complianceapi.ExistingCustomerNotice {
	purposes := make([]openapi_types.UUID, 0, len(n.PurposeIDs))
	for _, p := range n.PurposeIDs {
		purposes = append(purposes, openapi_types.UUID(p))
	}
	return complianceapi.ExistingCustomerNotice{
		Id:                openapi_types.UUID(n.ID),
		LegalEntityId:     openapi_types.UUID(n.LegalEntityID),
		CustomerGroup:     n.CustomerGroup,
		CollectionChannel: n.CollectionChannel,
		NoticeText:        n.NoticeText,
		EffectiveFrom:     n.EffectiveFrom,
		EffectiveUntil:    n.EffectiveUntil,
		EvidenceReference: n.EvidenceReference,
		EvidenceDatedAt:   n.EvidenceDatedAt,
		CoversFrom:        n.CoversFrom,
		PurposeIds:        purposes,
		CreatedAt:         n.CreatedAt,
		WithdrawnAt:       n.WithdrawnAt,
		WithdrawnReason:   n.WithdrawnReason,
	}
}
