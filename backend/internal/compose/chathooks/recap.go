// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chathooks

// The recap hooks. Like the counterparty hook they run in unit-name order, each
// seeing the previous result, and a failure decides nothing and ends the chain.

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
	"github.com/margince/margince/backend/internal/compose/chatsync"
	"github.com/margince/margince/backend/internal/compose/mailhooks"
	"github.com/margince/margince/backend/pkg/extension"
)

const (
	hookRecapInput  = "recap_input"
	hookRecapOutput = "recap_output"
)

// NewRecap is the recap hooks of the units that served lists.
func NewRecap(served func() []extension.Extension) chatsync.RecapHooks {
	u := units{served: served}
	return chatsync.RecapHooks{Facts: u.recapFacts, Note: u.recapNote}
}

// recapUnits are the units that set the recap hook of this kind, in unit-name order.
func (u units) recapUnits(has func(extension.ChatHooks) bool) []extension.Extension {
	return slices.DeleteFunc(u.withHooks(), func(unit extension.Extension) bool { return !has(unit.ChatHooks) })
}

func logRecap(unit extension.Extension, hook, reason, result string) {
	slog.Info("compose: a recap hook answered", "unit", unit.Name, "hook", hook, "reason", reason,
		"declared", slices.Contains(unit.ChatHooks.Reasons, reason), "result", result)
}

func (u units) recapFacts(ctx context.Context, s chatsync.RecapSubject) []string {
	var added []string
	view := extension.RecapView{Provider: s.Provider, Channel: s.Channel, Record: s.Record}
	for _, unit := range u.recapUnits(func(h extension.ChatHooks) bool { return h.RecapInput != nil }) {
		out, err := mailhooks.Call(ctx, func(c context.Context) (extension.RecapFacts, error) {
			return unit.ChatHooks.RecapInput(c, view, extension.RecapFacts{})
		})
		if err != nil {
			slog.Warn("compose: a recap hook failed, so the recap is made without it", "unit", unit.Name, "hook", hookRecapInput, "err", err)
			return added
		}
		if len(out.Add) == 0 {
			continue
		}
		if !slices.Contains(unit.ChatHooks.Reasons, out.Reason) || !factsWithinBounds(out.Add) {
			logRecap(unit, hookRecapInput, out.Reason, "ignored")
			continue
		}
		logRecap(unit, hookRecapInput, out.Reason, "changed")
		added = append(added, out.Add...)
	}
	return added
}

func factsWithinBounds(lines []string) bool {
	return len(lines) <= extension.RecapFactLines && !slices.ContainsFunc(lines, func(l string) bool {
		return strings.TrimSpace(l) == "" || len([]rune(l)) > extension.RecapFactCharacters
	})
}

func (u units) recapNote(ctx context.Context, s chatsync.RecapSubject, reply chatsummary.Reply) chatsummary.Reply {
	view := extension.RecapView{Provider: s.Provider, Channel: s.Channel, Record: s.Record}
	for _, unit := range u.recapUnits(func(h extension.ChatHooks) bool { return h.RecapOutput != nil }) {
		in := extension.RecapNote{Title: reply.Title, Summary: reply.Summary, Decisions: slices.Clone(reply.Decisions), OpenQuestions: slices.Clone(reply.OpenQuestions)}
		out, err := mailhooks.Call(ctx, func(c context.Context) (extension.RecapNote, error) {
			return unit.ChatHooks.RecapOutput(c, view, in)
		})
		if err != nil {
			slog.Warn("compose: a recap hook failed, so the recap is written without it", "unit", unit.Name, "hook", hookRecapOutput, "err", err)
			continue
		}
		changed := out.Title != in.Title || out.Summary != in.Summary || !slices.Equal(out.Decisions, in.Decisions) || !slices.Equal(out.OpenQuestions, in.OpenQuestions)
		if !changed && !out.Hold {
			continue
		}
		if !slices.Contains(unit.ChatHooks.Reasons, out.Reason) {
			logRecap(unit, hookRecapOutput, out.Reason, "ignored")
			continue
		}
		// A hold never depends on the text: an out-of-bounds change is dropped alone.
		if out.Hold && reply.HeldBy == "" {
			reply.HeldBy = string(unit.Name)
		}
		if changed && !noteWithinBounds(out) {
			logRecap(unit, hookRecapOutput, out.Reason, "ignored")
			continue
		}
		result := "changed"
		if out.Hold {
			result = "held"
		}
		logRecap(unit, hookRecapOutput, out.Reason, result)
		if changed {
			reply.Title, reply.Summary, reply.Decisions, reply.OpenQuestions = strings.TrimSpace(out.Title), strings.TrimSpace(out.Summary), out.Decisions, out.OpenQuestions
		}
	}
	return reply
}

// noteWithinBounds refuses a note that is blank or larger than the bounds, so a
// hook can reword a recap and never swell or empty one.
func noteWithinBounds(n extension.RecapNote) bool {
	title, summary := []rune(strings.TrimSpace(n.Title)), []rune(strings.TrimSpace(n.Summary))
	if len(title) == 0 || len(title) > extension.RecapTitleCharacters || len(summary) == 0 || len(summary) > extension.RecapTextCharacters {
		return false
	}
	for _, list := range [][]string{n.Decisions, n.OpenQuestions} {
		if len(list) > extension.RecapListItems || slices.ContainsFunc(list, func(item string) bool {
			return strings.TrimSpace(item) == "" || len([]rune(item)) > extension.RecapItemCharacters
		}) {
			return false
		}
	}
	return true
}
