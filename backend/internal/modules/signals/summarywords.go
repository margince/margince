// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

import (
	"context"
	"encoding/json"

	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// WordedSummary is what a producer reads back out of a summary's stored parts.
type WordedSummary struct {
	Text string
	// TechnicalChange is set for a technical change only.
	TechnicalChange *signalsapi.SignalTechnicalChange
}

// SummaryWords words a summary from its stored parts, false for a kind or parts
// it does not know. Compose supplies it, because the producers own the wording.
// An empty lang is a reader who chose none: Text is then unused, and every name
// in TechnicalChange stays as it was stored.
type SummaryWords func(lang textlang.Lang, kind string, params json.RawMessage) (WordedSummary, bool)

// ForReader words the summary in the caller's chosen language when the row kept
// its parts. Otherwise it is the stored text, already in the base language.
func (words SummaryWords) ForReader(ctx context.Context, kind string, params json.RawMessage, stored string) string {
	return words.read(ctx, kind, params, stored).Text
}

func (words SummaryWords) read(ctx context.Context, kind string, params json.RawMessage, stored string) WordedSummary {
	if words == nil || len(params) == 0 {
		return WordedSummary{Text: stored}
	}
	var lang textlang.Lang
	if actor, ok := principal.Actor(ctx); ok && textlang.Known(actor.Locale) {
		lang = textlang.Lang(actor.Locale)
	}
	worded, ok := words(lang, kind, params)
	if !ok {
		return WordedSummary{Text: stored}
	}
	if lang == "" || worded.Text == "" {
		worded.Text = stored
	}
	return worded
}

func (words SummaryWords) reword(ctx context.Context, sig signalsapi.Signal, params json.RawMessage) signalsapi.Signal {
	worded := words.read(ctx, sig.Kind, params, sig.Summary)
	sig.Summary, sig.TechnicalChange = worded.Text, worded.TechnicalChange
	return sig
}
