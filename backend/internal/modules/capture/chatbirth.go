// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The birth-time chat hook. It runs in the birth decision, before the message
// row exists, and may only hold: it never widens who reads a message. Compose
// has run every unit with its error and time limit. Core writes the hold in the
// transaction that writes the row. A fault in that write never fails the capture.

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension"
)

// birthChatHold asks the birth-time hook whether to hold a chat message not yet
// stored. It reports false for anything but a chat message and for a failed,
// ignored or empty answer. The text is read only when the birth decision
// leaves the message open to the workspace. So the hook never sees a message
// that core would hide from a colleague.
func (s *Sink) birthChatHold(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision) bool {
	h := s.chatHooks
	if fields.Kind != ChatMessageKind || h.BirthHold == nil || h.BirthActive == nil || !h.BirthActive() {
		return false
	}
	sender := rec.Counterparty.ChannelIdentity
	view := ChatView{Provider: sender.Provider, Channel: rec.ThreadKey, Sender: rec.Counterparty.DisplayName}
	if s.openAtBirth(ctx, tx, fields, sender, birth) {
		view.Text = truncateChars(fields.Body, extension.ChatTextCharacters)
	}
	hold, changes := h.BirthHold(ctx, view)
	for _, c := range changes {
		slog.Info("capture: an extension hook answered for a chat message at birth",
			"unit", c.Unit, "hook", c.Hook, "reason", c.Reason, "declared", c.Declared, "result", c.Result)
	}
	return hold
}

// openAtBirth is whether the message would be born open to the whole workspace
// and its sender is not restricted, the same bar openChatText sets afterwards.
func (s *Sink) openAtBirth(ctx context.Context, tx pgx.Tx, fields ActivityFields, sender connector.ChannelIdentity, birth birthDecision) bool {
	if audience, _ := birth.bornAudience(); audience != audienceWorkspace ||
		ExplicitlyConfidential(fields.Subject) || ExplicitlyConfidential(fields.Body) {
		return false
	}
	var alias connector.ChannelIdentity
	if sender.Alias != nil {
		alias = *sender.Alias
	}
	var restricted bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM contact_channel_identity sender
		   WHERE sender.archived_at IS NULL
		     AND ((sender.provider = $1 AND sender.channel_user_id = $2)
		       OR (sender.provider = $3 AND sender.channel_user_id = $4))
		     AND `+auth.ContactRestrictedSQL("sender.contact_id")+`)`,
		sender.Provider, sender.ChannelUserID, alias.Provider, alias.ChannelUserID).Scan(&restricted)
	return err == nil && !restricted
}

func truncateChars(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}

// holdBornChatTx writes the hold the birth-time hook asked for, in the row's
// own transaction. It runs in a savepoint. A fault rolls back the hold alone,
// and the row is stored as core would without the hook.
func holdBornChatTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) {
	sp, err := tx.Begin(ctx)
	if err == nil {
		if _, err = holdChatMessageTx(ctx, sp, id); err != nil {
			err = errors.Join(err, sp.Rollback(ctx))
		} else {
			err = sp.Commit(ctx)
		}
	}
	if err != nil {
		slog.Warn("capture: an extension asked to hold a chat message at birth and the hold failed", "activity", id, "err", err)
	}
}
