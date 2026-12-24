// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The stamps on a lead's way to its first reply: routed_at says when it got its
// first owner, and first_response_at says when somebody answered.
//
// Split out of lead_update.go because it is one concept with its own rules, and
// because that file had grown past the length a reader can hold at once.

package contacts

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// firstResponseMarkedByColumn names the user whose status move wrote the
// first-response stamp when no activity backs it.
const firstResponseMarkedByColumn = "first_response_marked_by"

// stampHumanFirstResponse adds the §18.1 first-response stamp to a patch
// that moves the lead off `new` by a HUMAN's hand. It takes that stamp back when
// the lead returns to `new` with no response activity behind it. An agent's
// status change is not a response, and a lead already answered keeps its first
// stamp.
func stampHumanFirstResponse(ctx context.Context, tx pgx.Tx, p *storekit.Patch, current crmcontracts.Lead, in UpdateLeadInput) error {
	if in.Status == nil {
		return nil
	}
	if LeadStatus(*in.Status) == LeadStatusNew {
		return releaseMarkedFirstResponse(ctx, tx, p, current)
	}
	if current.Status != crmcontracts.LeadStatusNew || current.FirstResponseAt != nil {
		return nil
	}
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return err
	}
	if actor.Type == principal.PrincipalHuman {
		p.Set(firstResponseColumn, nil, firstResponseStamp(slaNow(ctx), current.CreatedAt))
		p.Set(firstResponseMarkedByColumn, nil, actor.UserID)
	}
	return nil
}

// releaseMarkedFirstResponse clears a stamp a status move wrote, unless a
// response activity has been logged since. That activity answers the lead on its
// own, by the rule the stamp subscriber uses.
func releaseMarkedFirstResponse(ctx context.Context, tx pgx.Tx, p *storekit.Patch, current crmcontracts.Lead) error {
	if current.FirstResponseMarkedBy == nil || current.FirstResponseAt == nil {
		return nil
	}
	touches, err := leadTouchesFor(ctx, tx, ids.LeadID{UUID: ids.UUID(current.Id)}, endOfTime)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(touches, isFirstResponseActivity) {
		return nil
	}
	p.Set(firstResponseColumn, current.FirstResponseAt, nil)
	p.Set(firstResponseMarkedByColumn, current.FirstResponseMarkedBy, nil)
	return nil
}

// firstResponseStamp is when a response is recorded: the given time, but never
// before the lead's own created_at, which the database stamped with its clock.
func firstResponseStamp(now, created time.Time) time.Time {
	if now.Before(created) {
		return created.UTC()
	}
	return now.UTC()
}

// arrivalOwnerColumn is the owner at the instant COALESCE(routed_at, created_at).
// Each write that stamps routed_at sets it too, as do both lead inserts. A later
// reassignment therefore keeps the lead's arrival with its first owner.
const arrivalOwnerColumn = "arrival_owner_id"

// arrivedWithNoOrigin is lead.arrival_origin for a lead that arrived without an
// origin. NULL means the arrival was never recorded, and only NULL falls back to
// the origin the lead has now. This value keeps the lead in no source.
const arrivedWithNoOrigin = ""

// storedArrivalOrigin is the arrival_origin a lead inserted with origin records.
func storedArrivalOrigin(origin *string) string {
	if origin == nil {
		return arrivedWithNoOrigin
	}
	return *origin
}

// stampArrival records when a lead got its first owner. It keeps
// that owner as the one the lead arrived with.
func stampArrival(p *storekit.Patch, owner ids.UserID, at time.Time) {
	p.Set("routed_at", nil, at)
	p.Set(arrivalOwnerColumn, nil, owner)
}

// leadStatusSetByColumn records who placed the lead on its current step.
const leadStatusSetByColumn = "status_set_by"

// stampLeadRoutedTx stamps routed_at on a lead that has just gained its first
// owner, unless it was routed before.
//
// `routed_at IS NULL` in the write means a concurrent claim and assignment
// cannot both stamp. The breach mark stays: one lead is reminded of once,
// whoever has it. The caller has already taken the row's write authority.
func stampLeadRoutedTx(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	// The row is locked before it is read or written, so a concurrent claim and
	// assignment serialise here rather than racing on the WHERE clause. LiveOnly
	// refuses a retired lead outright, which is also the liveness answer this
	// write owes.
	if _, err := storekit.LockRow(ctx, tx, "lead", id, storekit.LiveOnly); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE lead SET routed_at = $2, `+arrivalOwnerColumn+` = owner_id
		  WHERE id = $1 AND routed_at IS NULL AND archived_at IS NULL`,
		id, slaNow(ctx)); err != nil {
		return fmt.Errorf("contacts: stamping when the lead was routed: %w", err)
	}
	return nil
}
