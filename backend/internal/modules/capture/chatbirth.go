// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The birth-time chat hook. It runs in the capture transaction right after core
// inserts a new message row, and may only hold: it never widens who reads a
// message. Compose has run every unit with its error and time limit. Core writes
// the hold in that same transaction. A fault in that write never fails the capture.

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension"
)

// birthChatHold asks the birth-time hook whether to hold a chat message this
// capture just inserted. It reports false for anything but a chat message and
// for a failed, ignored or empty answer. It also reports false, without asking,
// for a message the birth decision does not leave open to the workspace. So the
// hook never sees a message that core would hide from a colleague.
func (s *Sink) birthChatHold(ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision) bool {
	h := s.chatHooks
	if fields.Kind != ChatMessageKind || h.BirthHold == nil || h.BirthActive == nil || !h.BirthActive() {
		return false
	}
	sender := rec.Counterparty.ChannelIdentity
	if !s.openAtBirth(ctx, tx, id, fields, sender, birth) {
		return false
	}
	view := ChatView{
		Provider: sender.Provider, Channel: rec.ThreadKey, Sender: rec.Counterparty.DisplayName,
		Text: textcut.Runes(fields.Body, extension.ChatTextCharacters),
	}
	hold, changes := h.BirthHold(ctx, view)
	for _, c := range changes {
		reason := "undeclared"
		if c.Declared {
			reason = c.Reason
		}
		slog.Info("capture: an extension hook answered for a chat message at birth",
			"unit", c.Unit, "hook", c.Hook, "reason", reason, "declared", c.Declared, "result", c.Result)
	}
	return hold
}

// openAtBirth is whether the message would be born open to the whole workspace
// and no participant is restricted, the same bar openChatText sets afterwards.
func (s *Sink) openAtBirth(ctx context.Context, tx pgx.Tx, id ids.ActivityID, fields ActivityFields, sender connector.ChannelIdentity, birth birthDecision) bool {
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
		     AND `+auth.ContactRestrictedSQL("sender.contact_id")+`)
		OR (SELECT `+auth.ActivityRestrictedSQL("a.id")+` FROM activity a WHERE a.id = $5)`,
		sender.Provider, sender.ChannelUserID, alias.Provider, alias.ChannelUserID, id).Scan(&restricted)
	return err == nil && !restricted
}

// holdBornChatTx writes the hold the birth-time hook asked for, in the row's
// own transaction, and reports whether the hold took effect. It runs in a
// savepoint. A fault rolls back the hold alone, and the row is stored as core
// would without the hook. A message no seat imported is not held, and is logged.
func holdBornChatTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (held bool) {
	sp, err := tx.Begin(ctx)
	if err == nil {
		if held, err = holdChatMessageTx(ctx, sp, id); err != nil {
			held, err = false, errors.Join(err, sp.Rollback(ctx))
		} else {
			err = sp.Commit(ctx)
		}
	}
	if err != nil {
		slog.Warn("capture: an extension asked to hold a chat message at birth and the hold failed", "activity", id, "err", err)
		return false
	}
	if !held {
		slog.Warn("capture: an extension asked to hold a chat message at birth and no seat imported it", "activity", id)
	}
	return held
}
