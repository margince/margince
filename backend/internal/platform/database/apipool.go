// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package database

import (
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// APIMinConnections lets one request hold a work lease's connection while the
// work opens its transaction on another.
const APIMinConnections = 2

// CheckAPIPoolSize refuses an api pool below that floor. A smaller pool leaves
// the work waiting for the connection only its own lease's release can free.
func CheckAPIPoolSize(cfg *pgxpool.Config) error {
	if cfg.MaxConns < APIMinConnections {
		return errors.New("pg: the api pool needs at least two connections, one for a work lease and one for its transaction; raise pool_max_conns in the DSN")
	}
	return nil
}
