// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The decision half of the dedupe review queue: the three verbs a human may
// spend on a pair, and the authority each of them needs. dedupequeue.go owns
// the reading half — the list, the single read and their row scope.
//
// A verdict is not a read. Dismissing closes the pair for the whole workspace.
// An undo puts it back into everyone's queue. So both need write authority over
// one of the two records (MayDecidePair). Merge checks its own authority inside
// the merge verb, with a different refusal.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// admitPairDecision admits a dismissal or its undo: no read seat, and
// MayDecidePair asked of auth.EnsureWritable on each end. The verdict changes
// neither record, so the caller who may change one of them may decide it.
//
// It refuses with 403, not 404: GetDedupeCandidate has already shown this
// caller both ends, so existence-hiding has nothing left to hide.
//
// It takes the caller's transaction, so the check and the queue write commit
// together and a grant revoked in between cannot leave the write standing.
func admitPairDecision(ctx context.Context, tx pgx.Tx, row DedupeCandidateRow) error {
	if readSeat(ctx) {
		return fmt.Errorf("a read seat decides no duplicate pair: %w", apperrors.ErrPermissionDenied)
	}
	var writers PairWriters
	for _, end := range []struct {
		id       ids.UUID
		writable *bool
	}{{row.LeftID, &writers.Left}, {row.RightID, &writers.Right}} {
		err := auth.EnsureWritable(ctx, tx, row.EntityType, end.id)
		if err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) && !errors.Is(err, apperrors.ErrNotFound) {
			return err
		}
		*end.writable = err == nil
	}
	if !MayDecidePair(writers) {
		return fmt.Errorf("you may change neither record of this pair, so ask an owner of one to decide it: %w",
			apperrors.ErrPermissionDenied)
	}
	return nil
}

// DisposeDedupeCandidate decides one pair. merge executes the owner's
// merge verb with the LOSER folding into the winner; not_a_duplicate
// suppresses the pair forever. A human, or an agent acting for one: the
// not_a_duplicate arm is undoable, and the merge arm is the same merge verb
// merge_records runs.
func (s *Store) DisposeDedupeCandidate(ctx context.Context, id ids.UUID, disposition string, winnerID *ids.UUID) (DedupeCandidateRow, error) {
	if err := auth.RequireActingForAHuman(ctx, "a dedupe pair is decided"); err != nil {
		return DedupeCandidateRow{}, err
	}
	actor, _ := principal.Actor(ctx)
	row, err := s.GetDedupeCandidate(ctx, id)
	if err != nil {
		return DedupeCandidateRow{}, err
	}
	if err := requireDedupeWrite(ctx, row.EntityType); err != nil {
		return DedupeCandidateRow{}, err
	}
	if row.Disposition != dispositionOpen {
		return DedupeCandidateRow{}, errAlreadyDisposed(row.Disposition)
	}

	switch disposition {
	case "merge":
		if err := s.disposeMerge(ctx, id, row, winnerID, actor.UserID); err != nil {
			return DedupeCandidateRow{}, err
		}
	case dispositionNotDuplicate:
		// Per arm, not before the switch. The merge arm takes its own
		// write-authority probe through recordmerge.Pair. Pair answers a bare
		// conflict for a target the caller cannot see. So its refusal names no
		// record the caller has not already been handed. A probe out here would
		// pre-empt that with a 403.
		if err := s.writePairDecision(ctx, row, func(ctx context.Context, tx pgx.Tx) error {
			return setDedupeDispositionTx(ctx, tx, row.ID, dispositionNotDuplicate, actor.UserID)
		}); err != nil {
			return DedupeCandidateRow{}, err
		}
	default:
		return DedupeCandidateRow{}, &DedupeInputError{Field: "disposition", Msg: "must be merge or not_a_duplicate"}
	}
	return s.GetDedupeCandidate(ctx, id)
}

// DismissDedupeCandidates dismisses several open pairs in one transaction.
// Each pair is admitted and audited as DisposeDedupeCandidate does it.
// A refusal on any pair leaves all of them open.
func (s *Store) DismissDedupeCandidates(ctx context.Context, candidateIDs []ids.UUID) error {
	if err := auth.RequireActingForAHuman(ctx, "a dedupe pair is decided"); err != nil {
		return err
	}
	actor, _ := principal.Actor(ctx)
	sorted := sortedUUIDs(candidateIDs...)
	rows := make([]DedupeCandidateRow, 0, len(sorted))
	for _, id := range sorted {
		row, err := s.GetDedupeCandidate(ctx, id)
		if err != nil {
			return err
		}
		if err := requireDedupeWrite(ctx, row.EntityType); err != nil {
			return err
		}
		if row.Disposition != dispositionOpen {
			return errAlreadyDisposed(row.Disposition)
		}
		rows = append(rows, row)
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		for _, row := range rows {
			if err := admitPairDecision(ctx, tx, row); err != nil {
				return err
			}
			if err := setDedupeDispositionTx(ctx, tx, row.ID, dispositionNotDuplicate, actor.UserID); err != nil {
				return err
			}
		}
		return nil
	})
}

