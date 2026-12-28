// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ChatRetry keeps queue replay inside the account's audit transaction.
type ChatRetry func(context.Context, pgx.Tx, ids.UUID, func(ids.UUID, string) (bool, error)) (int, error)

// WithChatRetry injects the queue owner so capture never writes job tables itself.
func (h ChannelHandlers) WithChatRetry(retry ChatRetry) ChannelHandlers {
	h.chatRetry = retry
	return h
}

// RetryChatEvents replays retained work under the connection's current approval and reader scope.
func (s *ChannelStore) RetryChatEvents(ctx context.Context, id ids.UUID, retry ChatRetry) (int, error) {
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return 0, err
	}
	if retry == nil {
		return 0, ErrChannelWiringIncomplete
	}
	count := 0
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var parent *ids.UUID
		var provider string
		if err := tx.QueryRow(ctx, `SELECT parent_connection_id, provider FROM channel_connection
 WHERE id=@id AND provider = ANY(@providers) AND status IN ('connected','reauth_required') AND capture_enabled AND archived_at IS NULL FOR SHARE`, pgx.NamedArgs{"id": id, "providers": append(chatSeatProviderNames, ProviderTelegram)}).Scan(&parent, &provider); err != nil {
			return err
		}
		connection := id
		if parent != nil {
			connection = *parent
		}
		var err error
		count, err = retry(ctx, tx, connection, func(raw ids.UUID, link string) (bool, error) {
			if parent != nil && link != id.String() {
				return false, nil
			}
			child := ""
			if provider == ProviderTelegram {
				child = link
			}
			return retryableChatOriginalTx(ctx, tx, id, raw, child)
		})
		if err != nil {
			return err
		}
		questions, err := rearmClarificationQuestionsTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if count == 0 && questions == 0 {
			return nil
		}
		auditID, err := storekit.AuditEvent(ctx, tx, auditVerbUpdate, channelConnectionObject, id,
			map[string]any{"retried_jobs": count, "rearmed_clarification_messages": questions})
		if err != nil {
			return err
		}
		return storekit.EmitEvent(ctx, tx, auditID, id, eventsapi.InternalEventChannelConnectionChanged{
			Change: eventsapi.InternalEventChannelConnectionChangedChangeUpdated,
		})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperrors.ErrNotFound
	}
	return count, err
}

func retryableChatOriginalTx(ctx context.Context, tx pgx.Tx, selected, raw ids.UUID, child string) (bool, error) {
	var kept bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(
	 SELECT 1 FROM channel_connection c CROSS JOIN raw_capture r
	 WHERE r.id=@raw AND r.chat_capture_epoch IS NOT DISTINCT FROM c.capture_resumed_at
	   AND ((@child='' AND c.id=@selected) OR
	        (c.id::text=@child AND c.parent_connection_id=@selected AND c.provider='telegram_business' AND c.seat_id IS NOT NULL))
	   AND c.status IN ('connected','reauth_required') AND c.capture_enabled AND c.archived_at IS NULL)`,
		pgx.NamedArgs{"selected": selected, "child": child, "raw": raw}).Scan(&kept)
	return kept, err
}

// RetryChatConnectionEvents refuses recovery when the queue owner is not wired.
func (h ChannelHandlers) RetryChatConnectionEvents(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	if h.chatRetry == nil {
		httperr.Write(w, r, &httperr.DetailedError{Status: http.StatusServiceUnavailable, Code: "channel_retry_unavailable", Detail: "Message recovery is not configured. Configure background-job processing and restart."})
		return
	}
	count, err := h.store.RetryChatEvents(r.Context(), ids.UUID(id), h.chatRetry)
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.ChatCaptureRetryResponse{Retried: count})
}
