// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The place an extension may adjust how a captured chat message is filed under
// its sender. Compose has already run every unit's hook in order, with its error
// and time limit. This file holds what core insists on afterwards: a hook may
// only narrow, so the contact is never created where core would not create one.

import (
	"context"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension"
)

// ChatView is what a hook may read about one chat message. Text is empty
// unless the message is open to the whole workspace.
type ChatView struct {
	Provider string
	Channel  string
	Sender   string
	Text     string
}

// ChatCounterparty is how core will file a chat message under its sender.
type ChatCounterparty struct {
	DisplayName string
	LinkOnly    bool
}

// ChatHooks is the one hook point. A nil function is no hook, and a hook that
// reports itself not Active costs the capture nothing, not even a read.
type ChatHooks struct {
	Active       func() bool
	Counterparty func(context.Context, ChatView, ChatCounterparty) (ChatCounterparty, []HookChange)
}

// WithChatHooks returns a copy wired to the chat hook.
func (s *Sink) WithChatHooks(h ChatHooks) *Sink {
	c := *s
	c.chatHooks = h
	return &c
}

// adjustChatCounterparty runs the hook over the request core is about to make.
// A failed or ignored answer leaves the request as core built it, and a change
// never clears LinkOnly or leaves the name empty.
func (s *Sink) adjustChatCounterparty(ctx context.Context, rec connector.NormalizedRecord, ref ids.UUID, req EnsureChannelRequest) EnsureChannelRequest {
	h := s.chatHooks
	if h.Counterparty == nil || h.Active == nil || !h.Active() {
		return req
	}
	view := ChatView{
		Provider: req.Identity.Provider, Channel: rec.ThreadKey, Sender: req.DisplayName,
		Text: s.openChatText(ctx, rec, ref),
	}
	out, changes := h.Counterparty(ctx, view, ChatCounterparty{DisplayName: req.DisplayName, LinkOnly: req.LinkOnly})
	for _, c := range changes {
		slog.Info("capture: an extension hook answered for a chat message",
			"unit", c.Unit, "hook", c.Hook, "reason", c.Reason, "declared", c.Declared, "result", c.Result)
	}
	if hookFailed(changes) || len(hookChanges(changes)) == 0 {
		return req
	}
	req.LinkOnly = req.LinkOnly || out.LinkOnly
	if name := strings.TrimSpace(out.DisplayName); name != "" {
		req.DisplayName = name
	}
	return req
}

// openChatText is the start of the message's text, and empty when the message is
// held to fewer than the whole workspace or carries a confidentiality marker.
// A hook then sees who wrote and where, and never what a colleague may not read.
func (s *Sink) openChatText(ctx context.Context, rec connector.NormalizedRecord, activity ids.UUID) string {
	fields, ok := rec.Fields.(ActivityFields)
	if !ok || ExplicitlyConfidential(fields.Subject) || ExplicitlyConfidential(fields.Body) {
		return ""
	}
	var audience string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT audience FROM activity WHERE id = $1`, activity).Scan(&audience)
	})
	if err != nil || audience != audienceWorkspace {
		return ""
	}
	return cutRunes(fields.Body, extension.ChatTextCharacters)
}

func cutRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit])
}
