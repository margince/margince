// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WhatsAppVerification exposes the webhook challenge token only to a human administrator.
func (s *ChannelStore) WhatsAppVerification(ctx context.Context, id ids.UUID) (WhatsAppConnection, string, error) {
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return WhatsAppConnection{}, "", err
	}
	if s.vault == nil {
		return WhatsAppConnection{}, "", ErrChannelWiringIncomplete
	}
	var connection WhatsAppConnection
	var secrets whatsappSecrets
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var ref string
		if err := tx.QueryRow(ctx, `SELECT events_credential_ref FROM channel_connection
 WHERE id=@id AND archived_at IS NULL AND `+whatsappRow+` FOR SHARE`, pgx.NamedArgs{"id": id}).Scan(&ref); err != nil {
			return err
		}
		company, err := database.WorkspaceTx(ctx, tx)
		if err != nil {
			return err
		}
		sealed, err := s.vault.GetOn(ctx, tx, company, keyvault.Ref(ref))
		if err != nil {
			return err
		}
		if err := json.Unmarshal(sealed, &secrets); err != nil {
			return err
		}
		connection, err = readWhatsApp(ctx, tx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperrors.ErrNotFound
	}
	return connection, secrets.VerifyToken, err
}

// GetWhatsAppConnectionVerification keeps the returned challenge token out of caches.
func (h ChannelHandlers) GetWhatsAppConnectionVerification(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.composed(w, r) {
		return
	}
	connection, token, err := h.store.WhatsAppVerification(r.Context(), ids.UUID(id))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, crmcontracts.WhatsAppConnectionCreated{Connection: h.wireWhatsAppConnection(connection), VerifyToken: token})
}
