// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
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
	connection, sealed, err := s.unsealWhatsApp(ctx, id, whatsappEventsRef)
	if err != nil {
		return WhatsAppConnection{}, "", err
	}
	var secrets whatsappSecrets
	if err := json.Unmarshal(sealed, &secrets); err != nil {
		return WhatsAppConnection{}, "", err
	}
	return connection, secrets.VerifyToken, nil
}

// whatsappSealedRef names the column of one of a number's two sealed values.
type whatsappSealedRef string

const (
	//nolint:gosec // G101: a column name that holds a vault reference, not a credential
	whatsappAccessTokenRef whatsappSealedRef = "credential_ref"
	whatsappEventsRef      whatsappSealedRef = "events_credential_ref"
)

// unsealWhatsApp reads a live number and one of its sealed values. The caller
// holds the admin gate.
func (s *ChannelStore) unsealWhatsApp(ctx context.Context, id ids.UUID, ref whatsappSealedRef) (WhatsAppConnection, []byte, error) {
	connection, sealed, _, err := s.unsealWhatsAppRef(ctx, id, ref)
	return connection, sealed, err
}

// unsealWhatsAppRef also names the vault handle it opened, so a later write can
// tell whether the row still holds the secret that was used.
func (s *ChannelStore) unsealWhatsAppRef(ctx context.Context, id ids.UUID, ref whatsappSealedRef) (WhatsAppConnection, []byte, int64, error) {
	if s.vault == nil {
		return WhatsAppConnection{}, nil, 0, ErrChannelWiringIncomplete
	}
	var connection WhatsAppConnection
	var sealed []byte
	var handle string
	var version int64
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT `+string(ref)+`, version FROM channel_connection
 WHERE id=@id AND archived_at IS NULL AND `+whatsappRow+` FOR SHARE`, pgx.NamedArgs{"id": id}).Scan(&handle, &version); err != nil {
			return err
		}
		company, err := database.WorkspaceTx(ctx, tx)
		if err != nil {
			return err
		}
		if sealed, err = s.vault.GetOn(ctx, tx, company, keyvault.Ref(handle)); err != nil {
			return err
		}
		connection, err = readWhatsApp(ctx, tx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return WhatsAppConnection{}, nil, 0, apperrors.ErrNotFound
	}
	return connection, sealed, version, err
}

// GetWhatsAppConnectionVerification keeps the returned challenge token out of caches.
func (h ChannelHandlers) GetWhatsAppConnectionVerification(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.composed(w, r) {
		return
	}
	connection, token, err := h.store.WhatsAppVerification(r.Context(), ids.UUID(id))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.WhatsAppConnectionCreated{Connection: h.wireWhatsAppConnection(r.Context(), connection), VerifyToken: token})
}
