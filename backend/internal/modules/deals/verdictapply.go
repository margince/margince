// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Margince setting a deal's close date, amount or probability for its owner,
// from the nightly reading of the deal's evidence. Each change is its own
// correction, so the owner can undo one and keep the others.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// The corrections a verdict records. The amount and probability names are
// also the owner's switches for them; a close date answers to the
// close-date switch.
const (
	VerdictCloseDateCorrection   = "deal_close_date"
	VerdictAmountCorrection      = "deal_amount"
	VerdictProbabilityCorrection = "deal_probability"
	VerdictStageMoveCorrection   = "stage_move"
)

// VerdictSwitch is the owner's switch a verdict correction answers to.
func VerdictSwitch(correction string) string {
	switch correction {
	case VerdictCloseDateCorrection:
		return CloseDateCorrectionKind
	case VerdictStageMoveCorrection:
		return DealStageMoveKind
	}
	return correction
}

// Why a verdict change was not applied, as the verdict records it.
const (
	VerdictApplied         = "applied"
	VerdictDroppedPaused   = "dropped:writes_paused"
	VerdictDroppedStale    = "dropped:stale"
	VerdictDroppedSwitch   = "dropped:switch_off"
	VerdictDroppedHuman    = "dropped:human_edit"
	VerdictDroppedNoChange = "dropped:unchanged"
	// VerdictDroppedLines is an amount for a deal whose lines state its value.
	VerdictDroppedLines = "dropped:priced_by_lines"
	// VerdictDroppedMoved is a deal whose evidence moved between the read and
	// the write. Nothing applies, and the deal is read again.
	VerdictDroppedMoved = "dropped:evidence_moved"
	// VerdictDroppedOwnerCannotEdit is an owner who may no longer change the
	// deal when the write runs.
	VerdictDroppedOwnerCannotEdit = "dropped:owner_cannot_edit"
)

// VerdictValues are the deal fields a verdict may change, as one read saw them.
type VerdictValues struct {
	CloseDate *time.Time
	// Provisional says nobody confirmed CloseDate.
	Provisional bool
	AmountMinor *int64
	Currency    *string
	Probability *int
	// ProbabilitySource is who set Probability; nil while the deal follows
	// its stage.
	ProbabilitySource *string
	StageID           ids.UUID
}

// VerdictChange is one change a verdict decided on.
type VerdictChange struct {
	Correction  string
	CloseDate   time.Time
	AmountMinor int64
	// Currency is set only when the deal has none: the amount then keeps the
	// currency the customer named.
	Currency    string
	Probability int
	// ToStageID is where a stage move goes. CriteriaMet names the exit
	// criteria the move's evidence covers; the lock asks again that they are
	// every required one of each stage the deal leaves.
	ToStageID   ids.StageID
	CriteriaMet []CriterionCitation
	// NewestCitedAt is the newest activity the change rests on, and for a stage
	// move the oldest of its criteria's proofs. A later human edit wins.
	NewestCitedAt time.Time
	// Evidence goes on the audit row: the reason, the cited activities, and
	// for an amount the quote and the conversion.
	Evidence map[string]any
}

// VerdictInput is one deal's changes, and the values they were decided on.
type VerdictInput struct {
	DealID ids.DealID
	Owner  ids.UUID
	Seen   VerdictValues
	// Changes holds at most one change per correction.
	Changes []VerdictChange
	// Allowed asks, under the deal row lock, whether the owner's switch for a
	// correction is still on. The switches are not this module's.
	Allowed func(ctx context.Context, tx pgx.Tx, correction string) (bool, error)
	// EvidenceHolds asks, under the deal row lock and before any write,
	// whether the evidence the verdict read still holds. That is the
	// checksum and the cited activities, neither of them this module's.
	EvidenceHolds func(ctx context.Context, tx pgx.Tx) (bool, error)
	// Record writes the timeline entry for what applied, in the same
	// transaction, and answers the id of the note. It is not called when
	// nothing applied.
	Record func(ctx context.Context, tx pgx.Tx, applied []VerdictChange) (ids.UUID, error)
	// AsOwner binds the owner's agent as of the write's transaction. An
	// owner who left or lost the deal grant since the read changes nothing.
	AsOwner OwnerAuthorityTx
	// moments are the cited activities as the write's transaction holds them.
	moments map[string]CitedMoment
}

