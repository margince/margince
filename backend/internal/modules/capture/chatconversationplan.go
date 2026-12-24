// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ChatConversationSettings reads and saves a business account's conversation
// plan. The plan is an automation, so compose joins the two modules.
type ChatConversationSettings interface {
	Get(ctx context.Context, account ids.UUID) (connectorsapi.ChatConversationHandling, error)
	Save(ctx context.Context, account ids.UUID, in connectorsapi.ChatConversationHandlingRequest) (connectorsapi.ChatConversationHandling, error)
}

// WithConversationHandling serves the account row's conversation plan.
func (h ChannelHandlers) WithConversationHandling(settings ChatConversationSettings) ChannelHandlers {
	h.conversations = settings
	return h
}

// BusinessChatReaders answers which candidates may hold the work of a company
// business account, and nil candidates asks for every such colleague. Each is
// a live colleague who can hold work and is in the account's reader team.
// Admin only. An account that is not a connected
// company Telegram Business, WhatsApp or Zalo OA account is not found.
func (s *ChannelStore) BusinessChatReaders(ctx context.Context, account ids.UUID, candidates []ids.UUID) (map[ids.UUID]bool, error) {
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return nil, err
	}
	return s.readersOfChatAccount(ctx, account, candidates)
}

// ChatAccountReaders lists the colleagues BusinessChatReaders names for an
// account, for the automation engine that acts as the account's reader team.
// An account that is no longer a connected company account has none.
func (s *ChannelStore) ChatAccountReaders(ctx context.Context, account ids.UUID) ([]ids.UUID, error) {
	if err := auth.Require(ctx, "channel_connection", principal.ActionRead); err != nil {
		return nil, err
	}
	readers, err := s.readersOfChatAccount(ctx, account, nil)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	every := make([]ids.UUID, 0, len(readers))
	for id := range readers {
		every = append(every, id)
	}
	slices.SortFunc(every, func(a, b ids.UUID) int { return strings.Compare(a.String(), b.String()) })
	return every, nil
}

func (s *ChannelStore) readersOfChatAccount(ctx context.Context, account ids.UUID, candidates []ids.UUID) (map[ids.UUID]bool, error) {
	readers := map[ids.UUID]bool{}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var seat ids.UUID
		err := tx.QueryRow(ctx, `SELECT seat_id FROM channel_connection
			WHERE id = @account AND ownership = 'workspace' AND provider IN `+chatLinkProviders+` AND `+connectedChatAccount,
			pgx.StrictNamedArgs{"account": account}).Scan(&seat)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT candidate.id FROM app_user candidate, capture_connection box
			WHERE (@every OR candidate.id = ANY(@candidates)) AND box.id = @seat
			  AND `+auth.AssigneeEligibleSQL("candidate")+` AND `+auth.SeatReadsSharedMailboxSQL("box", "candidate.id"),
			pgx.StrictNamedArgs{"every": candidates == nil, "candidates": candidates, "seat": seat})
		if err != nil {
			return err
		}
		for rows.Next() {
			var id ids.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			readers[id] = true
		}
		return rows.Err()
	})
	if err != nil {
		return nil, businessErr("reading the readers of", err)
	}
	return readers, nil
}

// GetChatConversationHandling serves an account's conversation plan.
func (h ChannelHandlers) GetChatConversationHandling(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.conversationsComposed(w, r) {
		return
	}
	out, err := h.conversations.Get(r.Context(), ids.UUID(id))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// SaveChatConversationHandling saves an account's conversation plan.
func (h ChannelHandlers) SaveChatConversationHandling(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.conversationsComposed(w, r) {
		return
	}
	var req connectorsapi.ChatConversationHandlingRequest
	if !httperr.DecodeClosed(w, r, &req, nil) {
		return
	}
	if ids.UUID(req.Policy.ChatAccountId) != ids.UUID(id) {
		httperr.Write(w, r, httperr.Validation("policy.chat_account_id", "invalid", "must name this account"))
		return
	}
	out, err := h.conversations.Save(r.Context(), ids.UUID(id), req)
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

func (h ChannelHandlers) conversationsComposed(w http.ResponseWriter, r *http.Request) bool {
	if h.conversations != nil {
		return h.composed(w, r)
	}
	httperr.Write(w, r, &httperr.DetailedError{
		Status: http.StatusServiceUnavailable,
		Code:   "channel_connections_not_configured",
		Detail: "This deployment serves no messaging accounts.",
	})
	return false
}
