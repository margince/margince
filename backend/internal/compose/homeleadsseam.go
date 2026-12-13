// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The lead rows of GET /home/deals. The contacts module reads the leads and the
// deals module says which contacts sit on the deals Home lists. A lead who is
// one of those contacts is shown under the deal only.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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

// HomeLeads reads the reader's leads in one transaction and drops each lead who
// is a contact on one of onDeals.
func (h homeLeadSource) HomeLeads(ctx context.Context, onDeals []ids.UUID) ([]contacts.HomeLead, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return nil, auth.RequireMember(ctx)
	}
	var out []contacts.HomeLead
	err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
		leads, err := h.contacts.HomeLeadsTx(ctx, tx, actor.UserID, h.now().UTC())
		if err != nil {
			return err
		}
		out, err = withoutDealContacts(ctx, tx, leads, onDeals)
		return err
	})
	return out, err
}

// withoutDealContacts leaves out the leads whose address a contact of the given
// deals holds. Without a deal read, or a deal grant, nothing is left out.
func withoutDealContacts(ctx context.Context, tx pgx.Tx, leads []contacts.HomeLead, onDeals []ids.UUID) ([]contacts.HomeLead, error) {
	var candidates []ids.ContactID
	for _, lead := range leads {
		for _, id := range lead.ContactIDs {
			candidates = append(candidates, ids.From[ids.ContactKind](id))
		}
	}
	if len(candidates) == 0 || len(onDeals) == 0 || !auth.ReadGranted(ctx, "deal") {
		return leads, nil
	}
	seated, err := deals.OpenDealContactsOn(ctx, tx, candidates, onDeals)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		// A seat that may not read who sits on a deal cannot be told, so the lead stays.
		return leads, nil
	}
	if err != nil {
		return nil, err
	}
	kept := leads[:0]
	for _, lead := range leads {
		onDeal := false
		for _, id := range lead.ContactIDs {
			onDeal = onDeal || seated[id]
		}
		if !onDeal {
			kept = append(kept, lead)
		}
	}
	return kept, nil
}
