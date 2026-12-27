// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// A stage carries its name per UI language. A names-only save is audited, a
// rename leaves the names alone, and an unknown language is refused.
func TestAStageNamesItselfPerLanguage(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	ctx := e.as()
	pipeline, err := e.store.CreatePipeline(ctx, CreatePipelineInput{Name: "Sales " + ids.NewV7().String()})
	if err != nil {
		t.Fatal(err)
	}
	stage, err := e.store.CreateStage(ctx, CreateStageInput{
		PipelineID: ids.From[ids.PipelineKind](ids.UUID(pipeline.Id)), Name: "Closed Won", Position: 1,
		NameTranslations: map[string]string{"vi": "Đã thắng"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := labeltranslation.FromWire(stage.NameTranslations)["vi"]; got != "Đã thắng" {
		t.Fatalf("created vi name = %q, want Đã thắng", got)
	}
	id := ids.From[ids.StageKind](ids.UUID(stage.Id))

	named, err := e.store.UpdateStage(ctx, id, UpdateStageInput{NameTranslations: map[string]string{"de": "Gewonnen"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := labeltranslation.FromWire(named.NameTranslations); got["de"] != "Gewonnen" || got["vi"] != "" {
		t.Errorf("names after a replace = %v, want only de", got)
	}
	before, image := e.auditImages(t, "stage", id.UUID)
	if before[stageNameTranslationsField] == nil || image[stageNameTranslationsField] == nil {
		t.Errorf("the names-only save did not audit the names: before %v, after %v", before, image)
	}

	renamed := "Signed"
	after, err := e.store.UpdateStage(ctx, id, UpdateStageInput{Name: &renamed})
	if err != nil {
		t.Fatal(err)
	}
	if got := labeltranslation.FromWire(after.NameTranslations)["de"]; got != "Gewonnen" {
		t.Errorf("a rename changed the de name to %q", got)
	}

	var refused *labeltranslation.Error
	if _, err := e.store.UpdateStage(ctx, id, UpdateStageInput{NameTranslations: map[string]string{"fr": "Gagné"}}); !errors.As(err, &refused) {
		t.Errorf("a language the UI does not ship answered %v, want the translation refusal", err)
	}
}

func TestHomeUsesTheReadersStageLabel(t *testing.T) {
	t.Parallel()
	e := setupConfigEnv(t)
	stage := openStage(t, e, SemanticOpen)
	deal := seedDealInStage(t, e, stage)
	if _, err := e.store.UpdateStage(e.as(), stage, UpdateStageInput{NameTranslations: map[string]string{"de": "Angebot", "vi": "Báo giá"}}); err != nil {
		t.Fatal(err)
	}
	ctx := systemtext.WithLocale(e.asDealWriter(), "vi")
	var row *HomeDeal
	err := e.store.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		row, err = e.store.HomeDealTx(ctx, tx, e.admin, "EUR", deal.UUID)
		return err
	})
	if err != nil || row == nil || row.StageLabel != "Báo giá" {
		t.Fatalf("reader's stage: %+v, %v", row, err)
	}
}
