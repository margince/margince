// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func admitProjectCreation(ctx context.Context, tx pgx.Tx, in CreateProjectInput, fallback *ids.UserID) (CreateProjectInput, error) {
	in, err := admitSourceAndOwner(ctx, tx, in, fallback)
	if err != nil {
		return CreateProjectInput{}, err
	}
	if err := auth.EnsureReferenceTarget(ctx, tx, "company_id", "company", in.CompanyID.UUID); err != nil {
		return CreateProjectInput{}, err
	}
	return admitRest(ctx, tx, in)
}

// admitSourceAndOwner is the admission of the channel the project arrives by and
// the owner it is given.
func admitSourceAndOwner(ctx context.Context, tx pgx.Tx, in CreateProjectInput, fallback *ids.UserID) (CreateProjectInput, error) {
	if err := provenance.AdmitRecordSource(in.Source); err != nil {
		return CreateProjectInput{}, err
	}
	owner, err := storekit.NewRecordOwnerWithDefault(ctx, tx, in.OwnerID, fallback)
	if err != nil {
		return CreateProjectInput{}, err
	}
	in.OwnerID = owner
	return in, nil
}

// admitRest is the admission of what a create names besides its owner and
// company: the author's seat, the start phase and the chosen key.
func admitRest(ctx context.Context, tx pgx.Tx, in CreateProjectInput) (CreateProjectInput, error) {
	if err := storekit.RefuseUnknownSeat(ctx, tx, in.Author); err != nil {
		return CreateProjectInput{}, err
	}
	if err := refuseStartPhase(in.Phase); err != nil {
		return CreateProjectInput{}, err
	}
	if in.Key != nil {
		key, err := normalizeChosenKey(*in.Key)
		if err != nil {
			return CreateProjectInput{}, err
		}
		if err := refuseChosenKey(ctx, tx, key); err != nil {
			return CreateProjectInput{}, err
		}
		in.Key = &key
	}
	return in, nil
}

// StartPhase is the phase the project is born in.
func (in CreateProjectInput) StartPhase() string {
	if in.Phase == "" {
		return PhaseInitiative
	}
	return in.Phase
}

// startPhases are the phases a project may be born in.
var startPhases = []string{PhaseInitiative, PhasePursuing, PhaseDelivering}

// StartPhases are the phases a project may be born in, for a writer that checks
// a file's phase before it asks the store.
func StartPhases() []string { return slices.Clone(startPhases) }

// refuseStartPhase admits every phase but closed: closing is a claim that the
// work ended, which needs a reason and a project that existed to end.
func refuseStartPhase(phase string) error {
	if phase == "" || slices.Contains(startPhases, phase) {
		return nil
	}
	return &ProjectStartPhaseError{}
}

// ProjectStartPhaseError maps to 422: a project starts in initiative, pursuing
// or delivering.
type ProjectStartPhaseError struct{}

func (e *ProjectStartPhaseError) Error() string {
	return "a new project starts in initiative, pursuing or delivering; close it after it is created"
}

// FieldFault names the create body's phase field.
func (e *ProjectStartPhaseError) FieldFault() (field, code, message string) {
	return "phase", "invalid_phase", e.Error()
}

// PreviewProjectCreationForActor leaves key allocation to the writer rather than reserving it in review.
func (s *Store) PreviewProjectCreationForActor(ctx context.Context, in CreateProjectInput, creator principal.Principal) (CreateProjectInput, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionCreate); err != nil {
		return CreateProjectInput{}, err
	}
	creatorCtx := principal.WithActor(ctx, creator)
	if err := auth.Require(creatorCtx, projectObject, principal.ActionCreate); err != nil {
		return CreateProjectInput{}, err
	}
	if _, err := storekit.CapturedBy(creatorCtx); err != nil {
		return CreateProjectInput{}, err
	}
	var out CreateProjectInput
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		out, err = admitProjectCreation(ctx, tx, in, storekit.OwnerOrActor(creatorCtx))
		if err != nil {
			return err
		}
		// The creator's authority, because the create links the deal as them.
		if out.DealID != nil {
			if err := s.checkDeal(creatorCtx, tx, *out.DealID, out.CompanyID, out.DealStatuses); err != nil {
				return err
			}
		}
		out.CustomFields, err = storekit.CreateFieldValues(active, in.CustomFields)
		return err
	})
	if err != nil {
		return CreateProjectInput{}, err
	}
	return out, nil
}
