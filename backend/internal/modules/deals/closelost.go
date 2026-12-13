// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Margince closing a deal as lost by itself, and its owner taking that back.
//
// The close is a stage move, so one field restore cannot undo it: the move
// writes the stage history and the closed_at. The correction row names the
// history row the close wrote, and Undo reopens the deal through a second move
// that says it reverses that one.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// CloseLostCorrection is the correction a close as lost records.
const CloseLostCorrection = "close_lost"

// DealCloseLostKind is the owner's switch for Margince closing their deals.
const DealCloseLostKind = "deal_close_lost"

// LossReasonWentSilent is the catalog key a close for silence records.
const LossReasonWentSilent = "went_silent"

// LossReasonOther is the catalog key a close for a refusal records: the rules
// cannot tell which reason the customer gave.
const LossReasonOther = "other"

// CloseLostInput is one close as lost Margince decided on.
type CloseLostInput struct {
	DealID ids.DealID
	// Owner is who the deal belonged to when the close was decided. A deal that
	// changed hands since is left alone.
	Owner      ids.UUID
	ReasonCode string
	// Reason is the one line the deal's lost_reason and the owner's receipt show.
	Reason string
	// SourceActivityID is the message the close was judged on, zero for a
	// close on silence. The receipt links it to readers who may open it.
	SourceActivityID ids.UUID
	// HoldEvidence locks the rows StillDue reads, before the deal row lock.
	// Their writers lock the activity first and the deal after, so the close
	// takes its locks in that order too.
	HoldEvidence func(ctx context.Context, tx pgx.Tx) error
	// StillDue asks again, under the deal row lock, whether the deal should
	// close. The evidence it reads is not this module's.
	StillDue func(ctx context.Context, tx pgx.Tx) (bool, error)
	// Record writes the entry on the deal's timeline, in the close's transaction,
	// and answers the id of the note it wrote.
	Record func(ctx context.Context, tx pgx.Tx) (ids.UUID, error)
	// AsOwner binds the owner's agent as of the close's transaction, so a
	// role change or suspension that committed before the close stops it.
	AsOwner OwnerAuthorityTx
}

// CloseAsLost closes one open deal as lost for its owner, and reports whether
// it did. A deal that closed, moved owner, went on legal hold or stopped being
// due since the decision is not an error: it reports false.
func (s *Store) CloseAsLost(ctx context.Context, in CloseLostInput) (bool, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return false, err
	}
	var closed bool
	// A lock cycle with a writer that took the deal before its activity is
	// retried, and the close re-reads everything.
	err := storekit.RetryLockCycles(ctx, func() error {
		return s.Tx(ctx, func(tx pgx.Tx) error {
			active, err := s.activeColumnsIn(ctx, tx)
			if err != nil {
				return err
			}
			actor, ok, err := actAsOwnerNow(ctx, tx, in.AsOwner, requireDealUpdate)
			if err != nil || !ok {
				return err
			}
			closed, err = s.closeAsLostTx(actor, tx, in, active)
			return err
		})
	})
	return closed, err
}

func (s *Store) closeAsLostTx(ctx context.Context, tx pgx.Tx, in CloseLostInput, active []fieldcatalog.Column) (bool, error) {
	due, err := s.closeStillDue(ctx, tx, in)
	if err != nil || !due {
		return false, err
	}
	lost, code, err := lostStageAndCode(ctx, tx, in)
	if err != nil || lost.IsZero() {
		return false, err
	}
	reason := in.Reason
	evidence := map[string]any{
		basisKey: in.Reason, basisOwnerKey: in.Owner.String(), CorrectionKindEvidenceKey: CloseLostCorrection,
	}
	if !in.SourceActivityID.IsZero() {
		evidence[CitedActivitiesEvidenceKey] = []string{in.SourceActivityID.String()}
	}
	// The target is a lost stage, so the move claims no win.
	moved, err := s.advanceOnTx(ctx, tx, in.DealID, AdvanceDealInput{
		ToStageID: lost, LostReason: &reason, LostReasonCode: code, WonWithoutContractReason: nil,
		auditEvidence: evidence,
	}, active)
	if err != nil {
		return false, err
	}
	correction, err := recordStageCorrection(ctx, tx, in.DealID, moved, CloseLostCorrection)
	if err != nil {
		return false, err
	}
	note, err := in.Record(ctx, tx)
	if err != nil {
		return false, err
	}
	if err := linkCorrectionNote(ctx, tx, []ids.UUID{correction}, note); err != nil {
		return false, err
	}
	return true, nil
}

