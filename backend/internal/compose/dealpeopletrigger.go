// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealpeople"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

// NewDealPeopleTrigger builds the cg:deal-people consumer for a worker role.
func NewDealPeopleTrigger(pool *pgxpool.Pool, logger *slog.Logger) *dealpeople.Trigger {
	return dealpeople.New(pool, contacts.NewStore(InstallationDB(pool)), logger)
}
