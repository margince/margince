// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TraceCost includes failed provider attempts. An absent trace makes no claim about spend.
type TraceCost struct {
	Requests          int64 `json:"requests"`
	TokensIn          int64 `json:"tokens_in"`
	TokensOut         int64 `json:"tokens_out"`
	EstimatedMicroUSD int64 `json:"estimated_micro_usd"`
	Unknown           int64 `json:"unknown"`
}

// TraceCostsTx keeps unknown prices separate from calls with no cost.
func TraceCostsTx(ctx context.Context, tx pgx.Tx, traces []ids.UUID) (map[ids.UUID]TraceCost, error) {
	if err := auth.Require(ctx, "ai_diagnostics", principal.ActionRead); err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]TraceCost)
	if len(traces) == 0 {
		return out, nil
	}
	from, to := rateFallbacks()
	args := []any{from, to}
	rate := pricedRate("ac", len(args)-1, len(args))
	args = append(args, traces)
	sql := storekit.SQLf(`SELECT ac.correlation_id,count(*),sum(ac.tokens_in)::bigint,sum(ac.tokens_out)::bigint,
 coalesce(sum(%[1]s),0)::bigint,count(*) FILTER (WHERE %[2]s OR ac.tokens_in=0)
 FROM ai_call ac
 LEFT JOIN LATERAL (%[3]s) r ON true
 WHERE ac.correlation_id=ANY($%[4]d::uuid[]) AND NOT ac.cache_hit AND ac.tier<>''
 GROUP BY ac.correlation_id`, callCostMicroUSD("ac"), callUnpriced("ac"), rate, len(args))
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key ids.UUID
		var cost TraceCost
		if err := rows.Scan(&key, &cost.Requests, &cost.TokensIn, &cost.TokensOut, &cost.EstimatedMicroUSD, &cost.Unknown); err != nil {
			return nil, err
		}
		out[key] = cost
	}
	return out, rows.Err()
}
