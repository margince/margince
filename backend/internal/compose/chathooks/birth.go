// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chathooks

// The birth-time hook runs while a chat message is stored and may only hold it.
// Anything else it asks for is ignored whole, and a failure decides nothing.

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/mailhooks"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/pkg/extension"
)

const hookBirthHold = "birth_hold"

// withBirth are the units that registered the birth-time hook, in unit-name order.
func (u units) withBirth() []extension.Extension {
	return slices.DeleteFunc(u.withHooks(), func(unit extension.Extension) bool { return unit.ChatHooks.BirthHold == nil })
}

// runBirth asks each unit in order and stops at the first accepted hold, since
// a hold cannot be made stronger. A failed unit stops the chain and holds nothing.
func (u units) runBirth(ctx context.Context, view capture.ChatView) (bool, []capture.HookChange) {
	var changes []capture.HookChange
	for _, unit := range u.withBirth() {
		in := extension.ChatView{Provider: view.Provider, Channel: view.Channel, Sender: view.Sender, Text: view.Text}
		out, err := mailhooks.Call(ctx, func(c context.Context) (extension.ChatCounterparty, error) {
			return unit.ChatHooks.BirthHold(c, in, extension.ChatCounterparty{DisplayName: view.Sender})
		})
		base := capture.HookChange{Unit: string(unit.Name), Hook: hookBirthHold}
		if err != nil {
			slog.Warn("compose: a birth-time chat hook failed, so the message is stored without it", "unit", unit.Name, "err", err)
			base.Result = capture.HookFailed
			return false, append(changes, base)
		}
		if !out.Hold {
			continue
		}
		base.Reason, base.Effect = out.Reason, capture.EffectHeld
		base.Declared = slices.Contains(unit.ChatHooks.Reasons, out.Reason)
		asksMore := out.LinkOnly || out.LabelIDs != [extension.ChatLabelLimit]string{} ||
			(strings.TrimSpace(out.DisplayName) != "" && out.DisplayName != view.Sender)
		if !base.Declared || asksMore {
			base.Result = capture.HookIgnored
			changes = append(changes, base)
			continue
		}
		base.Result = capture.HookChanged
		return true, append(changes, base)
	}
	return false, changes
}
