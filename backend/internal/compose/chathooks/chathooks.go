// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package chathooks serves the chat-capture hook the registered units declare.
package chathooks

// This adapter owns the unit order and the failure rule. What core insists on
// afterwards is in capture/chathooks.go.

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/mailhooks"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/pkg/extension"
)

const hookCounterparty = "counterparty"

// units reads the served units at each hook, because capture is composed before
// the units are registered.
type units struct {
	served func() []extension.Extension
}

// New is the chat hook of the units that served lists.
func New(served func() []extension.Extension) capture.ChatHooks {
	u := units{served: served}
	return capture.ChatHooks{
		Active: func() bool { return len(u.withHook()) > 0 }, Counterparty: u.run,
		BirthActive: func() bool { return len(u.withBirth()) > 0 }, BirthHold: u.runBirth,
	}
}

// withHooks are the units that set any chat hook, in unit-name order.
func (u units) withHooks() []extension.Extension {
	found := slices.DeleteFunc(slices.Clone(u.served()), func(unit extension.Extension) bool {
		h := unit.ChatHooks
		return h.Counterparty == nil && h.BirthHold == nil && h.RecapInput == nil && h.RecapOutput == nil
	})
	slices.SortFunc(found, func(a, b extension.Extension) int { return cmp.Compare(a.Name, b.Name) })
	return found
}

// withHook are the units that registered the counterparty hook, in unit-name order.
func (u units) withHook() []extension.Extension {
	return slices.DeleteFunc(u.withHooks(), func(unit extension.Extension) bool { return unit.ChatHooks.Counterparty == nil })
}

func (u units) run(ctx context.Context, view capture.ChatView, who capture.ChatCounterparty) (capture.ChatCounterparty, []capture.HookChange) {
	var changes []capture.HookChange
	for _, unit := range u.withHook() {
		in := extension.ChatView{Provider: view.Provider, Channel: view.Channel, Sender: view.Sender, Text: view.Text}
		out, err := mailhooks.Call(ctx, func(c context.Context) (extension.ChatCounterparty, error) {
			return unit.ChatHooks.Counterparty(c, in, extension.ChatCounterparty{DisplayName: who.DisplayName, LinkOnly: who.LinkOnly, Hold: who.Hold, LabelIDs: labelSlots(who.LabelIDs)})
		})
		base := capture.HookChange{Unit: string(unit.Name), Hook: hookCounterparty}
		if err != nil {
			slog.Warn("compose: a chat hook failed, so the message is filed without it", "unit", unit.Name, "err", err)
			base.Result = capture.HookFailed
			return who, append(changes, base)
		}
		if out.LinkOnly == who.LinkOnly && (!out.Hold || who.Hold) && keepsName(who, out) && len(addLabels(who.LabelIDs, out.LabelIDs)) == len(who.LabelIDs) {
			slog.Info("compose: a chat hook answered without a change", "unit", unit.Name)
			continue
		}
		base.Reason, base.Result = out.Reason, capture.HookChanged
		base.Effect = effectOf(who, out)
		base.Declared = slices.Contains(unit.ChatHooks.Reasons, out.Reason)
		if !base.Declared {
			base.Result = capture.HookIgnored
		}
		labels := addLabels(who.LabelIDs, out.LabelIDs)
		base.LabelIDs = labels[len(who.LabelIDs):]
		changes = append(changes, base)
		if base.Result == capture.HookChanged {
			who = capture.ChatCounterparty{DisplayName: out.DisplayName, LinkOnly: who.LinkOnly || out.LinkOnly || out.Hold, Hold: who.Hold || out.Hold, LabelIDs: labels}
			if strings.TrimSpace(out.DisplayName) == "" {
				who.DisplayName = view.Sender
			}
		}
	}
	return who, changes
}

// effectOf names what one unit's answer asked for, against what it was given.
func effectOf(before capture.ChatCounterparty, out extension.ChatCounterparty) string {
	switch {
	case out.Hold && !before.Hold:
		return capture.EffectHeld
	case out.LinkOnly && !before.LinkOnly:
		return capture.EffectLinkOnly
	}
	if keepsName(before, out) && len(addLabels(before.LabelIDs, out.LabelIDs)) > len(before.LabelIDs) {
		return capture.EffectLabeled
	}
	return capture.EffectRenamed
}

// keepsName is whether an answer leaves the name alone: blank, or as it was given.
func keepsName(before capture.ChatCounterparty, out extension.ChatCounterparty) bool {
	return strings.TrimSpace(out.DisplayName) == "" || out.DisplayName == before.DisplayName
}

// labelSlots lays the chosen ids into the hook's fixed slots.
func labelSlots(chosen []string) (slots [extension.ChatLabelLimit]string) {
	copy(slots[:], chosen)
	return slots
}

// addLabels keeps what is already chosen and adds the new ids, without repeats
// and without empty slots, up to extension.ChatLabelLimit. One id in two
// spellings is a repeat, because the filing compares parsed ids.
func addLabels(have []string, add [extension.ChatLabelLimit]string) []string {
	out := slices.Clone(have)
	for _, id := range add {
		if parsed, err := ids.Parse(id); err == nil {
			id = parsed.String()
		}
		if id != "" && len(out) < extension.ChatLabelLimit && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
