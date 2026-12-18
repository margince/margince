// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// attentionPromiseAudience tells the queue whether a promise's source names
// someone outside the company, by the own-domain rule the reply path uses.
type attentionPromiseAudience struct {
	store *activities.Store
	own   ColleagueDomains
}

func newAttentionPromiseAudience(pool *pgxpool.Pool, store *activities.Store) attentionPromiseAudience {
	return attentionPromiseAudience{store: store, own: ColleagueDomainsFor(pool)}
}

func (a attentionPromiseAudience) OutsideAddressees(ctx context.Context, sources []ids.UUID) (map[ids.UUID]bool, error) {
	covers, err := a.own.Covers(ctx)
	if err != nil {
		return nil, err
	}
	return a.store.OutsideAddressees(ctx, sources, covers)
}
