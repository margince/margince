// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package unsend

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RetryHandSent resumes the author’s explicitly requested delivery.
func (s Service) RetryHandSent(ctx context.Context, id ids.ActivityID) error {
	return s.DB.Tx(ctx, func(tx pgx.Tx) error {
		delivery, err := s.Deliveries.ResumeHandSentTx(ctx, tx, id)
		if err != nil {
			return err
		}
		return runAttemptNow(ctx, tx, s.Jobs, delivery)
	})
}

// RetryHandSentDelivery handles an explicit retry of a stopped delivery.
func (h Handlers) RetryHandSentDelivery(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if h.Unsend == nil {
		httperr.NotImplemented(w, r, "RetryHandSentDelivery")
		return
	}
	if err := h.Unsend.RetryHandSent(r.Context(), ids.From[ids.ActivityKind](ids.UUID(id))); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
