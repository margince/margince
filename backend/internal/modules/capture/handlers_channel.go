// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The /channel-connections transport. compose embeds ChannelHandlers so these
// methods shadow the generated 501 stubs; a role that composes no channel store
// leaves the field zero and every operation answers an honest 503 rather than
// nil-dereferencing.
//
// The mapping in writeChannelErr is the reason this file exists rather than the
// handlers calling httperr.Write directly: the provider's sentinels each have a
// different actionable answer, and none of them may carry Telegram's own
// response text onto the wire.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ChannelHandlers is the channel-connection transport slice. The store owns the
// RBAC gate, the connect ordering, and the write shape; this layer only decodes,
// maps and writes.
type ChannelHandlers struct {
	store          *ChannelStore
	webhookBaseURL string
	chatRetry      ChatRetry
	// signup holds a finished Embedded Signup login; nil answers 503.
	signup WhatsAppSignupSession
	setup  SetupChecks
	// conversations holds the account rows' conversation plans; nil answers 503.
	conversations ChatConversationSettings
	domain        ZaloDomainSettings
	// ZaloEventHandlers is Zalo's webhook, promoted so one transport serves every
	// channel route. It stays zero, and answers 503, until composed.
	ZaloEventHandlers
}

// NewChannelHandlers wires the transport over a channel store.
func NewChannelHandlers(store *ChannelStore) ChannelHandlers {
	return ChannelHandlers{store: store}
}

// WithVault hands the credential custodian to an already-composed transport,
// returning a copy: the composition root learns the installation's public origin
// and its vault from two different options, and the origin is what decides
// whether this surface exists at all. A transport that was never composed stays
// uncomposed — a vault alone cannot tell the provider where to deliver.
func (h ChannelHandlers) WithVault(vault keyvault.Vault) ChannelHandlers {
	if h.store == nil {
		return h
	}
	h.store = h.store.withVault(vault)
	return h
}

// WithSetupChecks returns a copy that answers when each setup check last
// reached a webhook route, and records the checks the connect itself proves.
func (h ChannelHandlers) WithSetupChecks(checks SetupChecks) ChannelHandlers {
	h.setup = checks
	return h
}

// WithBotCheck returns a copy whose store also connects bots of provider. A
// transport that was never composed stays uncomposed.
func (h ChannelHandlers) WithBotCheck(provider string, check ChannelBotCheck) ChannelHandlers {
	if h.store == nil {
		return h
	}
	h.store = h.store.WithBotCheck(provider, check)
	return h
}

// WithWhatsAppGraph returns a copy whose store checks numbers through client.
// A transport that was never composed stays uncomposed.
func (h ChannelHandlers) WithWhatsAppGraph(client *whatsapp.Client) ChannelHandlers {
	if h.store == nil {
		return h
	}
	h.store = h.store.WithWhatsAppGraph(client)
	return h
}

// WithZaloClient returns a copy whose store checks Official Accounts through
// client. A transport that was never composed stays uncomposed.
func (h ChannelHandlers) WithZaloClient(client *zalo.Client) ChannelHandlers {
	if h.store == nil {
		return h
	}
	h.store = h.store.WithZaloClient(client)
	return h
}

// ListChannelConnections returns the workspace's live channel connections.
func (h ChannelHandlers) ListChannelConnections(w http.ResponseWriter, r *http.Request) {
	if !h.composed(w, r) {
		return
	}
	conns, err := h.store.List(r.Context())
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	data := make([]connectorsapi.ChannelConnection, 0, len(conns))
	for _, c := range conns {
		data = append(data, wireChannelConnection(c, h.store.now()))
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.ChannelConnectionListResponse{Data: data})
}

// ConnectChannel binds a bot to the workspace and returns the live connection.
func (h ChannelHandlers) ConnectChannel(w http.ResponseWriter, r *http.Request) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.ConnectChannelRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	conn, err := h.ConnectBot(r.Context(), ConnectRequest{
		Provider:     string(req.Provider),
		BotToken:     req.BotToken,
		Address:      deref(req.Address),
		EventsSecret: deref(req.EventsSecret),
	})
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wireChannelConnection(conn, h.store.now()))
}

// ReplaceChannelToken rotates a connection's bot token in place and returns the
// reconnected row — re-read rather than assembled from the request, so the
// response shows the bot the provider actually confirmed.
func (h ChannelHandlers) ReplaceChannelToken(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.ReplaceChannelTokenRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if err := h.store.ReplaceToken(r.Context(), ids.UUID(id), req.BotToken, deref(req.EventsSecret)); err != nil {
		writeChannelErr(w, r, err)
		return
	}
	conn, err := h.store.Get(r.Context(), ids.UUID(id))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireChannelConnection(conn, h.store.now()))
}

