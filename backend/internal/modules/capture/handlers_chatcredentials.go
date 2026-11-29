// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// UpdateWhatsAppConnectionCredentials keeps the account and audience while replacing vault secrets.
func (h ChannelHandlers) UpdateWhatsAppConnectionCredentials(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	if !h.composed(w, r) {
		return
	}
	var req crmcontracts.UpdateWhatsAppCredentialsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.replaceWhatsAppCredentials(r.Context(), ids.UUID(id), req.AccessToken, req.AppSecret)
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireWhatsAppConnection(out))
}

// UpdateZaloOAConnectionCredentials keeps the account and audience while replacing vault secrets.
func (h ChannelHandlers) UpdateZaloOAConnectionCredentials(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	if !h.composed(w, r) {
		return
	}
	var req crmcontracts.UpdateZaloOACredentialsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.replaceZaloCredentials(r.Context(), ids.UUID(id),
		zaloTokens{AccessToken: req.AccessToken, RefreshToken: req.RefreshToken},
		zaloSecrets{AppSecret: req.AppSecret, OASecretKey: req.OaSecretKey})
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireZaloOAConnection(out))
}