// VerdictResult is each change's outcome, in the order of the input, and
// whether the evidence still held under the lock.
type VerdictResult struct {
	Outcomes      []string
	EvidenceMoved bool
}

// ApplyVerdict applies a verdict's changes for the deal's owner and reports
// each change's outcome, in the order of in.Changes. A deal that closed,
// changed owner or went on legal hold since the decision changes nothing.
func (s *Store) ApplyVerdict(ctx context.Context, in VerdictInput) (VerdictResult, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return VerdictResult{}, err
	}
	result := VerdictResult{Outcomes: make([]string, len(in.Changes))}
	outcomes := result.Outcomes

	err := s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		ctx, held, err := actAsOwnerNow(ctx, tx, in.AsOwner, requireDealUpdate)
		if err != nil {
			return err
		}
		if !held {
			result.dropAll(VerdictDroppedOwnerCannotEdit)
			return nil
		}
		lock, current, blocked, err := lockVerdictDeal(ctx, tx, in)
		if err != nil || blocked != "" {
			result.dropAll(blocked)
			return err
		}
		in.moments, err = lockCitedMoments(ctx, tx, in.Changes)
		if err != nil {
			return err
		}
		holds, err := in.EvidenceHolds(ctx, tx)
		if err != nil {
			return err
		}
		if !holds {
			result.dropAsMoved()
			return nil
		}
		applied, corrections, err := s.applyVerdictChanges(ctx, tx, lock, in, current, active, outcomes)
		if err != nil || len(applied) == 0 {
			return err
		}
		note, err := in.Record(ctx, tx, applied)
		if err != nil {
			return err
		}
		return linkCorrectionNote(ctx, tx, corrections, note)
	})
	return result, err
}

// applyVerdictChanges writes each change on the locked deal, the stage move
// first, and sets its outcome. It answers the changes that applied, with the
// ids of their correction rows.
func (s *Store) applyVerdictChanges(
	ctx context.Context, tx pgx.Tx, lock storekit.RowLock, in VerdictInput, current VerdictValues,
	active []fieldcatalog.Column, outcomes []string,
) ([]VerdictChange, []ids.UUID, error) {
	var applied []VerdictChange
	var corrections []ids.UUID
	// Asked of the deal as locked, before a stage move resets its
	// probability: that reset is ours, not a colleague's edit.
	locked := current
	for _, i := range stageMoveFirst(in.Changes) {
		change := in.Changes[i]
		columns, unchanged := verdictColumns(change.Correction, in.Seen, locked)
		var outcome string
		var correction ids.UUID
		var err error
		switch {
		case !unchanged:
			outcome = VerdictDroppedStale
		case change.Correction == VerdictStageMoveCorrection:
			outcome, current, correction, err = s.applyVerdictStageMove(ctx, tx, in, current, change, active)
		default:
			outcome, correction, err = s.applyVerdictChange(ctx, tx, lock, in, current, change, columns)
		}
		if err != nil {
			return nil, nil, err
		}
		outcomes[i] = outcome
		if outcome == VerdictApplied {
			applied = append(applied, change)
			corrections = append(corrections, correction)
		}
	}
	return applied, corrections, nil
}

// dropAsMoved drops every change because what the verdict rested on moved
// since the read: its evidence, or the owner's authority. The deal is read again.
func (r *VerdictResult) dropAsMoved() {
	r.dropAll(VerdictDroppedMoved)
	r.EvidenceMoved = true
}

// dropAll drops every change for one reason.
func (r *VerdictResult) dropAll(why string) {
	for i := range r.Outcomes {
		r.Outcomes[i] = why
	}
}

