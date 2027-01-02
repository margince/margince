// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// readStages is the one assembly of a Stage, so every response carries the
// same version and counts. where filters `stage s` and binds against args.
func readStages(ctx context.Context, tx pgx.Tx, where string, args []any) ([]commonapi.Stage, error) {
	dealCount, err := visibleDealCount(ctx, &args, "d.stage_id = s.id")
	if err != nil {
		return nil, err
	}
	enabled, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), StageAutopilotEnabled)
	if err != nil {
		return nil, fmt.Errorf("read the stage move switch: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT s.id, s.pipeline_id, s.name, s.name_translations, s.position, s.semantic, s.win_probability,
		       s.created_at, s.updated_at, s.archived_at, s.version,
		       crit.required, crit.optional, `+dealCount+`, `+billingAskedStageSQL+`,
		       crit.kinds, s.semantic = 'open' AND s.archived_at IS NULL AND EXISTS (
		             SELECT 1 FROM stage later WHERE later.pipeline_id = s.pipeline_id AND later.position > s.position
		                AND later.semantic = 'open' AND later.archived_at IS NULL)
		  FROM stage s
		 CROSS JOIN LATERAL (
		       SELECT count(*) FILTER (WHERE c.required) AS required,
		              count(*) FILTER (WHERE NOT c.required) AS optional,
		              coalesce(array_agg(c.kind) FILTER (WHERE c.required), '{}') AS kinds
		         FROM stage_exit_criterion c
		        WHERE c.stage_id = s.id AND c.archived_at IS NULL) crit
		 WHERE `+where+`
		 ORDER BY s.pipeline_id, s.position`, args...)
	if err != nil {
		return nil, fmt.Errorf("read stages: %w", err)
	}
	defer rows.Close()
	out := []commonapi.Stage{}
	for rows.Next() {
		stage, err := scanStage(rows, enabled)
		if err != nil {
			return nil, err
		}
		out = append(out, stage)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read stages: %w", err)
	}
	return out, nil
}

func scanStage(rows pgx.Rows, enabled bool) (commonapi.Stage, error) {
	var out commonapi.Stage
	var stageID, pipelineID ids.UUID
	var version commonapi.RowVersion
	var criteria commonapi.StageExitCriteriaCounts
	var translations map[string]string
	var kinds []string
	var movable bool
	err := rows.Scan(&stageID, &pipelineID, &out.Name, &translations, &out.Position, &out.Semantic, &out.WinProbability,
		&out.CreatedAt, &out.UpdatedAt, &out.ArchivedAt, &version,
		&criteria.Required, &criteria.Optional, &out.DealCount, &out.AsksForBilling, &kinds, &movable)
	if err != nil {
		return out, fmt.Errorf("scan stage: %w", err)
	}
	out.Id = openapi_types.UUID(stageID)
	out.PipelineId = openapi_types.UUID(pipelineID)
	out.Version = &version
	out.ExitCriteria = &criteria
	if movable {
		out.AutomaticMove = automaticMove(enabled, kinds, criteria.Optional)
	}
	out.NameTranslations = labeltranslation.ToWire(translations)
	return out, nil
}

func automaticMove(enabled bool, kinds []string, optional int) *commonapi.StageAutomaticMove {
	required := make([]CriterionKind, len(kinds))
	for i, kind := range kinds {
		required[i] = CriterionKind(kind)
	}
	block := BlockOfStage(required, optional)
	out := &commonapi.StageAutomaticMove{Enabled: enabled, Ready: block == ""}
	if block == "" {
		return out
	}
	reason := commonapi.StageAutomaticMoveBlockedReason(block)
	out.BlockedReason = &reason
	if block.AsksNothing() {
		suggested := make([]commonapi.SuggestedExitCriterion, 0, len(SuggestedCriteria()))
		for _, s := range SuggestedCriteria() {
			suggested = append(suggested, commonapi.SuggestedExitCriterion{
				Code: commonapi.SuggestedExitCriterionCode(s.Code), Kind: commonapi.SuggestedExitCriterionKind(s.Kind),
			})
		}
		out.SuggestedCriteria = &suggested
	}
	return out
}

func readStage(ctx context.Context, tx pgx.Tx, id ids.StageID, archived storekit.ArchivedFilter) (commonapi.Stage, error) {
	where := `s.id = $1`
	if archived == storekit.LiveOnly {
		where += ` AND s.archived_at IS NULL`
	}
	stages, err := readStages(ctx, tx, where, []any{id})
	if err != nil {
		return commonapi.Stage{}, err
	}
	if len(stages) == 0 {
		return commonapi.Stage{}, apperrors.ErrNotFound
	}
	return stages[0], nil
}
