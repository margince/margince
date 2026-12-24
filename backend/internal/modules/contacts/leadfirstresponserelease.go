// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Taking back a first-response stamp that a call outcome wrote.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ReleaseFirstResponse sets the live lead's first-response stamp to the earliest
// remaining touch that answers it, or clears it when none is left.
// An undone call outcome calls it after its call is archived. A stamp that only
// that call explained goes, and a later response keeps the lead answered.
func (s *Store) ReleaseFirstResponse(ctx context.Context, leadID ids.LeadID, now time.Time) error {
	if err := auth.Require(ctx, "lead", principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureWritableLive(ctx, tx, "lead", leadID.UUID); err != nil {
			return err
		}
		lock, err := storekit.LockRow(ctx, tx, "lead", leadID.UUID, storekit.LiveOnly)
		if err != nil {
			return err
		}
		_, err = restampFromTouchesTx(ctx, tx, lock, leadID, now)
		return err
	})
}

// restampFromTouchesTx moves the stamp of the locked lead to the earliest live
// touch that answers it by now, or clears it when there is none. It says whether
// the stamp moved. A lead with no stamp keeps none.
func restampFromTouchesTx(ctx context.Context, tx pgx.Tx, lock storekit.RowLock, leadID ids.LeadID, now time.Time) (bool, error) {
	var stamp *time.Time
	var created time.Time
	if err := tx.QueryRow(ctx, `SELECT first_response_at, created_at FROM lead WHERE id = $1`, leadID).Scan(&stamp, &created); err != nil {
		return false, err
	}
	if stamp == nil {
		return false, nil
	}
	touches, err := leadTouchesFor(ctx, tx, leadID, endOfTime)
	if err != nil {
		return false, err
	}
	earliest := earliestFirstResponse(touches, created, now)
	if earliest != nil && earliest.Equal(*stamp) {
		return false, nil
	}
	p := storekit.NewPatch()
	p.Set(firstResponseColumn, stamp, earliest)
	if err := p.ApplyLocked(ctx, tx, lock); err != nil {
		return false, err
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "lead", leadID.UUID, p.Before(), p.After())
	if err != nil {
		return false, err
	}
	return true, storekit.EmitEvent(ctx, tx, auditID, leadID.UUID, eventsapi.PublicEventLeadUpdated{
		ChangedFields: map[string]any{eventKeyDelta: p.Moved()},
	})
}

// earliestFirstResponse is the stamp of the earliest touch that answers the lead
// by now, or nil when no touch does.
func earliestFirstResponse(touches []leadResponseTouch, created, now time.Time) *time.Time {
	var earliest *time.Time
	for _, t := range touches {
		at, answered := touchFirstResponse(t, created, now)
		if isFirstResponseActivity(t) && answered && (earliest == nil || at.Before(*earliest)) {
			earliest = &at
		}
	}
	return earliest
}

// touchFirstResponse is the stamp this touch writes on a lead created at
// created, and whether the touch has answered by now.
func touchFirstResponse(t leadResponseTouch, created, now time.Time) (time.Time, bool) {
	return firstResponseStamp(t.respondedAt, created), !t.respondedAt.After(now)
}
