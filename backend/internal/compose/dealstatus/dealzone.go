// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DealZones holds the zone each deal owner's standing is reckoned in. A deal's
// standing (its states, the due instants of date-only tasks, today and overdue)
// is the deal owner's day for every reader, stored or live. A deal with no owner,
// or an owner with no zone of their own, uses the installation's zone.
type DealZones struct {
	byOwner map[ids.UUID]*time.Location
}

// LoadDealZones reads the zones of all the owners together. A nil owner stands
// for a deal with no owner.
func LoadDealZones(ctx context.Context, tx pgx.Tx, owners ...*ids.UUID) (DealZones, error) {
	distinct := make(map[ids.UUID]bool, len(owners))
	for _, owner := range owners {
		distinct[ownerKey(owner)] = true
	}
	zones, err := dayrule.PersonalZones(ctx, tx, slices.Collect(maps.Keys(distinct)))
	return DealZones{byOwner: zones}, err
}

// For is the zone of the deal owner's day. LoadDealZones must have seen owner.
func (z DealZones) For(owner *ids.UUID) *time.Location {
	return z.byOwner[ownerKey(owner)]
}

func ownerKey(owner *ids.UUID) ids.UUID {
	if owner == nil {
		return ids.Nil
	}
	return *owner
}

// HomeDealZones keeps Home and the scheduled review on the same day for each forecast.
func HomeDealZones(ctx context.Context, tx pgx.Tx, portfolio []deals.HomeDeal) (DealZones, error) {
	owners := make([]*ids.UUID, 0, len(portfolio))
	for _, d := range portfolio {
		owners = append(owners, d.OwnerID)
	}
	return LoadDealZones(ctx, tx, owners...)
}
