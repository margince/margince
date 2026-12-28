// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func (h connectorHandlers) DismissConnectorSilence(w http.ResponseWriter, r *http.Request, provider commonapi.CaptureProvider, params connectorsapi.DismissConnectorSilenceParams) {
	if h.registry == nil {
		httperr.NotImplemented(w, r, "DismissConnectorSilence")
		return
	}
	var req connectorsapi.DismissCaptureSilenceRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	view, err := h.registry.DismissSilence(r.Context(), capture.MailboxNamed(string(provider), params.ConnectionId), req.Since)
	if errors.Is(err, capture.ErrNoConnection) {
		err = apperrors.ErrNotFound
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, toContractConnection(view))
}
