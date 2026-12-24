// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SetBusinessCapture changes admission without changing provider or seat ownership.
func (s *ChannelStore) SetBusinessCapture(ctx context.Context, id ids.UUID, enabled bool) error {
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return err
	}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		args := pgx.NamedArgs{"id": id, "enabled": enabled}
		var before bool
		var provider string
		if err := tx.QueryRow(ctx, `
			SELECT provider, capture_enabled FROM channel_connection
			 WHERE id=@id AND provider IN `+chatLinkProviders+`
			   AND `+connectedChatAccount+`
			 FOR UPDATE`, pgx.NamedArgs{"id": id}).Scan(&provider, &before); err != nil {
			return err
		}
		if before == enabled {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE channel_connection SET capture_enabled=@enabled,
			capture_resumed_at=CASE WHEN @enabled THEN clock_timestamp() ELSE capture_resumed_at END
			WHERE id=@id AND archived_at IS NULL`, args); err != nil {
			return err
		}
		return auditLifecycle(ctx, tx, "update", channelConnectionObject, id,
			map[string]any{detailProvider: provider, "capture_enabled": before},
			map[string]any{detailProvider: provider, "capture_enabled": enabled})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("capture: changing business capture: %w", err)
	}
	return nil
}

// UpdateBusinessChatCapture handles the instant-write setting on an account row.
func (h ChannelHandlers) UpdateBusinessChatCapture(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.UpdateBusinessChatCaptureRequest
	if !httperr.DecodeClosed(w, r, &req, nil) {
		return
	}
	if field, sent := httperr.PresentField(r, "enabled"); !sent || field == nil {
		httperr.Write(w, r, httperr.Validation("enabled", "required", "choose whether capture is enabled"))
		return
	}
	if err := h.store.SetBusinessCapture(r.Context(), ids.UUID(id), req.Enabled); err != nil {
		writeChannelErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
