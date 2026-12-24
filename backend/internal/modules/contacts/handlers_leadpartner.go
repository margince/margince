// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// AcceptPartnerLead accepts a lead for the partner that referred it.
func (h Handlers) AcceptPartnerLead(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ leadsapi.AcceptPartnerLeadParams) {
	out, err := h.store.AcceptPartnerLead(r.Context(), pathID[ids.LeadKind](id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
