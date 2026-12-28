// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (s *Store) archiveRelationshipTx(ctx context.Context, tx pgx.Tx, id ids.UUID, ifVersion *int64, evidence map[string]any) (relationshipRow, error) {
	if err := auth.Require(ctx, "relationship", principal.ActionRead); err != nil {
		return relationshipRow{}, err
	}
	var out relationshipRow
	var err error

	// Employment writers take the contact lock before touching either edge.
	if err := lockContactForEmployment(ctx, tx, id); err != nil {
		return relationshipRow{}, err
	}
	if _, err := storekit.LockRow(ctx, tx, "relationship", id, storekit.IncludeArchived); err != nil {
		return relationshipRow{}, err
	}
	current, err := s.visibleRelationship(ctx, tx, id)
	if err != nil {
		return relationshipRow{}, err
	}
	if err := requireRelationshipRemovalGrants(ctx, current); err != nil {
		return relationshipRow{}, err
	}
	// Before the anchor's live gate: an edge archived with its contact or
	// company answers a repeat archive as a no-op, not as a refusal.
	if archived, err := auth.ArchivedAlready(ctx, tx, "relationship", id); err != nil || archived {
		return current, err
	}
	if err := ensureRelationshipAnchorWritable(ctx, tx, current.Kind, current.endpoints()); err != nil {
		return relationshipRow{}, err
	}
	p := storekit.NewPatch()
	p.Set("archived_at", nil, time.Now().UTC())
	if err := p.ApplyGuarded(ctx, tx, "relationship", id, ifVersion); err != nil {
		return relationshipRow{}, err
	}
	row := tx.QueryRow(ctx, `SELECT `+relationshipColumns+` FROM relationship WHERE id = $1`, id)
	if out, err = scanRelationship(row); errors.Is(err, pgx.ErrNoRows) {
		return relationshipRow{}, apperrors.ErrNotFound
	} else if err != nil {
		return relationshipRow{}, err
	}
	if err := emitRelationshipChangeWithEvidence(ctx, tx, "archive", nil, out, evidence); err != nil {
		return relationshipRow{}, err
	}
	if out.Kind != employmentKind || out.ContactID == nil {
		return out, nil
	}
	capturedBy, err := storekit.CapturedBy(ctx)
	if err != nil {
		return relationshipRow{}, err
	}
	return out, promoteThenFileEmployerTwins(ctx, tx, *out.ContactID, capturedBy, s.consumerMailMatcher)
}

// requireRelationshipArchive asks the authority questions of an edge removal,
// shared by the archive and its stage-time refusal. A deal stakeholder seat is
// removed by whoever may write its deal, as it is added; every other kind also
// needs the relationship delete grant. dealseat.RemovalGrants names that grant,
// so a staged archive and an undo ask the same.
func requireRelationshipArchive(ctx context.Context, tx pgx.Tx, current relationshipRow) error {
	if err := requireRelationshipRemovalGrants(ctx, current); err != nil {
		return err
	}
	return ensureRelationshipAnchorWritable(ctx, tx, current.Kind, current.endpoints())
}

// requireRelationshipRemovalGrants is the part of requireRelationshipArchive
// that reads only the caller's grants. A repeat archive asks it too, so an
// archived edge refuses the same caller a live one refuses.
func requireRelationshipRemovalGrants(ctx context.Context, current relationshipRow) error {
	if err := refuseGenericProjectCompany(current.Kind); err != nil {
		return err
	}
	if err := auth.RequireAny(ctx, "relationship", dealseat.RemovalGrants(current.Kind)...); err != nil {
		return err
	}
	anchorObject, _ := relationshipAnchor(current.Kind)
	return auth.Require(ctx, anchorObject, principal.ActionUpdate)
}

// stampEdgeVerbs sets each listed edge's answers from the archive's and the
// patch's own gates. A screen then offers a verb where its write is admitted.
func stampEdgeVerbs(ctx context.Context, tx pgx.Tx, rows []relationshipRow) error {
	for i := range rows {
		canArchive, err := edgeWriteAdmitted(requireRelationshipArchive(ctx, tx, rows[i]))
		if err != nil {
			return err
		}
		canUpdate, err := edgeWriteAdmitted(requireRelationshipPatch(ctx, tx, rows[i]))
		if err != nil {
			return err
		}
		rows[i].CanArchive, rows[i].CanUpdate = &canArchive, &canUpdate
	}
	return nil
}

// edgeWriteAdmitted reads a gate's refusal as an answer. Any other error stays
// an error: a failed probe is not a denial.
func edgeWriteAdmitted(refusal error) (bool, error) {
	var kindErr *RelationshipKindError
	if refusal == nil {
		return true, nil
	}
	if errors.Is(refusal, apperrors.ErrPermissionDenied) || errors.Is(refusal, apperrors.ErrNotFound) ||
		errors.Is(refusal, apperrors.ErrArchived) || errors.As(refusal, &kindErr) {
		return false, nil
	}
	return false, refusal
}