// CorrectionKindEvidenceKey names, in a Margince change's audit evidence, which
// correction wrote it.
const CorrectionKindEvidenceKey = "margince_change"

// closeStillDue locks the deal and re-asks every condition the decision rested
// on. The decision and this write are separate transactions.
func (s *Store) closeStillDue(ctx context.Context, tx pgx.Tx, in CloseLostInput) (bool, error) {
	if err := in.HoldEvidence(ctx, tx); err != nil {
		return false, err
	}
	if _, err := storekit.LockRow(ctx, tx, dealTable, in.DealID.UUID, storekit.LiveOnly); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	var status string
	var owner *ids.UUID
	var legalHold bool
	if err := tx.QueryRow(ctx, `SELECT status, owner_id, legal_hold FROM deal WHERE id = $1`, in.DealID).
		Scan(&status, &owner, &legalHold); err != nil {
		return false, fmt.Errorf("deals: reading the deal to close: %w", err)
	}
	if DealStatus(status) != DealOpen || legalHold || owner == nil || *owner != in.Owner {
		return false, nil
	}
	on, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), MaintenanceWritesEnabled)
	if err != nil || !on {
		return false, err
	}
	return in.StillDue(ctx, tx)
}

// lostStageOf is the lost stage of the deal's pipeline. A pipeline with no
// lost stage cannot close, and answers a zero stage. Both ways of closing a
// deal as lost read it here.
func lostStageOf(ctx context.Context, tx pgx.Tx, deal ids.DealID) (ids.StageID, error) {
	var lost ids.StageID
	err := tx.QueryRow(ctx, `
		SELECT st.id FROM deal d JOIN stage st ON st.pipeline_id = d.pipeline_id
		 WHERE d.id = $1 AND st.semantic = $2 AND st.archived_at IS NULL
		 ORDER BY st.position LIMIT 1`, deal, string(SemanticLost)).Scan(&lost)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.StageID{}, nil
	}
	if err != nil {
		return ids.StageID{}, fmt.Errorf("deals: finding the lost stage: %w", err)
	}
	return lost, nil
}

// lostStageAndCode is the lost stage and the catalog key to record. A key an
// admin retired is left out, and the note alone says why.
func lostStageAndCode(ctx context.Context, tx pgx.Tx, in CloseLostInput) (ids.StageID, *string, error) {
	lost, err := lostStageOf(ctx, tx, in.DealID)
	if err != nil || lost.IsZero() {
		return lost, nil, err
	}
	var active bool
	err = tx.QueryRow(ctx, `SELECT active FROM deal_loss_reason WHERE key = $1`, in.ReasonCode).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
		return lost, nil, nil
	}
	if err != nil {
		return ids.StageID{}, nil, fmt.Errorf("deals: reading the loss reason: %w", err)
	}
	code := in.ReasonCode
	return lost, &code, nil
}

// recordStageCorrection writes the correction row for a stage move Margince
// made, naming every field the move's audit row changed and the history row
// it wrote.
func recordStageCorrection(
	ctx context.Context, tx pgx.Tx, deal ids.DealID, moved AdvancedDeal, correction string,
) (ids.UUID, error) {
	var fields []string
	if err := tx.QueryRow(ctx,
		`SELECT array(SELECT jsonb_object_keys(after) ORDER BY 1) FROM audit_log WHERE id = $1`,
		moved.AuditLogID).Scan(&fields); err != nil {
		return ids.Nil, fmt.Errorf("deals: reading what the stage move changed: %w", err)
	}
	history := moved.HistoryID
	recorded, err := recordCorrection(ctx, tx, DealCorrection{
		DealID: deal, AuditLogID: moved.AuditLogID, Correction: correction,
		Fields: fields, StageHistoryID: &history,
	}, nil)
	return recorded.ID, err
}

// closeMovedSince refuses an Undo once the deal has moved after the close:
// reopening it then would undo a colleague's move, not Margince's.
const closeMovedSince = "this deal has been moved since Margince closed it, so there is nothing automatic to put back"

