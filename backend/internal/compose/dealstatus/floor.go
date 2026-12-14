// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// withinFloor says a model wrote for the deal less than modelCallFloor ago,
// for this card or for the Home sentence. A read that fails says no.
func (s *Service) withinFloor(ctx context.Context, dealID ids.DealID, now time.Time) bool {
	var last time.Time
	var found bool
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) (err error) {
		last, found, err = generatedsummary.LastModelCallTx(ctx, tx, dealID.UUID)
		return err
	})
	return err == nil && found && now.Sub(last) < modelCallFloor
}
