// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The statement budget of the owed-verdict pass's three reads.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// owedReadBudget is how long one of the pass's reads may run before Postgres
// cuts it. On a large mailbox each read can pass the general StatementCeiling
// while still making progress, and a cut read fails the hour's whole run.
// The reads come before any model call, so no connection waits on one.
const owedReadBudget = 2 * time.Minute

// owedReadTx is tx for a read the owed-verdict pass makes. The budget covers
// the transaction alone and ends with it.
func (s *Store) owedReadTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		err := database.BoundStatement(ctx, tx, owedReadBudget)
		if err == nil {
			err = fn(tx)
		}
		return err
	})
}

// requireSystemReader admits only the system principal. These reads hand a
// customer's mail to a model, so no other principal may reach them.
func requireSystemReader(ctx context.Context) error {
	if actor, ok := principal.Actor(ctx); !ok || actor.Type != principal.PrincipalSystem {
		return apperrors.ErrPermissionDenied
	}
	return auth.Require(ctx, "activity", principal.ActionRead)
}
