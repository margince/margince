// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"log/slog"

	"github.com/margince/margince/backend/internal/compose/channelstore"
	"github.com/margince/margince/backend/internal/compose/inquiries"
	"github.com/margince/margince/backend/internal/platform/database"
)

// newChatRouting hands out business chat conversations. The workflow engine,
// the automation store and the account row's settings all check plans with it.
func newChatRouting(db *database.DB) inquiries.ChatRouting {
	records := newContactsStore(db).WithShareRequests(contactShareRequests(db.Pool()))
	return inquiries.NewChatRouting(db, records, channelstore.New(db, nil, slog.Default(), installedRbacObjects()))
}

// NewChatConversationSettings reads and saves the conversation plans of
// business messaging accounts, as the account row's menu does.
func NewChatConversationSettings(db *database.DB) inquiries.ChatSettings {
	return inquiries.NewChatSettings(db, newChatRouting(db))
}
