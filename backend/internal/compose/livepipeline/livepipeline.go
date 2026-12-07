// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package livepipeline answers whether an installation has one live pipeline,
// so a reporting reading need not ask its reader to choose between one.
package livepipeline

import (
	"context"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// liveQuery reads two live pipelines at most: two already means several. An
// archived pipeline is no choice a reader could make, so it is not counted.
const liveQuery = "SELECT id FROM pipeline WHERE archived_at IS NULL ORDER BY id LIMIT 2"

// Mark names the installation's only live pipeline on frame. It leaves it
// unnamed when there are several, when an archived pipeline still holds deals,
// or when the reader may not read pipelines or deals.
func Mark(ctx context.Context, tx pgx.Tx, frame *crmcontracts.ReportingContext) error {
	if !auth.Allows(ctx, "pipeline", principal.ActionRead) {
		return nil
	}
	rows, err := tx.Query(ctx, liveQuery)
	if err != nil {
		return err
	}
	live, err := pgx.CollectRows(rows, pgx.RowTo[openapi_types.UUID])
	if err != nil {
		return err
	}
	if len(live) != 1 {
		return nil
	}
	stranded, err := holdsStrandedDeals(ctx, tx)
	if err != nil {
		return err
	}
	if !stranded {
		frame.OnlyLivePipeline = &live[0]
	}
	return nil
}

// Names answers whether pipeline is the installation's only live pipeline, by
// the rule Mark sets on a report's frame.
func Names(ctx context.Context, tx pgx.Tx, pipeline *openapi_types.UUID) (bool, error) {
	frame := crmcontracts.ReportingContext{PipelineId: pipeline}
	err := Mark(ctx, tx, &frame)
	return reporting.NamesOnlyLivePipeline(frame), err
}

// holdsStrandedDeals asks whether an archived pipeline still holds deals.
// Those deals count in every-pipeline actuals, goals and forecasts, so the live
// pipeline is then not the same records as all pipelines. A reader who may not
// read deals cannot be told, and is answered as if some were there.
func holdsStrandedDeals(ctx context.Context, tx pgx.Tx) (bool, error) {
	if !auth.ReadGranted(ctx, "deal") {
		return true, nil
	}
	var stranded bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM deal d JOIN pipeline p ON p.id=d.pipeline_id WHERE p.archived_at IS NOT NULL AND d.archived_at IS NULL)").Scan(&stranded)
	return stranded, err
}

// Stages is the pipeline whose stages a stage chart compares: the chosen one,
// or the only live one when the selection asks for every pipeline. Nil means
// the reader must choose.
func Stages(frame crmcontracts.ReportingContext) *openapi_types.UUID {
	if frame.PipelineId != nil {
		return frame.PipelineId
	}
	return frame.OnlyLivePipeline
}