// revertStageCorrection moves a deal back from a close or a move Margince
// made, in the caller's transaction.
//
// It moves the deal to the stage Margince moved it from, with no time window.
// A field a colleague changed since stays as they wrote it. Only the
// probability the move cleared is put back. movedSince is the refusal when
// the deal moved again after Margince's move.
func (s *Store) revertStageCorrection(
	ctx context.Context, tx pgx.Tx, c DealCorrection, ifVersion *int64, evidence map[string]any,
	active []fieldcatalog.Column, movedSince string,
) error {
	if err := storekit.EnsureIfMatch(ctx, tx, dealTable, c.DealID.UUID, ifVersion); err != nil {
		return err
	}
	from, err := stageMoveToReverse(ctx, tx, c, movedSince)
	if err != nil {
		return err
	}
	history := *c.StageHistoryID
	_, err = s.advanceOnTx(ctx, tx, c.DealID, AdvanceDealInput{
		ToStageID: from, ReversalOf: &history, auditEvidence: evidence,
		// The deal goes back to the open stage it left, so the move claims no win.
		WonWithoutContractReason: nil,
	}, active)
	if err != nil {
		return err
	}
	if err := s.restoreClosedProbability(ctx, tx, c, evidence); err != nil {
		return err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	stamped, err := markReversed(ctx, tx, c.ID, by)
	if err != nil {
		return err
	}
	if !stamped {
		return &CorrectionReversalError{Reason: alreadyTakenBack}
	}
	return nil
}

// stageCorrectionKinds are the corrections whose Undo moves the deal back
// along its stage history, so only the newest move of the deal can be undone.
var stageCorrectionKinds = []string{CloseLostCorrection, VerdictStageMoveCorrection, DealReviveCorrection}

// newestStageMoveSQL selects the id of the deal's newest stage-history row.
// The writer and the review read ask the same question through it.
func newestStageMoveSQL(dealIDColumn string) string {
	return "SELECT h.id FROM deal_stage_history h WHERE h.deal_id = " + dealIDColumn +
		" ORDER BY h.changed_at DESC, h.id DESC LIMIT 1"
}

// stageMoveToReverse is the stage Margince's move took the deal from, while
// that move is still the deal's newest.
func stageMoveToReverse(ctx context.Context, tx pgx.Tx, c DealCorrection, movedSince string) (ids.StageID, error) {
	if c.StageHistoryID == nil {
		return ids.StageID{}, &CorrectionReversalError{Reason: movedSince, MovedSince: true}
	}
	var newest ids.UUID
	var from *ids.UUID
	err := tx.QueryRow(ctx, `
		SELECT latest.id, closing.from_stage_id
		  FROM deal_stage_history closing,
		       LATERAL (`+newestStageMoveSQL("closing.deal_id")+`) latest
		 WHERE closing.id = $1 AND closing.deal_id = $2`, *c.StageHistoryID, c.DealID).Scan(&newest, &from)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.StageID{}, &CorrectionReversalError{Reason: movedSince, MovedSince: true}
	}
	if err != nil {
		return ids.StageID{}, fmt.Errorf("deals: reading the stage move to undo: %w", err)
	}
	if newest != *c.StageHistoryID || from == nil {
		return ids.StageID{}, &CorrectionReversalError{Reason: movedSince, MovedSince: true}
	}
	return ids.StageID{UUID: *from}, nil
}

// restoreClosedProbability puts back a probability set before Margince's
// move. The move cleared it, and the move back sets the stage's value.
func (s *Store) restoreClosedProbability(
	ctx context.Context, tx pgx.Tx, c DealCorrection, evidence map[string]any,
) error {
	before, err := priorImage(ctx, tx, c)
	if err != nil {
		return err
	}
	var override *int
	var setBy *string
	if err := decodeOptional(before["win_probability_override"], &override); err != nil {
		return err
	}
	if err := decodeOptional(before["win_probability_set_by"], &setBy); err != nil {
		return err
	}
	if override == nil {
		return nil
	}
	lock, err := storekit.LockRow(ctx, tx, dealTable, c.DealID.UUID, storekit.LiveOnly)
	if err != nil {
		return err
	}
	patch := storekit.NewPatch()
	patch.Set("win_probability_override", nil, *override)
	patch.Set("win_probability_set_by", nil, setBy)
	if err := applyDealPatchLocked(ctx, tx, patch, lock); err != nil {
		return fmt.Errorf("restore the probability the close cleared: %w", err)
	}
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "update", "deal", c.DealID.UUID,
		patch.Before(), patch.After(), evidence)
	if err != nil {
		return fmt.Errorf("audit the restored probability: %w", err)
	}
	return storekit.EmitEvent(ctx, tx, auditID, c.DealID.UUID,
		crmcontracts.PublicEventDealUpdated{ChangedFields: patch.After()})
}

// decodeOptional reads one audit image value; an absent key leaves out nil.
func decodeOptional[T any](raw json.RawMessage, out **T) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode the prior image: %w", err)
	}
	return nil
}
