// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvals

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/approvalplan"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PlanSight reads a plan's footprint and checks a reader against it. An
// approval no longer pending then keeps the sight and mask rules of a pending one.
type PlanSight struct {
	// Footprint builds the plan as a pending read does and keeps what it
	// touched; nil when the build proves nothing a reader could clear.
	Footprint func(context.Context, crmcontracts.Approval) (*approvalplan.Footprint, error)
	// Clears answers, for each approval, whether the caller opens every record
	// and sees every field its footprint names. A nil footprint is one no
	// writer stored. A page asks in one call, so each record type is read one time.
	Clears func(context.Context, []crmcontracts.Approval, []*approvalplan.Footprint) ([]bool, error)
}

// WithPlanSight connects decided and expired approvals to the readers of the
// records their plan touched.
func (s *Service) WithPlanSight(sight PlanSight) *Service {
	s.planSight = sight
	return s
}

// planFootprint builds the footprint of a's plan, with edited in place of the
// staged call when the decision carries an edit.
func (s *Service) planFootprint(ctx context.Context, a row, edited json.RawMessage) (*approvalplan.Footprint, error) {
	proposal, err := editedProposal(ctx, a, edited, s.now())
	if err != nil {
		return nil, err
	}
	return s.planSight.Footprint(s.withPreviewEffect(ctx, a), proposal)
}

// footprintToStore is the footprint a decision or an expiry of id writes,
// built before its transaction because the build opens its own.
func (s *Service) footprintToStore(ctx context.Context, id ids.ApprovalID, edited json.RawMessage) (json.RawMessage, error) {
	if s.planSight.Footprint == nil {
		return nil, nil
	}
	var a row
	err := s.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		a, err = get(ctx, tx, id)
		return err
	})
	if errors.Is(err, apperrors.ErrNotFound) {
		// The writer refuses a missing row in its own words.
		return nil, nil
	}
	if err != nil || a.Status != statusPending {
		return nil, err
	}
	return s.encodedFootprint(ctx, a, edited), nil
}

// bundleFootprints is footprintToStore for every pending member of a bundle.
func (s *Service) bundleFootprints(ctx context.Context, bundleID ids.UUID) (map[ids.ApprovalID]json.RawMessage, error) {
	out := map[ids.ApprovalID]json.RawMessage{}
	if s.planSight.Footprint == nil {
		return out, nil
	}
	var members []row
	err := s.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		members, _, err = bundleMembers(ctx, tx, bundleID, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, a := range members {
		if a.Status == statusPending {
			out[a.ID] = s.encodedFootprint(ctx, a, nil)
		}
	}
	return out, nil
}

// encodedFootprint answers nil when the plan cannot be built, so the row reads
// as metadata only rather than blocking the verdict on a preview outage.
func (s *Service) encodedFootprint(ctx context.Context, a row, edited json.RawMessage) json.RawMessage {
	footprint, err := s.planFootprint(ctx, a, edited)
	if err != nil {
		s.logger().WarnContext(ctx, "approval plan footprint not built; the approval will show metadata only", "approval", a.ID, "err", err)
		return nil
	}
	if footprint == nil {
		return nil
	}
	encoded, err := json.Marshal(footprint)
	if err != nil {
		s.logger().WarnContext(ctx, "approval plan footprint not encoded; the approval will show metadata only", "approval", a.ID, "err", err)
		return nil
	}
	return encoded
}

// pastPlansHidden answers, for each approval no longer pending, whether its
// plan stays behind for the caller. One Clears call checks the whole page.
func (s *Service) pastPlansHidden(ctx context.Context, rows []crmcontracts.Approval, subjects []row) ([]bool, error) {
	hidden := make([]bool, len(rows))
	if s.planSight.Clears == nil {
		return hidden, nil
	}
	var asked []crmcontracts.Approval
	var footprints []*approvalplan.Footprint
	var at []int
	for i := range rows {
		if rows[i].Status == crmcontracts.ApprovalStatusPending {
			continue
		}
		footprint, err := s.pastFootprint(ctx, subjects[i])
		if err != nil && !errors.Is(err, errNoPastFootprint) {
			return nil, err
		}
		if footprint == nil && s.runsAsAgent(subjects[i]) {
			hidden[i] = true
			continue
		}
		asked, footprints, at = append(asked, rows[i]), append(footprints, footprint), append(at, i)
	}
	if len(asked) == 0 {
		return hidden, nil
	}
	clears, err := s.planSight.Clears(ctx, asked, footprints)
	if err != nil {
		return nil, err
	}
	for j, i := range at {
		hidden[i] = !clears[j]
	}
	return hidden, nil
}

// errNoPastFootprint is a decided approval with no footprint to read. A caller
// treats it as a missing footprint, never as a failure.
var errNoPastFootprint = errors.New("approvals: no stored plan footprint")

func (s *Service) pastFootprint(ctx context.Context, subject row) (*approvalplan.Footprint, error) {
	if subject.Status == statusPending && s.planSight.Footprint != nil {
		return s.planFootprint(ctx, subject, nil)
	}
	if len(subject.PlanFootprint) == 0 {
		return nil, errNoPastFootprint
	}
	var footprint approvalplan.Footprint
	if err := json.Unmarshal(subject.PlanFootprint, &footprint); err != nil {
		// A footprint that does not decode proves nothing, as a missing one.
		return nil, errors.Join(errNoPastFootprint, err)
	}
	return &footprint, nil
}

// withheldPlan is the preview a reader gets for a past plan hidden from them.
// Every surface then words it as it words a pending one.
func withheldPlan() *crmcontracts.ApprovalPreview {
	return &crmcontracts.ApprovalPreview{Version: 1, State: PreviewNeedsWiderSight, Changes: []crmcontracts.ApprovalPreviewChange{}}
}
