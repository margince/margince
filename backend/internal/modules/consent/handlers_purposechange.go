// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RenameConsentPurpose implements PATCH /consent-purposes/{id}.
func (h Handlers) RenameConsentPurpose(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var in complianceapi.RenameConsentPurposeJSONRequestBody
	if !httperr.Decode(w, r, &in) {
		return
	}
	purpose, err := h.store.RenamePurpose(r.Context(), pathID[ids.PurposeKind](id), in.Label)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wirePurpose(purpose))
}

// ArchiveConsentPurpose implements DELETE /consent-purposes/{id}.
func (h Handlers) ArchiveConsentPurpose(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.store.ArchivePurpose(r.Context(), pathID[ids.PurposeKind](id)); err != nil {
		writeConsentErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
