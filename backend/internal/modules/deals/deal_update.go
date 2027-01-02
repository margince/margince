// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The deal partial-update entry points: the store-opened (UpdateDeal) and
// caller-opened (UpdateDealTx) variants plus their shared transactional
// body. The patch-building and money-invariant helpers this body calls
// live in deal.go. Split out to keep each file one concept under the
// 500-LOC cap.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// UpdateDealInput is one deal partial update: every field is optional, and
// CustomFields carries the request body's extra top-level keys.
type UpdateDealInput struct {
	// Clear names the wire fields to set to NULL. A JSON null cannot say so —
	// it decodes to a nil pointer and reads as "not supplied" — so the
	// reversal path names them here instead.
	Clear []string
	// Trail names what the audit trail calls this write; zero is an update.
	Trail            storekit.AuditTrail
	Name             *string
	AmountMinor      *int64
	ExpectedArrMinor *int64
	Currency         *string
	CompanyID        *ids.CompanyID
	ProjectID        *ids.ProjectID
	OwnerID          *ids.UserID
	PartnerCompanyID *ids.CompanyID
	// PartnerAttribution says what the partner did for the deal — "sourced"
	// or "influenced". It is meaningless without PartnerCompanyID, and
	// the store refuses the pair half-set rather than storing a claim about
	// a partner the deal does not name.
	PartnerAttribution *string
	// Description is the human-authored brief. Cleared through Clear, like
	// every other nullable column: a nil pointer here means "not supplied".
	Description *string
	// CommercialMotion, Priority and AcquisitionSource carry the deal's
	// commercial context. A retired acquisition source stays on a deal that
	// already holds it and is refused for a new assignment — the catalog
	// check runs in the patch, where the current value is known.
	CommercialMotion           *string
	Priority                   *string
	AcquisitionSource          *string
	ExpectedClose              *time.Time
	WorkStartsOn               *time.Time
	BillingMonths              *int
	BillingModel               *string
	ConfirmedBillingTotalMinor *int64
	// WinProbability is the deal's own probability; Clear names
	// win_probability to set it back to the stage's.
	WinProbability *int
	WaitUntil      *time.Time
	IfVersion      *int64
	// CustomFields carries the request body's cf_* keys. A key no active catalog
	// column takes is refused (storekit.CheckCustomValues).
	CustomFields map[string]any
}

// UpdateDeal applies a partial update inside the store's own transaction —
// the ordinary CRUD entry point (Handlers→Store). Use UpdateDealTx when the
// write must share a caller-opened transaction.
func (s *Store) UpdateDeal(ctx context.Context, id ids.DealID, in UpdateDealInput) (commonapi.Deal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return commonapi.Deal{}, err
	}
	var out commonapi.Deal
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		out, err = s.updateDealInTx(ctx, tx, id, in, active)
		return err
	})
	return out, err
}

// UpdateDealTx is UpdateDeal's transaction-accepting variant (the C5
// shared-tx shape SeedWorkspaceDefaultsTx pioneered): a caller that must
// commit the deal write atomically with a sibling module's own write (the
// extraction accept-write's per-field notes, compose/extractionaccept.go)
// drives it inside the ONE transaction it already opened, so a note
// failure rolls the deal update back too, instead of UpdateDeal opening
// (and committing) a second transaction of its own.
//
// active is the caller's to fetch, with ActiveDealColumns, before it opens
// that transaction: the catalog read runs a transaction of its own, and a
// second connection taken from inside the caller's would commit separately and
// block undetectably against a lock the caller already holds. Passing it in is
// what makes that unrepresentable rather than merely discouraged.
func (s *Store) UpdateDealTx(ctx context.Context, tx pgx.Tx, id ids.DealID,
	in UpdateDealInput, active CustomColumns,
) (commonapi.Deal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return commonapi.Deal{}, err
	}
	return s.updateDealInTx(ctx, tx, id, in, active.cols)
}

// lockThenEnsureWritable takes the deal row lock and only then asks the write
// check. A reassignment that commits between the two would otherwise let the
// former owner write. Writers lock the deal before any stage or ledger row.
func lockThenEnsureWritable(ctx context.Context, tx pgx.Tx, id ids.DealID) error {
	if err := auth.RefuseArchived(ctx, tx, dealTable, id.UUID); err != nil {
		return err
	}
	if _, err := storekit.LockRow(ctx, tx, dealTable, id.UUID, storekit.LiveOnly); err != nil {
		return err
	}
	return auth.EnsureWritable(ctx, tx, dealTable, id.UUID)
}

// updateDealInTx is the body UpdateDeal and UpdateDealTx share. It writes, then
// reads the deal as this caller may read it.
func (s *Store) updateDealInTx(ctx context.Context, tx pgx.Tx,
	id ids.DealID, in UpdateDealInput, active []fieldcatalog.Column,
) (commonapi.Deal, error) {
	written, err := s.lockAndWriteDealInTx(ctx, tx, id, in, active)
	if err != nil {
		return commonapi.Deal{}, err
	}
	if !written.changed {
		// Nothing changed, but the echo is still a read: `current` came from
		// the unmasked readDeal, which the before-image needs and the caller
		// must not have.
		return s.finishDealStamped(ctx, tx, written.current)
	}
	out, err := s.readDealStamped(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return commonapi.Deal{}, fmt.Errorf("read updated deal: %w", err)
	}
	return out, nil
}

// ApplyDealUpdate is UpdateDeal for a caller that does not read the deal back,
// so it costs no read for the caller.
func (s *Store) ApplyDealUpdate(ctx context.Context, id ids.DealID, in UpdateDealInput) error {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return err
	}
	return s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		_, err = s.lockAndWriteDealInTx(ctx, tx, id, in, active)
		return err
	})
}

