// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CloseDatePreviewAction is what the sweep would do with an affected deal.
type CloseDatePreviewAction string

const (
	// CloseDatePreviewRepair replaces the machine estimate with today's.
	CloseDatePreviewRepair CloseDatePreviewAction = "repair_estimate"
	// CloseDatePreviewAskOwner asks the owner about an estimate that ran out.
	CloseDatePreviewAskOwner CloseDatePreviewAction = "ask_owner"
	// CloseDatePreviewReview leaves the deal to a human and writes nothing.
	CloseDatePreviewReview CloseDatePreviewAction = "review"
)

// CloseDatePreviewRow is one open deal whose close date needs attention.
type CloseDatePreviewRow struct {
	DealID        ids.DealID
	DealName      string
	ExpectedClose time.Time
	Provenance    DateProvenance
	// EstimateBasis is set where the sweep recorded what the date came from and
	// the caller may read why.
	EstimateBasis *CorrectionEstimateBasis
	Action        CloseDatePreviewAction
	// ProposedClose is the replacement, for a repair only.
	ProposedClose *time.Time
}

// PreviewCloseDates lists the caller's readable deals whose estimate is too far
// out, has run out or cannot be placed. It writes nothing.
func (c *CloseDateCorrector) PreviewCloseDates(ctx context.Context) ([]CloseDatePreviewRow, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	bounds, err := c.passBounds(ctx)
	if err != nil {
		return nil, err
	}
	now := c.now().UTC()
	loc, candidates, err := c.previewCandidates(ctx, now, bounds)
	if err != nil {
		return nil, err
	}
	paces := map[ids.PipelineID]closeDatePace{}
	var out []CloseDatePreviewRow
	for _, cand := range candidates {
		pace, known := paces[cand.pipelineID]
		if !known {
			if pace, err = c.stageVelocityDays(ctx, cand.pipelineID); err != nil {
				return nil, fmt.Errorf("stage velocity for pipeline %s: %w", cand.pipelineID, err)
			}
			paces[cand.pipelineID] = pace
		}
		hygiene, err := c.assess(ctx, cand, pace, bounds, now, loc)
		if err != nil {
			return nil, err
		}
		writes := false
		if closeDateProvenance(cand.provisional, cand.expectedClose, cand.written) == CloseDateMachineEstimated {
			if writes, err = c.sweepWouldWrite(ctx, cand, hygiene); err != nil {
				return nil, err
			}
		}
		if row, affected := previewRow(cand, hygiene, writes, now, loc, bounds.horizonDays); affected {
			out = append(out, row)
		}
	}
	return out, nil
}

// sweepWouldWrite reports whether a pass now would write or ask on this deal:
// the sweep's own checks, without the write.
func (c *CloseDateCorrector) sweepWouldWrite(ctx context.Context, cand closeDateCandidate, hygiene CloseDateHygiene) (bool, error) {
	if nothingProposed(cand, hygiene) {
		return false, nil
	}
	held, err := c.leftAlone(ctx, cand, hygiene, proposalFor(cand, hygiene))
	if err != nil || held {
		return false, err
	}
	var writes bool
	err = c.db.Tx(ctx, func(tx pgx.Tx) error {
		on, err := maintenanceMayWrite(ctx, tx)
		if err != nil || !on || !hygiene.MissedEstimate {
			writes = on
			return err
		}
		asked, err := missedEstimateAsked(ctx, tx, cand.id, cand.expectedClose.Format(time.DateOnly), cand.ownerID)
		writes = !asked
		return err
	})
	return writes, err
}

func previewRow(
	cand closeDateCandidate, hygiene CloseDateHygiene, writes bool, now time.Time, loc *time.Location, horizonDays int,
) (CloseDatePreviewRow, bool) {
	row := CloseDatePreviewRow{
		DealID: cand.id, DealName: cand.name, ExpectedClose: *cand.expectedClose,
		Provenance:    closeDateProvenance(cand.provisional, cand.expectedClose, cand.written),
		EstimateBasis: correctionEstimateBasis(cand.written.evidence),
		Action:        CloseDatePreviewReview,
	}
	beyond := dateOnly(*cand.expectedClose).After(dateAt(now, loc).AddDate(0, 0, max(7, horizonDays)))
	if row.Provenance != CloseDateMachineEstimated {
		return row, row.Provenance == CloseDateProvenanceUnknown && beyond
	}
	if !beyond && !CloseIsOverdue(*cand.expectedClose, now, loc) {
		return row, false
	}
	switch {
	case writes && hygiene.MissedEstimate:
		row.Action = CloseDatePreviewAskOwner
	case writes && hygiene.Provisional:
		row.Action, row.ProposedClose = CloseDatePreviewRepair, hygiene.ProposedClose
	}
	return row, true
}

// previewCandidates reads the visible open deals whose date is past or further
// out than an estimate reaches.
func (c *CloseDateCorrector) previewCandidates(
	ctx context.Context, now time.Time, bounds closeDateBounds,
) (*time.Location, []closeDateCandidate, error) {
	var loc *time.Location
	var out []closeDateCandidate
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, nil, err
	}
	err := c.db.Tx(ctx, func(tx pgx.Tx) error {
		zone, err := c.installation.TimezoneApplied(ctx, tx)
		if err != nil {
			return fmt.Errorf("read the installation's timezone: %w", err)
		}
		if loc, err = installationZone(zone); err != nil {
			return err
		}
		today := storekit.WorkspaceDay(now, loc)
		args := []any{}
		arg := func(v any) int { args = append(args, v); return len(args) }
		where := storekit.SQLf("d.status = 'open' AND d.archived_at IS NULL AND (d.expected_close_date < $%d::date OR d.expected_close_date > $%d::date + $%d::int)",
			arg(today), arg(today), arg(max(7, bounds.horizonDays)))
		scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
		if err != nil {
			return err
		}
		shown, masked, err := auth.MaskExcludedClause(ctx, tx, maskObject, closeDateField, "d", arg)
		if err != nil {
			return err
		}
		if scope != "" {
			where += " AND " + scope
		}
		if masked {
			where += " AND " + shown
		}
		readable := BasisReadableSQL("written.evidence->>'"+basisOwnerKey+"'", "d", arg(ReaderOf(ctx)))
		rows, err := tx.Query(ctx, `
			SELECT d.id, `+closeDateCandidateColumns("CASE WHEN "+readable+" THEN written.evidence END")+`
			  FROM deal d JOIN stage s ON s.id = d.stage_id`+dateWriterSQL+`
			 WHERE `+where+`
			 ORDER BY d.expected_close_date DESC, d.id`, args...)
		if err != nil {
			return fmt.Errorf("close-date: reading the deals to preview: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			_, cand, err := scanCloseDateCandidate(rows)
			if err != nil {
				return err
			}
			out = append(out, cand)
		}
		return rows.Err()
	})
	return loc, out, err
}
