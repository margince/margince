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
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// SetLegalEntity points a bot connection at the legal entity it speaks for. A
// message already stamped keeps its entity; an older one gets the entity the
// bot has when the chat legal-entity data task reaches it.
func (s *ChannelStore) SetLegalEntity(ctx context.Context, id, entity ids.UUID) (ChannelConnection, error) {
	var out ChannelConnection
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		ctx, err = s.writeAuthority(ctx, tx, principal.ActionUpdate)
		if err != nil {
			return err
		}
		if err := requireLiveLegalEntity(ctx, tx, entity); err != nil {
			return err
		}
		before, err := scanChannelConnection(tx.QueryRow(ctx, `SELECT `+channelConnectionColumns+`
			 FROM channel_connection WHERE id = $1 AND archived_at IS NULL AND `+botConnectionRow+` FOR UPDATE`, id))
		if err != nil {
			return err
		}
		out, err = scanChannelConnection(tx.QueryRow(ctx, `UPDATE channel_connection SET legal_entity_id = $2
			 WHERE id = $1 RETURNING `+channelConnectionColumns, id, entity))
		if err != nil {
			return err
		}
		return auditLifecycle(ctx, tx, "update", channelConnectionObject, id, channelAuditImage(before), channelAuditImage(out))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ChannelConnection{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ChannelConnection{}, fmt.Errorf("capture: choosing the legal entity of a bot: %w", err)
	}
	return out, nil
}

func requireLiveLegalEntity(ctx context.Context, tx pgx.Tx, entity ids.UUID) error {
	var live bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM legal_entity WHERE id = $1 AND archived_at IS NULL)`, entity).Scan(&live); err != nil {
		return err
	}
	if !live {
		return &values.ParseError{
			Field: "legalEntityId", Code: "unknown_legal_entity",
			Message: "legalEntityId names no live legal entity; choose one from listLegalEntities",
		}
	}
	return nil
}

// SetChannelConnectionLegalEntity handles the bot row's legal entity picker.
func (h ChannelHandlers) SetChannelConnectionLegalEntity(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.SetChannelConnectionLegalEntityRequest
	if !httperr.DecodeClosed(w, r, &req, nil) {
		return
	}
	conn, err := h.store.SetLegalEntity(r.Context(), ids.UUID(id), ids.UUID(req.LegalEntityId))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireChannelConnection(conn, h.store.now()))
}
