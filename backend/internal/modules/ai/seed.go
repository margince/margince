// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// SeedWorkspaceDefaultsTx plants the starting ai_model_rate price sheet
// (SeedModelRates) for the current workspace, inside the bootstrap
// transaction (C5 atomicity: a failed seed rolls the whole tenant back —
// the same package-func pattern as automation.SeedStarterAutomationsTx /
// consent.SeedDefaultPurposesTx). now anchors every seeded row's
// effective_date — the day the workspace was provisioned is a
// reasonable, reproducible starting point for a fresh price sheet
// (ADR-0067); an operator who disagrees corrects it the same fx_rate-style
// way as any other rate row, by adding a new effective-dated row.
//
// This is the single application point for the SeedModelRates price sheet —
// every workspace gets its rates here at provisioning, and SeedModelRates
// stays the one place to edit a rate (no hand-mirrored migration copy to
// keep in sync). Idempotent (ON CONFLICT ... DO NOTHING on the table's
// (provider, model_id, effective_date) uniqueness): a rerun
// never double-inserts.
//
// The lane comes from the sheet too, so a fresh workspace can tell a chat model
// from an embedder the moment it is provisioned — which is what the routing
// form's picker reads, and the reason a seeded embedder must never land as the
// column default.
func SeedWorkspaceDefaultsTx(ctx context.Context, tx pgx.Tx, now time.Time) error {
	var day time.Time
	if err := tx.QueryRow(ctx, `SELECT `+occurredday.TodaySQL("$1::timestamptz"), now).Scan(&day); err != nil {
		return fmt.Errorf("ai: reading the installation's day for the seed rates: %w", err)
	}
	rates := SeedModelRates(day)
	if day.Before(flashStandardDay) {
		rates = append(rates, geminiStandardRate(flashStandardDay, gemini38Flash))
	}
	if day.Before(geminiWriteDay) {
		for _, id := range []string{geminiHelium, geminiHydrogen} {
			rates = append(rates, geminiStandardRate(geminiWriteDay, id))
		}
	}
	for _, r := range rates {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ai_model_rate (
				provider, model_id,
				input_per_mtok_microusd, output_per_mtok_microusd,
				cache_read_per_mtok_microusd, cache_write_per_mtok_microusd,
				effective_date, lane, source,
				long_context_above_tokens, long_context_input_per_mtok_microusd,
				long_context_output_per_mtok_microusd, long_context_cache_read_per_mtok_microusd,
				long_context_cache_write_per_mtok_microusd
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'seed', $9, $10, $11, $12, $13)
			ON CONFLICT (provider, model_id, effective_date) DO NOTHING`,
			append([]any{r.Provider, r.ModelID,
				r.InputPerMTokMicroUSD, r.OutputPerMTokMicroUSD,
				r.CacheReadPerMTokMicroUSD, r.CacheWritePerMTokMicroUSD,
				r.EffectiveDate, string(r.Lane)}, bandArgs(r.LongContext)...)...); err != nil {
			return fmt.Errorf("ai: seed workspace default rates: %w", err)
		}
	}
	return nil
}

// bandArgs are the five long-context band columns of a seeded row, all nil for
// a row with one flat price.
func bandArgs(b *ContextBand) []any {
	if b == nil {
		return []any{nil, nil, nil, nil, nil}
	}
	return []any{b.AboveTokens, b.InputPerMTokMicroUSD, b.OutputPerMTokMicroUSD,
		b.CacheReadPerMTokMicroUSD, b.CacheWritePerMTokMicroUSD}
}
