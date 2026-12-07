// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package channelstore builds the channel-connection store as the API runs it,
// so a test drives the same wiring.
package channelstore

import (
	"log/slog"

	"github.com/margince/margince/backend/internal/compose/messengeraccounts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

// New is the channel-connection store. vault may be nil; the handlers receive
// theirs later (WithKeyvault). objects is the composition's RBAC vocabulary,
// which a member's live grants are read under.
func New(db *database.DB, vault keyvault.Vault, log *slog.Logger, objects identity.RbacObjects) *capture.ChannelStore {
	return capture.NewChannelStore(db, vault, telegram.NewAPI(nil, ""), log).WithAuthority(messengeraccounts.MemberAuthority(objects)).
		WithWhatsAppGraph(whatsapp.NewClient(nil, "", "")).WithZaloClient(zalo.NewClient(nil, "", "")).
		WithReplyWorkCloser(ReplyWorkCloser(db))
}

// ReplyWorkCloser closes the reply tasks of a business account whose
// connection ends, in the transaction that ends it.
func ReplyWorkCloser(db *database.DB) capture.ReplyWorkCloser {
	return activities.NewStore(db).CloseBusinessReplyWorkTx
}
