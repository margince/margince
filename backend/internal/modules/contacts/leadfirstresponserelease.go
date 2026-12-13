// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Taking back a first-response stamp that a call outcome wrote.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
		var stamp *time.Time
		var created time.Time
		if err := tx.QueryRow(ctx, `SELECT first_response_at, created_at FROM lead WHERE id = $1`, leadID).Scan(&stamp, &created); err != nil {
			return err
		}
		if stamp == nil {
			return nil
		}
		touches, err := leadTouchesFor(ctx, tx, leadID, endOfTime)
		if err != nil {
			return err
		}
		var earliest *time.Time
		for _, t := range touches {
			at := firstResponseStamp(t.respondedAt, created)
			if isFirstResponseActivity(t) && !t.respondedAt.After(now) && (earliest == nil || at.Before(*earliest)) {
				earliest = &at
			}
		}
		if earliest != nil && earliest.Equal(*stamp) {
			return nil
		}
		p := storekit.NewPatch()
		p.Set(firstResponseColumn, stamp, earliest)
		if err := p.ApplyLocked(ctx, tx, lock); err != nil {
			return err
		}
		auditID, err := storekit.Audit(ctx, tx, "update", "lead", leadID.UUID, p.Before(), p.After())
		if err != nil {
			return err
		}
		return storekit.EmitEvent(ctx, tx, auditID, leadID.UUID, crmcontracts.PublicEventLeadUpdated{
			ChangedFields: map[string]any{eventKeyDelta: p.Moved()},
		})
	})
}
