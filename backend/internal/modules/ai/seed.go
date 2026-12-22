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

// SeedWorkspaceDefaultsTx plants WorkspaceSeedRates inside the bootstrap
// transaction, so a failed seed rolls the whole tenant back. The rows start on
// the installation's day of now, and a rerun inserts nothing twice.
//
// Each row carries its lane, because the routing form's picker reads it to
// tell a chat model from an embedder.
func SeedWorkspaceDefaultsTx(ctx context.Context, tx pgx.Tx, now time.Time) error {
	var day time.Time
	if err := tx.QueryRow(ctx, `SELECT `+occurredday.TodaySQL("$1::timestamptz"), now).Scan(&day); err != nil {
		return fmt.Errorf("ai: reading the installation's day for the seed rates: %w", err)
	}
	for _, r := range WorkspaceSeedRates(day) {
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

// WorkspaceSeedRates is SeedModelRates plus each announced Gemini rate change
// still ahead of day. A new workspace then prices those calls the way an
// existing one does after the core migration added the same rows.
func WorkspaceSeedRates(day time.Time) []ModelRate {
	rates := SeedModelRates(day)
	if day.Before(flashStandardDay) {
		rates = append(rates, geminiStandardRate(flashStandardDay, gemini38Flash))
	}
	if day.Before(geminiWriteDay) {
		for _, id := range []string{geminiHelium, geminiHydrogen} {
			rates = append(rates, geminiStandardRate(geminiWriteDay, id))
		}
	}
	return rates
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
