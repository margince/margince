// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// UpdateWhatsAppConnectionCredentials replaces a number's secrets once Meta accepts them; the account and its readers stay.
func (h ChannelHandlers) UpdateWhatsAppConnectionCredentials(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.UpdateWhatsAppCredentialsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.ReplaceWhatsAppCredentials(r.Context(), ids.UUID(id), req.AccessToken, req.AppSecret, optional.OrEmpty(h.webhookURL(whatsappWebhookPath)))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireWhatsAppConnection(r.Context(), out))
}

// UpdateZaloOAConnectionCredentials replaces an OA's secrets once Zalo accepts them; the account and its readers stay.
func (h ChannelHandlers) UpdateZaloOAConnectionCredentials(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.UpdateZaloOACredentialsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.ReplaceZaloCredentials(r.Context(), ids.UUID(id), ZaloReplacement{
		AccessToken: req.AccessToken, RefreshToken: req.RefreshToken, AppSecret: req.AppSecret, OASecretKey: req.OaSecretKey,
	})
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireZaloOAConnection(out))
}