// disposeMerge is the merge arm: validate the winner, then mark and merge in
// ONE transaction — the CAS on open (so a concurrent decision cannot
// double-merge) and the merge itself commit together or not at all.
//
// It used to be three transactions: mark, merge, and a compensating re-open on
// failure. That compensation was not a guarantee. A re-open that itself failed
// — or a process that stopped between the mark and the merge — left the
// candidate at 'merged' with no merge behind it, suppressed for the whole
// workspace, invisible in every queue, with nothing to repair it. errors.Join
// reported it to the caller and that was the end of it (#1970).
//
// Now it has the shape dismiss and undo already had: the probe and the write in
// one commit. A merge the verb refuses takes the mark down with it because the
// mark was never committed, rather than because a second write put it back.
//
// The RBAC verb and the active-column read stay OUTSIDE the transaction, which
// is where the exported merge verbs do them too — they need no transaction, and
// holding the pair lock across them would widen the lock for nothing.
func (s *Store) disposeMerge(ctx context.Context, id ids.UUID, row DedupeCandidateRow, winnerID *ids.UUID, by ids.UUID) error {
	if winnerID == nil || (*winnerID != row.LeftID && *winnerID != row.RightID) {
		return &DedupeInputError{Field: "winner_id", Msg: "must be one of the pair"}
	}
	loser := row.LeftID
	if loser == *winnerID {
		loser = row.RightID
	}
	if err := auth.Require(ctx, row.EntityType, principal.ActionUpdate); err != nil {
		return err
	}
	capturedBy, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx, row.EntityType)
		if err != nil {
			return err
		}
		// A company merge takes the name lock before the pair row, the order
		// every company write keeps: a domain claim holding the name lock while
		// it files this same pair would otherwise wait on the row this merge
		// holds, while the merge waits on its lock.
		if row.EntityType == entityCompany {
			if err := lockCompanyNameWrites(ctx, tx); err != nil {
				return err
			}
		}
		// A contact merge takes the stops and then both rows before the pair
		// row, the order a case merge and a direct merge keep.
		if row.EntityType == entityContact {
			if err := s.lockMergingContacts(ctx, tx, sortedUUIDs(row.LeftID, row.RightID)); err != nil {
				return err
			}
		}
		if err := setDedupeDispositionTx(ctx, tx, id, dispositionMerged, by); err != nil {
			return err
		}
		return s.executeDedupeMergeTx(ctx, tx, row.EntityType, loser, *winnerID, active, capturedBy)
	})
}

// executeDedupeMergeTx runs the ONE merge implementation for the pair's type,
// inside the caller's transaction.
//
// The transaction-scoped spellings rather than the exported verbs: those open
// their own transaction, which is exactly what kept the mark and the merge
// apart. Their pre-transaction guards are hoisted to disposeMerge above so
// nothing is skipped by taking this route — the self-merge check is not among
// them because the loser is derived as the OTHER end of the pair and cannot
// equal the winner.
func (s *Store) executeDedupeMergeTx(
	ctx context.Context, tx pgx.Tx, entityType string, loser, winner ids.UUID,
	active []fieldcatalog.Column, capturedBy string,
) error {
	switch entityType {
	case entityContact:
		_, err := s.mergeContactTx(ctx, tx, ids.From[ids.ContactKind](loser), ids.From[ids.ContactKind](winner), nil, active)
		return err
	case entityCompany:
		_, err := s.mergeCompanyTx(ctx, tx, ids.From[ids.CompanyKind](loser), ids.From[ids.CompanyKind](winner), nil, active)
		return err
	case entityLead:
		_, err := s.mergeLeadTx(ctx, tx, ids.From[ids.LeadKind](loser), ids.From[ids.LeadKind](winner), active, capturedBy)
		return err
	default:
		return fmt.Errorf("contacts: unmergeable entity type %q", entityType)
	}
}