// DisconnectChannel withdraws the binding.
func (h ChannelHandlers) DisconnectChannel(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	if err := h.store.Disconnect(r.Context(), ids.UUID(id)); err != nil {
		writeChannelErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CheckTelegramBotSetup asks Telegram about a connected bot and changes nothing.
func (h ChannelHandlers) CheckTelegramBotSetup(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.composed(w, r) {
		return
	}
	setup, err := h.store.CheckTelegramBotSetup(r.Context(), ids.UUID(id))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireTelegramBotSetup(setup))
}

func wireTelegramBotSetup(s TelegramBotSetup) connectorsapi.TelegramBotSetup {
	if !s.TokenAccepted {
		return connectorsapi.TelegramBotSetup{TokenAccepted: false}
	}
	return connectorsapi.TelegramBotSetup{
		TokenAccepted:     true,
		BotUsername:       &s.BotUsername,
		BusinessMode:      &s.BusinessMode,
		WebhookRegistered: &s.Webhook.Registered,
		PendingUpdates:    &s.Webhook.PendingUpdates,
	}
}

// composed reports whether this role wired a channel store, answering an
// honest 503 when it did not — the surface is declared in the contract, and a
// role that serves no channel connect must say so rather than 500.
func (h ChannelHandlers) composed(w http.ResponseWriter, r *http.Request) bool {
	if h.store != nil {
		return true
	}
	httperr.Write(w, r, &httperr.DetailedError{
		Status: http.StatusServiceUnavailable,
		Code:   "channel_connections_not_configured",
		Detail: "This deployment serves no messaging-channel connections.",
	})
	return false
}

func wireChannelConnection(c ChannelConnection, now time.Time) connectorsapi.ChannelConnection {
	pollingStopped := c.PollingStopped(now)
	return connectorsapi.ChannelConnection{
		Id:              openapi_types.UUID(c.ID),
		Provider:        connectorsapi.ChannelConnectionProvider(c.Provider),
		ChannelId:       c.ChannelID,
		ChannelLabel:    c.ChannelLabel,
		Address:         optionalString(c.Address),
		EventsSecretSet: &c.EventsSecretSet,
		Status:          connectorsapi.ChannelConnectionStatus(c.Status),
		Version:         c.Version,
		CreatedAt:       &c.CreatedAt,
		UpdatedAt:       &c.UpdatedAt,
		LastPolledAt:    c.LastPolledAt,
		LastUpdateAt:    c.LastUpdateAt,
		PollingStopped:  &pollingStopped,
		FailedEvents:    c.FailedEvents,
		LegalEntityId:   optionalUUID(c.LegalEntityID),
	}
}

// writeChannelErr maps this surface's typed faults onto the wire. The provider
// sentinels are spelled out because each one tells the operator to do something
// different, and because none of them may forward Telegram's own text: the
// detail below is fixed, and the provider's description stays in the wrapped
// error the platform mapper logs server-side.
func writeChannelErr(w http.ResponseWriter, r *http.Request, err error) {
	if writeWhatsAppSetupErr(w, r, err) || writeZaloSetupErr(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, telegram.ErrTokenRejected), errors.Is(err, ErrChannelTokenRejected):
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusBadRequest,
			Code:   "channel_token_rejected",
			Detail: "The bot token was rejected. Check the token the provider issued, and that it has not been revoked.",
		})
	case errors.Is(err, ErrChannelWorkspaceBotAlreadyBound):
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusConflict,
			Code:   "channel_workspace_already_bound",
			Detail: "Another bot is already connected. Disconnect it first, or replace its token to point it at a different bot.",
		})
	case errors.Is(err, ErrChannelWiringIncomplete):
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusServiceUnavailable,
			Code:   "channel_credentials_not_configured",
			Detail: "This installation has no credential store configured, so a bot's token cannot be sealed or removed. Configure one and restart.",
		})
	case errors.Is(err, telegram.ErrUnreachable), errors.Is(err, ErrChannelProviderUnreachable):
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusBadGateway,
			Code:   "channel_provider_unreachable",
			Detail: "The messaging provider could not be reached. Nothing was changed — retry once the provider is back.",
		})
	case errors.Is(err, telegram.ErrRequestRejected):
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusBadGateway,
			Code:   "channel_provider_rejected",
			Detail: "The messaging provider refused this request. Nothing was changed — check the bot has not been restricted or deleted in BotFather.",
		})
	default:
		httperr.Write(w, r, err)
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// ConnectBot shares bot-connection validation with the composition transport.
func (h ChannelHandlers) ConnectBot(ctx context.Context, req ConnectRequest) (ChannelConnection, error) {
	if h.store == nil {
		return ChannelConnection{}, ErrChannelWiringIncomplete
	}
	if req.Provider == "slack" || req.Provider == "teams" {
		connections, err := h.store.List(ctx)
		if err != nil {
			return ChannelConnection{}, err
		}
		for _, current := range connections {
			if current.Provider != req.Provider {
				continue
			}
			if err := h.store.ReplaceToken(ctx, current.ID, req.BotToken, req.EventsSecret); err != nil {
				return ChannelConnection{}, err
			}
			return h.store.Get(ctx, current.ID)
		}
	}
	return h.store.Connect(ctx, req)
}

// WithWebhookBaseURL uses the configured origin so webhook addresses cannot come from request headers.
func (h ChannelHandlers) WithWebhookBaseURL(base string) ChannelHandlers {
	h.webhookBaseURL = strings.TrimRight(base, "/")
	return h
}

func (h ChannelHandlers) webhookURL(path string) *string {
	if h.webhookBaseURL == "" {
		return nil
	}
	value := h.webhookBaseURL + path
	return &value
}
