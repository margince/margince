// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The lead rows of GET /home/deals, read by the contacts module.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeLeadSource binds Home's lead rows to the modules that own the facts.
type homeLeadSource struct {
	pool     *pgxpool.Pool
	contacts *contacts.Store
	now      func() time.Time
}

var _ attention.HomeLeadSource = homeLeadSource{}

func newHomeLeadSource(pool *pgxpool.Pool, now func() time.Time) homeLeadSource {
	return homeLeadSource{pool: pool, contacts: newContactsStore(InstallationDB(pool)), now: now}
}

// HomeLeads reads the reader's leads in one transaction.
func (h homeLeadSource) HomeLeads(ctx context.Context) ([]contacts.HomeLead, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return nil, auth.RequireMember(ctx)
	}
	var leads []contacts.HomeLead
	err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) (err error) {
		leads, err = h.contacts.HomeLeadsTx(ctx, tx, actor.UserID, h.now().UTC(), sdrTeamSeatSQL)
		return err
	})
	return leads, err
}