// writePairDecision commits a human's verdict on a pair under the authority
// that verdict needs. admitPairDecision and the write share one transaction.
// So a grant revoked between them cannot leave the write standing.
//
// The WRITE is the parameter and the probe is not, which is the direction that
// matters. A caller cannot reach this and skip the guard; it can only choose
// which decision to record under it. The paths that must NOT probe —
// disposeMerge's mark and its compensating rollback — do not come through here
// at all, so no flag decides whether a guard runs.
func (s *Store) writePairDecision(ctx context.Context, row DedupeCandidateRow,
	write func(context.Context, pgx.Tx) error,
) error {
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := admitPairDecision(ctx, tx, row); err != nil {
			return err
		}
		return write(ctx, tx)
	})
}

func setDedupeDispositionTx(ctx context.Context, tx pgx.Tx, id ids.UUID, disposition string, by ids.UUID) error {
	tag, err := tx.Exec(ctx, `
		UPDATE dedupe_candidate SET disposition = $2, disposed_by = NULLIF($3::uuid, $4::uuid), disposed_at = now()
		WHERE id = $1 AND disposition = 'open'`, id, disposition, by, ids.Nil)
	if err != nil {
		return fmt.Errorf("contacts: disposing dedupe candidate: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errAlreadyDisposed("by a concurrent decision")
	}
	_, err = storekit.Audit(ctx, tx, "resolve", auditEntityDedupe, id,
		map[string]any{auditKeyDisposition: dispositionOpen},
		map[string]any{auditKeyDisposition: disposition})
	return err
}

func reopenDedupeCandidateTx(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	// The disposition being lifted is read under the row's own lock, because the
	// audit row has to name it: a reversal that cannot say which disposition it
	// lifted is a reversal nobody can check afterwards. The lock is what makes
	// reading it in a separate statement honest — without it the value could be
	// whatever the next writer had already put there, and the audit row would
	// describe two transactions as one.
	var was string
	err := tx.QueryRow(ctx, `
		SELECT disposition FROM dedupe_candidate WHERE id = $1 FOR UPDATE`, id).Scan(&was)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("the duplicate candidate to re-open is gone: %w", apperrors.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("contacts: reading the disposition to lift: %w", err)
	}
	if was == dispositionOpen {
		// Already open (a concurrent undo) — the desired state holds.
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE dedupe_candidate SET disposition = 'open', disposed_by = NULL, disposed_at = NULL
		WHERE id = $1 AND disposition <> 'open'`, id)
	if err != nil {
		return fmt.Errorf("contacts: re-opening dedupe candidate: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, err = storekit.Audit(ctx, tx, "restore", auditEntityDedupe, id,
		map[string]any{auditKeyDisposition: was}, map[string]any{auditKeyDisposition: dispositionOpen})
	return err
}

// UndoDedupeDisposition re-opens a dismissed pair (the suppression lifts).
// A merged pair answers ErrNotUndoable: reversing a merge needs the merge
// verb's own reversibility (PO-AC-M6), which does not exist yet — the
// queue must not pretend otherwise.
func (s *Store) UndoDedupeDisposition(ctx context.Context, id ids.UUID) (DedupeCandidateRow, error) {
	if err := auth.RequireActingForAHuman(ctx, "a dedupe pair is re-opened"); err != nil {
		return DedupeCandidateRow{}, err
	}
	row, err := s.GetDedupeCandidate(ctx, id)
	if err != nil {
		return DedupeCandidateRow{}, err
	}
	if err := requireDedupeWrite(ctx, row.EntityType); err != nil {
		return DedupeCandidateRow{}, err
	}
	switch row.Disposition {
	case dispositionOpen:
		return DedupeCandidateRow{}, fmt.Errorf("the duplicate candidate is already open: %w", apperrors.ErrConflict)
	case dispositionMerged:
		return DedupeCandidateRow{}, ErrNotUndoable
	}
	// Through writePairDecision, not reopenDedupeCandidate directly: that
	// function has a second caller which is not a user act — disposeMerge
	// reopens the row as the compensating rollback of a merge that failed, and
	// a grant revoked mid-flight must not strand a candidate at 'merged' with
	// no merge behind it.
	if err := s.writePairDecision(ctx, row, func(ctx context.Context, tx pgx.Tx) error {
		live, err := lockLiveDedupeSubjects(ctx, tx, row.EntityType, row.LeftID, row.RightID)
		if err != nil {
			return err
		}
		if !live {
			return apperrors.ErrNotFound
		}
		return reopenDedupeCandidateTx(ctx, tx, row.ID)
	}); err != nil {
		return DedupeCandidateRow{}, err
	}
	return s.GetDedupeCandidate(ctx, id)
}
