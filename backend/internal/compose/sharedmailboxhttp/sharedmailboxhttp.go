// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package sharedmailboxhttp serves the admin surface of shared mailboxes
// (/v1/shared-mailboxes). Every rule lives in capture's Registry; this
// package decodes, picks the provider's credential check and renders.
package sharedmailboxhttp

import (
	"context"
	"net/http"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/capturehealth"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Handlers serves the shared-mailbox routes over the capture registry.
type Handlers struct {
	Registry *capture.Registry
	// ProbeIMAP runs the login check every IMAP connect runs, answering a
	// refusal on w.
	ProbeIMAP func(context.Context, http.ResponseWriter, *http.Request, *connectorsapi.ImapCredentials) (connector.Auth, bool)
	// Scopes are the scopes a provider's descriptor declares.
	Scopes func(provider string) []principal.Scope
}

// List answers every shared mailbox to its admin.
func (h Handlers) List(w http.ResponseWriter, r *http.Request) {
	if h.Registry == nil {
		httperr.NotImplemented(w, r, "ListSharedMailboxes")
		return
	}
	boxes, err := h.Registry.SharedMailboxes(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := connectorsapi.SharedMailboxList{Items: make([]connectorsapi.SharedMailbox, 0, len(boxes))}
	for _, box := range boxes {
		out.Items = append(out.Items, sharedMailboxOnWire(box))
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ListReplyable answers the shared mailboxes the signed-in member may reply as.
func (h Handlers) ListReplyable(w http.ResponseWriter, r *http.Request) {
	if h.Registry == nil {
		httperr.NotImplemented(w, r, "ListReplyableSharedMailboxes")
		return
	}
	boxes, err := h.Registry.ReplyableSharedMailboxes(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := connectorsapi.ReplyableSharedMailboxList{Items: make([]connectorsapi.ReplyableSharedMailbox, 0, len(boxes))}
	for _, box := range boxes {
		address := ""
		if box.AccountLabel != nil {
			address = *box.AccountLabel
		}
		out.Items = append(out.Items, connectorsapi.ReplyableSharedMailbox{
			Id: openapi_types.UUID(box.ID), Provider: connectorsapi.ReplyableSharedMailboxProvider(box.Provider), Address: address,
		})
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// Connect connects a shared mailbox, or reconnects the stored one.
func (h Handlers) Connect(w http.ResponseWriter, r *http.Request) {
	if h.Registry == nil {
		httperr.NotImplemented(w, r, "ConnectSharedMailbox")
		return
	}
	// Asked before the body is read, so a non-admin never makes this
	// server dial a mail host.
	actor, err := capture.RequireSharedMailboxAdmin(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	var req connectorsapi.ConnectSharedMailboxRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	provider := string(req.Provider)
	// A session carries no passport scopes, so the admin lends the
	// connector the scopes its descriptor declares, as a personal connect does.
	grantor := actor
	grantor.Scopes = principal.NewScopeSet(h.Scopes(provider)...)
	ctx := principal.WithActor(r.Context(), grantor)
	r = r.WithContext(ctx)
	credential, ok := h.sharedCredential(w, r, req)
	if !ok {
		return
	}
	in := capture.SharedConnect{
		Provider: provider, Address: string(req.Address), ReaderTeam: ids.UUID(req.ReaderTeamId), Auth: credential,
	}
	if req.MailVisibility != nil {
		in.Posture = string(*req.MailVisibility)
	}
	if req.BackupOwnerId != nil {
		backup := ids.UUID(*req.BackupOwnerId)
		in.BackupOwner = &backup
	}
	id, err := h.Registry.ConnectShared(ctx, in)
	if err != nil {
		writeConnectError(w, r, provider, err)
		return
	}
	h.writeSharedMailbox(w, r, id)
}

// sharedCredential reads the credentials member of the provider a shared
// connect names. IMAP is checked here; graph and gmail are probed by
// ConnectShared, after the bundle is built.
func (h Handlers) sharedCredential(w http.ResponseWriter, r *http.Request, req connectorsapi.ConnectSharedMailboxRequest) (connector.Auth, bool) {
	switch req.Provider {
	case connectorsapi.ConnectSharedMailboxRequestProviderImap:
		// A shared mailbox belongs to no member, so no one's mail may go out
		// from it, and its credential must never carry the send scope.
		if req.Imap != nil && req.Imap.Smtp != nil {
			httperr.Write(w, r, &httperr.DetailedError{
				Status: http.StatusUnprocessableEntity, Code: "shared_mailbox_cannot_send",
				Detail: "A shared mailbox only captures mail. Leave out the smtp settings.",
			})
			return nil, false
		}
		return h.ProbeIMAP(r.Context(), w, r, req.Imap)
	case connectorsapi.ConnectSharedMailboxRequestProviderGraph:
		return graphBundle(w, r, string(req.Address), req.Graph)
	case connectorsapi.ConnectSharedMailboxRequestProviderGmail:
		return h.gmailBundle(w, r, string(req.Address), req.Gmail)
	}
	httperr.Write(w, r, &httperr.DetailedError{
		Status: http.StatusUnprocessableEntity, Code: "connector_unsupported",
		Detail: "This provider cannot be connected as a shared mailbox.",
	})
	return nil, false
}

// Update moves a shared mailbox to other readers or another visibility, or
// names its backup owner.
func (h Handlers) Update(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if h.Registry == nil {
		httperr.NotImplemented(w, r, "UpdateSharedMailbox")
		return
	}
	var req connectorsapi.UpdateSharedMailboxRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	change := capture.SharedChange{Confirmed: req.Confirm, ApplyToHistory: req.ApplyToHistory != nil && *req.ApplyToHistory, ReplyEnabled: req.ReplyEnabled}
	if req.ReaderTeamId != nil {
		team := ids.UUID(*req.ReaderTeamId)
		change.ReaderTeam = &team
	}
	if req.MailVisibility != nil {
		posture := string(*req.MailVisibility)
		change.Posture = &posture
	}
	if req.BackupOwnerId != nil {
		backup := ids.UUID(*req.BackupOwnerId)
		change.BackupOwner = &backup
	} else {
		change.ClearBackupOwner = slices.Contains(httperr.ClearedFields(r), "backup_owner_id")
	}
	box, err := h.Registry.ChangeSharedMailbox(r.Context(), ids.UUID(id), change)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, sharedMailboxOnWire(box))
}

// Disconnect stops a shared mailbox's capture.
func (h Handlers) Disconnect(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if h.Registry == nil {
		httperr.NotImplemented(w, r, "DisconnectSharedMailbox")
		return
	}
	if err := h.Registry.DisconnectShared(r.Context(), ids.UUID(id)); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h Handlers) writeSharedMailbox(w http.ResponseWriter, r *http.Request, id ids.UUID) {
	box, err := h.Registry.SharedMailbox(r.Context(), id)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, sharedMailboxOnWire(box))
}

func sharedMailboxOnWire(v capture.SharedMailboxView) connectorsapi.SharedMailbox {
	out := connectorsapi.SharedMailbox{
		Id: openapi_types.UUID(v.ID), Provider: connectorsapi.SharedMailboxProvider(v.Provider), Address: v.Address,
		ReaderTeamId: openapi_types.UUID(v.ReaderTeam), MailVisibility: connectorsapi.SharedMailboxMailVisibility(v.Posture),
		Status: connectorsapi.SharedMailboxStatus(v.Status), ConnectedAt: v.ConnectedAt, ReplyEnabled: v.ReplyEnabled,
	}
	if v.ConnectedBy != nil {
		by := openapi_types.UUID(*v.ConnectedBy)
		out.ConnectedBy = &by
	}
	if v.BackupOwner != nil {
		backup := openapi_types.UUID(*v.BackupOwner)
		out.BackupOwnerId = &backup
	}
	out.UnreadPeriod = capturehealth.UnreadPeriodOf(v.UnreadFrom, v.UnreadTo, v.Recovering)
	out.HistoryNarrowing = capturehealth.HistoryNarrowingOf(v.HistoryNarrowing)
	return out
}