// lockVerdictDeal locks the deal and re-asks what the decision rested on:
// open, not on hold, the same owner, and maintenance writes switched on.
func lockVerdictDeal(ctx context.Context, tx pgx.Tx, in VerdictInput) (storekit.RowLock, VerdictValues, string, error) {
	lock, err := storekit.LockRow(ctx, tx, dealTable, in.DealID.UUID, storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return lock, VerdictValues{}, VerdictDroppedStale, nil
	}
	if err != nil {
		return lock, VerdictValues{}, VerdictDroppedStale, err
	}
	// The owner's agent writes only what the owner may write.
	if err := auth.EnsureWritable(ctx, tx, dealTable, in.DealID.UUID); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
			return lock, VerdictValues{}, VerdictDroppedStale, nil
		}
		return lock, VerdictValues{}, VerdictDroppedStale, err
	}
	var status string
	var owner *ids.UUID
	var legalHold bool
	var current VerdictValues
	if err := tx.QueryRow(ctx, `
		SELECT status, owner_id, legal_hold, expected_close_date, close_date_provisional, amount_minor, currency::text,
		       win_probability_override, win_probability_set_by, stage_id
		  FROM deal WHERE id = $1`, in.DealID).
		Scan(&status, &owner, &legalHold, &current.CloseDate, &current.Provisional, &current.AmountMinor, &current.Currency,
			&current.Probability, &current.ProbabilitySource, &current.StageID); err != nil {
		return lock, VerdictValues{}, VerdictDroppedStale, fmt.Errorf("deals: reading the deal a verdict changes: %w", err)
	}
	if DealStatus(status) != DealOpen || owner == nil || *owner != in.Owner {
		return lock, current, VerdictDroppedStale, nil
	}
	on, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), MaintenanceWritesEnabled)
	if err != nil || !on || legalHold {
		return lock, current, VerdictDroppedPaused, err
	}
	return lock, current, "", nil
}

// applyVerdictChange writes one change, unless its switch is off, the field
// moved since the decision, or a colleague edited it after the evidence. An
// applied change answers the id of its correction row.
func (s *Store) applyVerdictChange(
	ctx context.Context, tx pgx.Tx, lock storekit.RowLock, in VerdictInput, current VerdictValues, change VerdictChange, columns []string,
) (string, ids.UUID, error) {
	allowed, err := in.Allowed(ctx, tx, change.Correction)
	if err != nil {
		return "", ids.Nil, err
	}
	if !allowed {
		return VerdictDroppedSwitch, ids.Nil, nil
	}
	edited, err := humanEditedAfter(ctx, tx, in.DealID, columns, change.NewestCitedAt)
	if err != nil {
		return "", ids.Nil, err
	}
	if edited {
		return VerdictDroppedHuman, ids.Nil, nil
	}
	// The installation day can change while the model or row lock is pending.
	if change.Correction == VerdictCloseDateCorrection {
		today, err := s.installationToday(ctx, tx)
		if err != nil {
			return "", ids.Nil, err
		}
		if !CloseDateIsFuture(change.CloseDate, today) {
			return VerdictDroppedStale, ids.Nil, nil
		}
	}
	if change.Correction == VerdictProbabilityCorrection {
		weighed, err := EvidenceWeighed(ctx, tx, in.DealID, VerdictProbabilityCorrection)
		if err != nil {
			return "", ids.Nil, err
		}
		if weighed.Covers(change.QuotedIn()) {
			return VerdictDroppedWeighed, ids.Nil, nil
		}
	}
	patch := storekit.NewPatch()
	if !verdictPatch(patch, change, current) {
		return VerdictDroppedStale, ids.Nil, nil
	}
	if patch.Empty() {
		return VerdictDroppedNoChange, ids.Nil, nil
	}
	var owned *LineOwnedValueError
	if err := refuseTypedMoneyOnLines(ctx, tx, in.DealID, patch); errors.As(err, &owned) {
		return VerdictDroppedLines, ids.Nil, nil
	} else if err != nil {
		return "", ids.Nil, err
	}
	evidence := verdictEvidence(in, change)
	if change.Correction == VerdictProbabilityCorrection {
		if err := addProbabilityValuation(ctx, tx, in.DealID, current, evidence); err != nil {
			return "", ids.Nil, err
		}
	}
	correction, err := commitCorrection(ctx, tx, lock, correctionWrite{
		deal: in.DealID, correction: change.Correction, patch: patch, auditEvidence: evidence,
		changedFields: map[string]any{CorrectionKindEvidenceKey: change.Correction},
	})
	if err != nil {
		return "", ids.Nil, err
	}
	return VerdictApplied, correction, nil
}

