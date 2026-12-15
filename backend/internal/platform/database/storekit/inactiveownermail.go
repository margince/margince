// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"fmt"
	"maps"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// inactiveOwnerSQL is a seat that can no longer sign in and was not removed: a
// removed seat's addresses stay unclaimed.
const inactiveOwnerSQL = `u.id = ANY($1) AND u.removed_at IS NULL AND NOT (`

// InactiveOwnerMailIdentities gives each listed seat that is suspended,
// deactivated or archived the addresses it held, keyed by seat as
// UnambiguousMailSeatIdentities is. The workspace map never holds such a seat.
// An address that map gives to a seat, or reserves, stays out, so the live
// colleague who answers for it keeps it. A live or invited seat gets nothing.
func InactiveOwnerMailIdentities(ctx context.Context, tx pgx.Tx, owners []ids.UUID) (map[string][]string, error) {
	if len(owners) == 0 {
		return map[string][]string{}, nil
	}
	workspace, err := readMailSeatIdentities(ctx, tx)
	if err != nil {
		return nil, err
	}
	taken := mailSeatClaims(workspace)
	inactive := inactiveOwnerSQL + workforce.ActivatableMemberSQL("u") + `)`
	// A standing's request and task reads ask for the same owners in one transaction.
	key := mailSeatIdentitiesMemo + ":inactive:" + fmt.Sprint(owners)
	records, err := RememberCaptureFact(ctx, tx, key, func() ([]mailSeatIdentity, error) {
		return queryMailSeatIdentities(ctx, tx, mailSeatFilter{logins: inactive, claims: inactive, args: []any{owners}})
	})
	if err != nil {
		return nil, err
	}
	bySeat := map[string][]mailSeatIdentity{}
	for _, record := range records {
		bySeat[record.seat] = append(bySeat[record.seat], record)
	}
	out := map[string][]string{}
	// Each seat is folded alone: two inactive owners of one address each
	// answer for it on their own deals, which no live colleague shares.
	for _, own := range bySeat {
		held := map[string]string{}
		for address, seat := range mailSeatClaims(own) {
			if _, claimed := taken[address]; !claimed {
				held[address] = seat
			}
		}
		maps.Copy(out, seatSpellings(held))
	}
	return out, nil
}

// WithOwnerMailIdentitiesSQL is the bound identity map with one seat's entry
// from owners added, for a statement whose rows each name their own seat. owner
// is a uuid SQL expression. owners holds no seat that identities holds, so the
// merge only adds an entry and never replaces a live seat's addresses.
func WithOwnerMailIdentitiesSQL(identities, owners, owner string) string {
	key := "(" + owner + ")::text"
	return "(CASE WHEN " + owners + " ? " + key + " THEN " + identities + " || jsonb_build_object(" + key + ", " +
		owners + " -> " + key + ") ELSE " + identities + " END)"
}
