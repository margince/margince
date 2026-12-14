// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// DealZones holds the zone each deal owner's standing is reckoned in. A deal's
// standing (its states, the due instants of date-only tasks, today and overdue)
// is the deal owner's day for every reader, stored or live. A deal with no owner,
// or an owner with no zone of their own, uses the installation's zone.
type DealZones struct {
	byOwner map[ids.UUID]*time.Location
}

// LoadDealZones reads the zone of each distinct owner once. A nil owner stands
// for a deal with no owner.
func LoadDealZones(ctx context.Context, tx pgx.Tx, owners ...*ids.UUID) (DealZones, error) {
	zones := DealZones{byOwner: make(map[ids.UUID]*time.Location, len(owners))}
	for _, owner := range owners {
		key := ownerKey(owner)
		if _, done := zones.byOwner[key]; done {
			continue
		}
		loc, err := dayrule.Zone(ctx, tx, occurredday.Personal, key)
		if err != nil {
			return DealZones{}, err
		}
		zones.byOwner[key] = loc
	}
	return zones, nil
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