// verdictColumns names the columns a correction writes, and whether they still
// hold what the decision saw.
func verdictColumns(correction string, seen, current VerdictValues) ([]string, bool) {
	switch correction {
	case VerdictCloseDateCorrection:
		return []string{closeDateField, provisionalField},
			sameDate(seen.CloseDate, current.CloseDate) && seen.Provisional == current.Provisional
	case VerdictAmountCorrection:
		return []string{amountField, currencyField},
			sameInt64(seen.AmountMinor, current.AmountMinor) && sameString(seen.Currency, current.Currency)
	case VerdictProbabilityCorrection:
		return []string{winProbabilityOverrideColumn},
			sameInt(seen.Probability, current.Probability) && sameString(seen.ProbabilitySource, current.ProbabilitySource)
	case VerdictStageMoveCorrection:
		return []string{stageIDColumn}, seen.StageID == current.StageID
	}
	return nil, false
}

// verdictPatch sets the change's value. It reports false for a change the
// deal can no longer take. That is a probability a colleague set, or an
// amount with no currency on either side.
func verdictPatch(patch *storekit.Patch, change VerdictChange, current VerdictValues) bool {
	switch change.Correction {
	case VerdictCloseDateCorrection:
		// The customer named this date, so it is no longer an estimate.
		date := change.CloseDate
		patch.SetDate(closeDateField, current.CloseDate, &date)
		if current.Provisional {
			patch.Set(provisionalField, true, false)
		}
	case VerdictAmountCorrection:
		if current.Currency == nil && change.Currency == "" {
			return false
		}
		if current.Currency == nil {
			patch.Set(currencyField, nil, change.Currency)
		}
		if current.AmountMinor == nil || *current.AmountMinor != change.AmountMinor {
			patch.Set(amountField, current.AmountMinor, change.AmountMinor)
		}
	case VerdictProbabilityCorrection:
		if current.ProbabilitySource != nil && Source(*current.ProbabilitySource) == SourceHuman {
			return false
		}
		pct := change.Probability
		setWinProbability(patch, current.Probability, current.ProbabilitySource, &pct, SourceMargince)
	}
	return true
}

// humanEditedAfter reports whether a colleague wrote one of the columns after
// the newest evidence a change rests on.
func humanEditedAfter(ctx context.Context, tx pgx.Tx, deal ids.DealID, columns []string, after time.Time) (bool, error) {
	var edited bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM audit_log a
		                WHERE a.entity_type = 'deal' AND a.entity_id = $1 AND `+storekit.AuditForAUser("a")+`
		                  AND a.after ?| $2 AND a.occurred_at > $3)`,
		deal, columns, after).Scan(&edited)
	if err != nil {
		return false, fmt.Errorf("deals: reading who last edited the deal: %w", err)
	}
	return edited, nil
}

func sameDate(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Format(time.DateOnly) == b.Format(time.DateOnly))
}

func sameInt64(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// addProbabilityValuation stores what a probability change's move is valued
// from: the deal's amount and currency and its win probability before, as the
// write finds them. An amount set earlier the same night counts. A later edit
// leaves them as they were.
func addProbabilityValuation(ctx context.Context, tx pgx.Tx, deal ids.DealID, current VerdictValues, evidence map[string]any) error {
	var amount *int64
	var currency *string
	var stage int
	if err := tx.QueryRow(ctx, `SELECT amount_minor, currency::text FROM deal WHERE id = $1`, deal).Scan(&amount, &currency); err != nil {
		return fmt.Errorf("deals: reading the amount a probability change is valued from: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT win_probability FROM stage WHERE id = $1`, current.StageID).Scan(&stage); err != nil {
		return fmt.Errorf("deals: reading the stage probability a change is valued from: %w", err)
	}
	before, _ := EffectiveWinProbability(current.Probability, current.ProbabilitySource, stage)
	evidence[valuedProbabilityKey] = before
	if amount != nil && currency != nil {
		evidence[valuedAmountKey], evidence[valuedCurrencyKey] = *amount, *currency
	}
	return nil
}
