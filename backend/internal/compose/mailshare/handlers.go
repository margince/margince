// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailshare

import (
	"net/http"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers is the HTTP door onto a colleague's own request that a holder share
// a withheld email.
type Handlers struct {
	Requests Engine
}

// RequestMailShare needs nothing of Idempotency-Key itself: the middleware
// claims the key and replays the first answer to a retry.
func (h Handlers) RequestMailShare(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ activitiesapi.RequestMailShareParams) {
	var body activitiesapi.MailShareRequestInput
	if r.ContentLength != 0 && !httperr.Decode(w, r, &body) {
		return
	}
	from := Source{}
	if body.RecordType != nil && body.RecordId != nil {
		from = Source{RecordType: string(*body.RecordType), RecordID: ids.UUID(*body.RecordId)}
	}
	out, err := h.Requests.Ask(r.Context(), ids.UUID(id), from)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	status := http.StatusOK
	if out.Filed {
		status = http.StatusCreated
	}
	httperr.WriteJSON(w, status, activitiesapi.MailShareRequestResult{Holders: out.Holders})
}

// WithdrawMailShareRequest takes the caller's name off the open requests.
func (h Handlers) WithdrawMailShareRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.Requests.Withdraw(r.Context(), ids.UUID(id)); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
