// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The /channel-connections/telegram-business transport: an admin lists the
// Telegram Business accounts that linked the workspace's bot, approves one, or
// disconnects it. The store owns the admin gate and the write shape.

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListTelegramBusinessConnections returns the Telegram Business accounts linked to the workspace's bot.
func (h ChannelHandlers) ListTelegramBusinessConnections(w http.ResponseWriter, r *http.Request) {
	if !h.composed(w, r) {
		return
	}
	links, err := h.store.ListBusinessConnections(r.Context())
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	data := make([]connectorsapi.TelegramBusinessConnection, 0, len(links))
	for _, link := range links {
		data = append(data, wireBusinessConnection(link))
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.TelegramBusinessConnectionListResponse{Data: data})
}

// ApproveTelegramBusinessConnection moves a waiting link to connected.
func (h ChannelHandlers) ApproveTelegramBusinessConnection(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.ApproveTelegramBusinessConnectionRequest
	if r.ContentLength != 0 && !httperr.Decode(w, r, &req) {
		return
	}
	var team ids.UUID
	if req.ReaderTeamId != nil {
		team = ids.UUID(*req.ReaderTeamId)
	}
	link, err := h.store.ApproveBusinessConnection(r.Context(), ids.UUID(id), team)
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireBusinessConnection(link))
}

// UpdateTelegramBusinessConnectionVisibility sets who may read the account's messages.
func (h ChannelHandlers) UpdateTelegramBusinessConnectionVisibility(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.UpdateTelegramBusinessConnectionVisibilityRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	link, err := h.store.ChangeBusinessVisibility(r.Context(), ids.UUID(id), string(req.MailVisibility), req.Confirm, requestedReaderTeam(req.ReaderTeamId))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireBusinessConnection(link))
}

// DisconnectTelegramBusinessConnection withdraws the workspace's acceptance of a link.
func (h ChannelHandlers) DisconnectTelegramBusinessConnection(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	if err := h.store.DisconnectBusinessConnection(r.Context(), ids.UUID(id)); err != nil {
		writeChannelErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func wireBusinessConnection(c BusinessConnection) connectorsapi.TelegramBusinessConnection {
	return connectorsapi.TelegramBusinessConnection{
		Id:             openapi_types.UUID(c.ID),
		CaptureEnabled: &c.CaptureEnabled, LastReceivedAt: c.LastReceivedAt, LastProcessedAt: c.LastProcessedAt, LastErrorClass: c.LastErrorClass, FailedEvents: &c.FailedEvents,
		AccountId:        c.AccountID,
		CanAskColleagues: c.CanAskColleagues,
		OwnerLabel:       c.OwnerLabel,
		Status:           connectorsapi.TelegramBusinessConnectionStatus(c.Status),
		ConnectedAt:      c.ConnectedAt,
		ApprovedAt:       c.ApprovedAt,
		SeatId:           optionalUUID(c.SeatID),
		ReaderTeamId:     optionalUUID(c.ReaderTeam),
		MailVisibility:   optionalVisibility(c.Visibility),
		LinkChangedAt:    c.LinkChangedAt,
		HeldForApproval:  c.HeldForApproval,
	}
}

func optionalUUID(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	wire := openapi_types.UUID(*id)
	return &wire
}

func optionalVisibility(v *string) *connectorsapi.TelegramBusinessConnectionMailVisibility {
	if v == nil {
		return nil
	}
	wire := connectorsapi.TelegramBusinessConnectionMailVisibility(*v)
	return &wire
}

func requestedReaderTeam(id *openapi_types.UUID) ids.UUID {
	if id == nil {
		return ids.Nil
	}
	return ids.UUID(*id)
}
