// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/promptlang"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// readerChoosing is ctx with the signed-in reader's saved display language
// set, as sign-in puts it on the principal.
func readerChoosing(ctx context.Context, locale string) context.Context {
	actor, _ := principal.Actor(ctx)
	actor.Locale = locale
	return principal.WithActor(ctx, actor)
}

// languageLane records the prompt language rule of every request it answers.
func languageLane(cell string) (*assessmentLane, *[]string) {
	rules := []string{}
	lane := &assessmentLane{}
	lane.answer = func(req model.Request) string {
		for _, lang := range []string{"en", "de", "vi"} {
			if strings.Contains(req.System, promptlang.Rule(lang)) {
				rules = append(rules, lang)
				break
			}
		}
		return `{"sentences":[{"text":"Stands at {{` + cell + `}}.","kind":"observation","cells":["` + cell + `"]}],"next_decision":null,"confidence":"medium"}`
	}
	return lane, &rules
}

// A personal assessment is written, kept and served in the reader's chosen
// language, the one its cell labels use. A reader with no choice gets the
// installation language, and a reader switching language never reads another
// language's kept answer.
func TestTheSalesAssessmentIsWrittenInTheReadersLanguage(t *testing.T) {
	t.Parallel()
	e := setupForecast(t)
	start := clocktest.Now(t).UTC().Truncate(time.Second)
	seedInitiativeDeals(t, e, start)
	at := start.Add(time.Hour)
	service := newReportingService(e.Pool, func() time.Time { return at })
	selection := crmcontracts.ReportingSelection{Scope: crmcontracts.ReportingScope{Kind: "workspace"}, Period: "this_quarter", TargetBasis: "fiscal_quarter", CloseWindow: "all_open", Metrics: []crmcontracts.ReportingMetricID{reportingBookingsWon, reportingOpenPipeline}, Blocks: []crmcontracts.ReportingBlockKind{"metric_reading"}}
	lane, rules := languageLane("metric:open_pipeline")
	written := newSalesAssessments(service, newSalesDecisions(InstallationDB(e.Pool)), InstallationDB(e.Pool)).withLane(lane, func() string { return "language" })
	base := initiativeManager(e)

	var cellLabels []string
	for _, step := range []struct {
		locale string
		calls  int
		rule   string
	}{{"", 1, "en"}, {"de", 2, "de"}, {"vi", 3, "vi"}, {"", 3, ""}, {"de", 3, ""}, {"vi", 3, ""}} {
		out, err := written.Assess(readerChoosing(base, step.locale), selection, false)
		if err != nil || out.GeneratedBy != crmcontracts.WrittenByModel {
			t.Fatalf("locale %q: %+v, %v", step.locale, out, err)
		}
		if lane.calls != step.calls {
			t.Fatalf("locale %q: %d model calls, want %d (a kept answer is served only to the same language)", step.locale, lane.calls, step.calls)
		}
		if step.rule != "" && (*rules)[len(*rules)-1] != step.rule {
			t.Fatalf("locale %q: the model was told to write %q, want %q", step.locale, (*rules)[len(*rules)-1], step.rule)
		}
		cellLabels = append(cellLabels, out.Cells[0].Label)
	}
	if cellLabels[0] == cellLabels[1] || cellLabels[1] == cellLabels[2] || cellLabels[0] != cellLabels[3] || cellLabels[1] != cellLabels[4] {
		t.Fatalf("cell labels %v do not follow the reader's language", cellLabels)
	}
	if _, err := written.Assess(readerChoosing(base, "de"), selection, true); err != nil || lane.calls != 4 || (*rules)[3] != "de" {
		t.Fatalf("a refresh wrote %v after %d calls (err %v), want a new German call", *rules, lane.calls, err)
	}
}

// A reader with no saved language reads the installation's language, in the
// facts and in the prose alike.
func TestTheSalesAssessmentFallsBackToTheInstallationLanguage(t *testing.T) {
	t.Parallel()
	e := setupForecast(t)
	start := clocktest.Now(t).UTC().Truncate(time.Second)
	seedInitiativeDeals(t, e, start)
	service := newReportingService(e.Pool, func() time.Time { return start.Add(time.Hour) })
	selection := crmcontracts.ReportingSelection{Scope: crmcontracts.ReportingScope{Kind: "workspace"}, Period: "this_quarter", TargetBasis: "fiscal_quarter", CloseWindow: "all_open", Metrics: []crmcontracts.ReportingMetricID{reportingOpenPipeline}, Blocks: []crmcontracts.ReportingBlockKind{"metric_reading"}}
	lane, rules := languageLane("metric:open_pipeline")
	written := newSalesAssessments(service, newSalesDecisions(InstallationDB(e.Pool)), InstallationDB(e.Pool)).withLane(lane, func() string { return "base" })
	ctx := initiativeManager(e)
	integration.SetBaseLanguage(ctx, t, e.Pool, "de")
	out, err := written.Assess(ctx, selection, false)
	if err != nil || len(*rules) != 1 || (*rules)[0] != "de" {
		t.Fatalf("with a German installation the model was told %v (err %v), want German", *rules, err)
	}
	if label := out.Cells[len(out.Cells)-1].Label; label != "Offene Pipeline" {
		t.Fatalf("the cell is labelled %q, want the German label", label)
	}
}

// Without a model the answer is the deterministic floor, and its cells still
// read in the reader's language.
func TestTheSalesAssessmentFloorFollowsTheReadersLanguage(t *testing.T) {
	t.Parallel()
	e := setupForecast(t)
	start := clocktest.Now(t).UTC().Truncate(time.Second)
	seedInitiativeDeals(t, e, start)
	service := newReportingService(e.Pool, func() time.Time { return start.Add(time.Hour) })
	selection := crmcontracts.ReportingSelection{Scope: crmcontracts.ReportingScope{Kind: "workspace"}, Period: "this_quarter", TargetBasis: "fiscal_quarter", CloseWindow: "all_open", Metrics: []crmcontracts.ReportingMetricID{reportingOpenPipeline}, Blocks: []crmcontracts.ReportingBlockKind{"metric_reading"}}
	floor := newSalesAssessments(service, newSalesDecisions(InstallationDB(e.Pool)), InstallationDB(e.Pool))
	english, err := floor.Assess(readerChoosing(initiativeManager(e), "en"), selection, false)
	if err != nil {
		t.Fatal(err)
	}
	german, err := floor.Assess(readerChoosing(initiativeManager(e), "de"), selection, false)
	if err != nil {
		t.Fatal(err)
	}
	if english.GeneratedBy != crmcontracts.WrittenByDeterministic || german.GeneratedBy != crmcontracts.WrittenByDeterministic || english.Cells[0].Label == german.Cells[0].Label {
		t.Fatalf("floor labels %q and %q, want one per language", english.Cells[0].Label, german.Cells[0].Label)
	}
}
