// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The statement budget of the owed-verdict pass's three reads.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
)

// owedReadBudget is how long one of the pass's reads may run before Postgres
// cuts it. The unjudged backlog walks the whole waiting thread query, the
// stale read and the answered-request read scan a workspace's mail, and on a
// large mailbox each can pass the general StatementCeiling while still making
// progress. A cut read fails the workspace's pass and, through the
// installation walk, the hour's run.
//
// Two minutes is the pass's own bound: the job runs hourly and reads before
// any model call, so no connection is held across one.
const owedReadBudget = 2 * time.Minute

// owedReadTx is tx for a read the owed-verdict pass makes. The budget covers
// the transaction alone and ends with it.
func (s *Store) owedReadTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := database.BoundStatement(ctx, tx, owedReadBudget); err != nil {
			return err
		}
		return fn(tx)
	})
}
