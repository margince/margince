// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Taking back a first-response stamp that a call outcome wrote.

import (
	"context"
	"errors"
	"fmt"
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
// touch that answers it by now. A mark a colleague made by hand counts as one.
// With neither, it clears the stamp. It says whether the stamp moved. A lead with
// no stamp keeps none.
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
	mark, err := displacedMark(ctx, tx, leadID)
	if err != nil {
		return false, err
	}
	marked := mark != nil && (earliest == nil || mark.At.Before(*earliest))
	if marked {
		earliest = &mark.At
	}
	if earliest != nil && earliest.Equal(*stamp) {
		return false, nil
	}
	p := storekit.NewPatch()
	p.Set(firstResponseColumn, stamp, earliest)
	if marked {
		p.Set(firstResponseMarkedByColumn, nil, mark.By)
	}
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

// handMark is a first response a colleague recorded by moving the lead's status.
type handMark struct {
	At time.Time
	By ids.UUID
}

// displacedMark is the earliest hand mark that an earlier touch replaced on this
// lead, or on one merged into it. The audit trail holds it. There is none once a
// colleague has put the lead back to New, which takes the mark back.
func displacedMark(ctx context.Context, tx pgx.Tx, leadID ids.LeadID) (*handMark, error) {
	rows, err := tx.Query(ctx, `
		SELECT CAST(past.before->>'first_response_at' AS timestamptz), CAST(past.before->>'first_response_marked_by' AS uuid)
		  FROM audit_log past
		 WHERE past.entity_type = 'lead' AND past.entity_id IN (`+foldedLeadsSQL+`)
		   AND past.before->>'first_response_at' IS NOT NULL AND past.before->>'first_response_marked_by' IS NOT NULL
		   AND past.after->>'first_response_at' IS NOT NULL
		   AND EXISTS (SELECT 1 FROM lead WHERE id = $1 AND status <> $2)
		 ORDER BY 1 LIMIT 1`, leadID, string(LeadStatusNew))
	if err != nil {
		return nil, fmt.Errorf("read the reply a colleague marked by hand: %w", err)
	}
	mark, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByPos[handMark])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no mark was displaced, which is the ordinary lead
	}
	if err != nil {
		return nil, fmt.Errorf("read the reply a colleague marked by hand: %w", err)
	}
	return mark, nil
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