// ApplyDealUpdateTx is UpdateDealTx for a caller that does not read the deal back.
func (s *Store) ApplyDealUpdateTx(ctx context.Context, tx pgx.Tx, id ids.DealID, in UpdateDealInput, active CustomColumns) error {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return err
	}
	_, err := s.lockAndWriteDealInTx(ctx, tx, id, in, active.cols)
	return err
}

// dealUpdated is what one update did: the row as it stood before it, and
// whether the update changed anything.
type dealUpdated struct {
	current commonapi.Deal
	changed bool
}

func (s *Store) lockAndPatchDealInTx(ctx context.Context, tx pgx.Tx,
	id ids.DealID, in UpdateDealInput, active []fieldcatalog.Column,
) (dealUpdated, error) {
	if err := auth.RefuseArchived(auth.ContentEdit(ctx, in.OwnerID != nil, in.Clear), tx, dealTable, id.UUID); err != nil {
		return dealUpdated{}, err
	}
	lock, err := storekit.LockRow(ctx, tx, dealTable, id.UUID, storekit.LiveOnly)
	if err != nil {
		return dealUpdated{}, err
	}
	return s.writeDealInTx(ctx, tx, lock, in, active)
}

// writeDealInTx is the update itself on a deal row this transaction holds
// locked. It runs the write check, the patch, the audit row and event, and the
// hand-on of pending proposals. The write check runs after the lock, so a
// reassignment that commits between the two cannot let the former owner write.
func (s *Store) writeDealInTx(ctx context.Context, tx pgx.Tx,
	lock storekit.RowLock, in UpdateDealInput, active []fieldcatalog.Column,
) (dealUpdated, error) {
	id := ids.From[ids.DealKind](lock.ID())
	if err := auth.EnsureWritable(auth.ContentEdit(ctx, in.OwnerID != nil, in.Clear), tx, dealTable, id.UUID); err != nil {
		return dealUpdated{}, err
	}
	// current reads WITH active columns so the patch's audit before-image
	// carries the honest pre-update cf values.
	current, err := readDeal(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return dealUpdated{}, fmt.Errorf("read deal before update: %w", err)
	}

	in.Clear = storekit.CoreFieldClears(in.Clear, active, in.CustomFields)
	if err := ensureWorkStartReadable(ctx, tx, id, in.WorkStartsOn != nil || slices.Contains(in.Clear, "work_starts_on")); err != nil {
		return dealUpdated{}, err
	}
	p, err := s.dealUpdatePatch(ctx, tx, current, in)
	if err != nil {
		return dealUpdated{}, err
	}
	// A stale version answers 409 before a refused custom field answers 422,
	// and an update that changes nothing still answers it.
	if err := storekit.EnsureVersionMatches(current.Version, in.IfVersion); err != nil {
		return dealUpdated{}, err
	}
	if err := checkStoredDealPipelineScope(current, active, in.CustomFields); err != nil {
		return dealUpdated{}, err
	}
	if err := storekit.SetCustomFieldPatchIn(ctx, tx, p, active, in.CustomFields, current.AdditionalProperties); err != nil {
		return dealUpdated{}, err
	}
	if p.Empty() {
		return dealUpdated{current: current}, nil
	}

	if err := s.applyMoneyInvariants(ctx, tx, current, in, p); err != nil {
		return dealUpdated{}, err
	}

	if err := applyDealPatchGuarded(ctx, tx, id, p, in.IfVersion); err != nil {
		if constraint, ok := storekit.CheckViolation(err); ok && constraint == dealProjectSameCompanyConstraint {
			return dealUpdated{}, &DealProjectCompanyMismatchError{}
		}
		return dealUpdated{}, fmt.Errorf("apply deal patch: %w", err)
	}
	if err := recordDealUpdate(ctx, tx, id, current, in, p); err != nil {
		return dealUpdated{}, err
	}
	if err := s.followPatchedOwner(ctx, tx, id, current, in, p); err != nil {
		return dealUpdated{}, err
	}
	if err := refoldMovedProject(ctx, tx, id, p); err != nil {
		return dealUpdated{}, err
	}
	return dealUpdated{current: current, changed: true}, nil
}

// followPatchedOwner hands the pending proposals on when this update set or
// cleared the owner.
func (s *Store) followPatchedOwner(ctx context.Context, tx pgx.Tx, id ids.DealID,
	current commonapi.Deal, in UpdateDealInput, p *storekit.Patch,
) error {
	if _, touched := p.After()[ownerColumn]; !touched {
		return nil
	}
	var to *ids.UUID
	if in.OwnerID != nil {
		to = &in.OwnerID.UUID
	}
	return s.followOwnerChange(ctx, tx, id.UUID, current.OwnerId, to)
}

func (s *Store) lockAndWriteDealInTx(ctx context.Context, tx pgx.Tx, id ids.DealID, in UpdateDealInput, active []fieldcatalog.Column) (dealUpdated, error) {
	written, err := s.lockAndPatchDealInTx(ctx, tx, id, in, active)
	if err != nil || (in.BillingMonths == nil && in.BillingModel == nil) {
		return written, err
	}
	current, err := readDeal(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return dealUpdated{}, err
	}
	billing := commercialBillingInput{BillingMonths: in.BillingMonths, BillingModel: in.BillingModel, ConfirmedBillingTotalMinor: in.ConfirmedBillingTotalMinor}
	if err := s.prepareWinCommercial(ctx, tx, id, &current, &billing); err != nil {
		return dealUpdated{}, err
	}
	written.changed = true
	return written, nil
}
