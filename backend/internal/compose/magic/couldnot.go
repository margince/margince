// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package magic

// The could-not-complete lane: work that was agreed and did not land.
//
// ITS OWN LANE, and never folded into done. A failure reported as an achievement
// is the one thing this surface must not do — a rep who reads "drafted the recap"
// and acts as though it was sent has been misled by the product, not by a
// system that broke.
//
// ITS SUBJECT IS A FIRING THAT DID NOT LAND: an automation run failed or
// blocked, whose rule is live and enabled, so the reader is owed the news that
// the last firing did nothing. The standing condition of a source is the
// watching lane's subject instead, and the split is what keeps one fault from
// being reported twice.

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// TroubledRuns answers the automations that failed or were blocked.
//
// A seam because automation is a sibling module: compose injects the edge rather
// than this package importing it.
type TroubledRuns interface {
	TroubledRuns(ctx context.Context, since time.Time, limit int) ([]automation.TroubledAutomationRun, error)
}

// nothingToUndo is the reason a could-not-complete line carries: the action did
// not happen, so its absence is not a change to reverse.
var nothingToUndo = "no_completed_change"

// couldNotComplete reads the work that did not land.
//
// A REFUSED read is named to the caller rather than folded into an empty lane:
// "you may not see this" and "nothing failed" are different answers, and a
// receipt that conflated them would tell an administrator their machinery is
// healthy on the day they lost the grant to check.
func (s *Service) couldNotComplete(
	ctx context.Context, since time.Time, limit int,
) ([]commonapi.MagicLine, *briefapi.WorklistSourceUnavailable, error) {
	if s.troubled == nil {
		return []commonapi.MagicLine{}, nil, nil
	}
	runs, err := s.troubled.TroubledRuns(ctx, since, limit)
	if err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return []commonapi.MagicLine{}, &briefapi.WorklistSourceUnavailable{
				Source: sourceAutomationHealth,
				Reason: briefapi.WorklistSourceUnavailableReasonWithheld,
			}, nil
		}
		return nil, nil, err
	}
	lines := make([]commonapi.MagicLine, 0, len(runs))
	for _, run := range runs {
		lines = append(lines, troubledLine(run))
	}
	return lines, nil, nil
}

// sourceAutomationHealth names this lane where a refusal is reported, in the
// worklist's own source vocabulary so a client that already draws those names
// needs no second one.
const sourceAutomationHealth = "automation_run"

// troubledLine dresses one failed firing.
//
// The rule's own id is the entity, not the run's: a reader who wants to act goes
// to the rule, and two failures of one rule name one thing to fix rather than
// two things to look at.
func troubledLine(run automation.TroubledAutomationRun) commonapi.MagicLine {
	values := map[string]string{"name": run.Name, "outcome": run.Outcome, "reason_code": run.ReasonCode}
	if run.Reason != nil {
		values["reason"] = *run.Reason
	}
	consequence := "magic.consequence.automation_did_nothing"
	return commonapi.MagicLine{
		Id:         openapi_types.UUID(run.ID),
		OccurredAt: run.CreatedAt,
		Lane:       commonapi.MagicLineLaneMagicLaneCouldNotComplete,
		Summary: commonapi.MagicSentence{
			Key:    "magic.action.automation_troubled",
			Values: &values,
		},
		Entity: &commonapi.MagicEntityRef{
			Type:  "automation",
			Id:    openapi_types.UUID(run.AutomationID.UUID),
			Label: &run.Name,
		},
		Consequence: &consequence,
		Actor: commonapi.MagicActor{
			Type: commonapi.MagicActorTypeMagicActorSystem,
			Id:   "system:automation",
		},
		// A firing that did not happen has nothing to take back. Saying so
		// explicitly beats leaving the field absent, which a client would have
		// to guess about.
		// Never undoable, and not for want of asking: this lane is what the
		// machine could NOT do. A failed run and an undecided approval have no
		// committed change behind them, so there is nothing to put back.
		Undo: &commonapi.MagicUndo{Undoable: false, Reason: &nothingToUndo},
	}
}
