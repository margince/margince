// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

const (
	seededLostNameParam   = "name"
	seededLostOldParam    = "old"
	seededLostMarkerParam = "seeded"
)

func formerSeededLostTranslations() map[string]string {
	return map[string]string{"de": "Verloren", "vi": "Thất bại"}
}

func renameSeededLostStages(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return datatask.BatchOut{}, err
	}
	if err := auth.Require(ctx, "pipeline", principal.ActionUpdate); err != nil {
		return datatask.BatchOut{}, err
	}
	after, err := datatask.UUIDCursor(in.Cursor)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	old := formerSeededLostTranslations()
	rows, err := tx.Query(ctx, `SELECT s.id, s.pipeline_id, s.version `+oldSeededLostStageSQL+
		` AND s.id > @after ORDER BY s.id LIMIT @limit FOR UPDATE OF s`,
		pgx.NamedArgs{seededLostNameParam: defaultLostStageName, seededLostOldParam: old, seededStageAfterParam: after, seededStageLimitParam: in.Limit, seededLostMarkerParam: seededTranslationsMark})
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("deals: reading seeded lost stages: %w", err)
	}
	stages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (untranslatedStage, error) {
		stage := untranslatedStage{name: defaultLostStageName, translations: old}
		err := row.Scan(&stage.id, &stage.pipeline, &stage.version)
		return stage, err
	})
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("deals: scanning seeded lost stages: %w", err)
	}
	scanned := make([]ids.UUID, 0, len(stages))
	changed := 0
	for _, stage := range stages {
		scanned = append(scanned, stage.id)
		seeded, err := translationsWrittenBySeed(ctx, tx, ids.From[ids.StageKind](stage.id))
		if err != nil {
			return datatask.BatchOut{}, err
		}
		if seeded {
			if err := translateSeededStage(ctx, tx, stage); err != nil {
				return datatask.BatchOut{}, err
			}
			changed++
		}
	}
	return datatask.AdvanceUUID(in, scanned, changed)
}

// SeededLostStageTranslationDataTask corrects the former product-owned Vietnamese closing label.
func SeededLostStageTranslationDataTask() datatask.Task {
	return datatask.Task{
		ID: "core/1795916191_seeded_lost_stage_vi", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1795916191_seeded_lost_stage_vi"),
		Requires: []string{"core/1794481502"},
		Steps: []datatask.Step{{
			Name: "translate_seeded_lost_stage", Limit: 200, MinLimit: 10,
			Audit: datatask.AuditPolicy{PerRecord: true},
			Estimate: func(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
				if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
					return 0, false, err
				}
				var count int64
				err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 `+oldSeededLostStageSQL+` LIMIT @limit) AS page`,
					pgx.NamedArgs{seededLostNameParam: defaultLostStageName, seededLostOldParam: formerSeededLostTranslations(), seededStageLimitParam: maximum + 1, seededLostMarkerParam: seededTranslationsMark}).Scan(&count)
				return min(count, maximum), count > maximum, err
			},
			Batch: renameSeededLostStages,
		}},
	}
}
