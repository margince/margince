// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// cleanPipelineUpdate normalizes the name and deal name template an update
// sets, before any row is locked.
func cleanPipelineUpdate(in UpdatePipelineInput) (UpdatePipelineInput, error) {
	if in.Name != nil {
		name, err := cleanLadderName("name", *in.Name)
		if err != nil {
			return in, err
		}
		in.Name = &name
	}
	return in.withCleanTemplate()
}

// insertStage writes the new stage row. A name or position the pipeline
// already holds answers as that field's conflict.
func insertStage(ctx context.Context, tx pgx.Tx, in CreateStageInput, probability int, translations map[string]string) (ids.StageID, error) {
	var stageID ids.StageID
	err := tx.QueryRow(ctx, `
		INSERT INTO stage (pipeline_id, name, position, semantic, win_probability, name_translations)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		in.PipelineID, in.Name, in.Position, in.Semantic, probability, translations).Scan(&stageID)
	if err != nil {
		if refused := stageUniqueRefusal(err, &in.Name, &in.Position); refused != nil {
			return ids.StageID{}, refused
		}
		return ids.StageID{}, fmt.Errorf("insert stage: %w", err)
	}
	return stageID, nil
}

// cleanStageUpdate checks the position and normalizes the name and its
// translations before any row is locked.
func cleanStageUpdate(in UpdateStageInput) (UpdateStageInput, error) {
	if in.Position != nil {
		if err := checkStagePosition(*in.Position); err != nil {
			return in, err
		}
	}
	if in.Name != nil {
		name, err := cleanLadderName("name", *in.Name)
		if err != nil {
			return in, err
		}
		in.Name = &name
	}
	if in.NameTranslations != nil {
		translations, err := labeltranslation.Normalize(stageNameTranslationsField, in.NameTranslations)
		if err != nil {
			return in, err
		}
		in.NameTranslations = translations
	}
	return in, nil
}

// refuseStageUpdate applies every rule a stage edit must pass against the
// locked row. It refuses a semantic change the ladder cannot absorb, and a move
// on a gated ladder.
func refuseStageUpdate(ctx context.Context, tx pgx.Tx, id ids.StageID, pipelineID ids.PipelineID, current stageConfig, in UpdateStageInput) error {
	if err := refuseBillingStageRetype(ctx, tx, id, in.Semantic); err != nil {
		return err
	}
	if err := refuseAgentSemanticChange(ctx, current.semantic, in.Semantic); err != nil {
		return err
	}
	if err := refuseLastClosingStageRetype(ctx, tx, id, pipelineID, current.semantic, in.Semantic); err != nil {
		return err
	}
	if err := refuseTerminalWithCriteria(ctx, tx, id, current.semantic, in.Semantic); err != nil {
		return err
	}
	if err := refuseTerminalWithOpenDeals(ctx, tx, id, current.semantic, in.Semantic); err != nil {
		return err
	}
	if err := refuseFlipUnderDecidedDeals(ctx, tx, id, current.semantic, in.Semantic); err != nil {
		return err
	}
	if in.Position != nil && *in.Position != current.position {
		return refuseMovingAGatedLadder(ctx, tx, pipelineID)
	}
	return nil
}
