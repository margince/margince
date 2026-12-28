// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package ai

// Every reader that prices a call prices it at the model that answered. A served
// model the sheet does not price falls back to the binding's rate.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	boundGemini    = "gemini-3.5-flash"
	answeredGemini = "gemini-3.6-flash"
)

// answeredCase is one call recorded under the bound model, and the rate its
// cost must come from.
type answeredCase struct {
	name                       string
	provider                   string
	servedModel, servedSource  string
	wantInputRate, wantOutRate int64
	// switches is whether the provider answered as another model than the bound one.
	switches bool
}

var answeredCases = []answeredCase{
	{"the provider named a priced model", providerGemini, answeredGemini, servedIdentitySourceResponse, 750_000, 3_750_000, true},
	{"the provider named a model the sheet does not price", providerGemini, answeredGemini + "-001", servedIdentitySourceResponse, 1_500_000, 9_000_000, true},
	{"the wire only echoed the request", providerGemini, answeredGemini, servedIdentitySourceEcho, 1_500_000, 9_000_000, false},
	{"nobody said which model answered", providerGemini, "", servedIdentitySourceConfigured, 1_500_000, 9_000_000, false},
	{"Vertex named a model only Gemini prices", providerGeminiVertex, answeredGemini, servedIdentitySourceResponse, 750_000, 3_750_000, true},
	{"the provider named a dated version of the binding", providerGemini, boundGemini + "-20260917", servedIdentitySourceResponse, 1_500_000, 9_000_000, false},
}

type answeredFixture struct {
	ws  ids.UUID
	db  *database.DB
	ctx context.Context
	// tasks and correlations are answeredCases' own, index for index.
	tasks        []Task
	correlations []ids.UUID
}

// seedAnsweredCalls prices the bound and the answered model differently and
// records one call per case through the meter, each under its own task.
func seedAnsweredCalls(t *testing.T) answeredFixture {
	t.Helper()
	env := setupRateStore(t)
	ctx := context.Background()
	ws, ctx := env.seedWorkspace(ctx, t)
	db := env.dbFor(ws)
	yesterday := time.Now().AddDate(0, 0, -1)
	env.insertRate(ctx, t, ModelRate{Provider: providerGemini, ModelID: boundGemini, InputPerMTokMicroUSD: 1_500_000, OutputPerMTokMicroUSD: 9_000_000, EffectiveDate: yesterday})
	env.insertRate(ctx, t, ModelRate{Provider: providerGemini, ModelID: answeredGemini, InputPerMTokMicroUSD: 750_000, OutputPerMTokMicroUSD: 3_750_000, EffectiveDate: yesterday})
	f := answeredFixture{ws: ws, db: db, ctx: ctx}
	for _, c := range answeredCases {
		task, correlation := Task("answered_"+ids.NewV7().String()[24:]), ids.NewV7()
		f.tasks, f.correlations = append(f.tasks, task), append(f.correlations, correlation)
		if err := NewCallMeter(db).Record(ctx, []Call{{
			LogicalCallID: ids.NewV7(), Attempt: 1, IsTerminal: true, Kind: callKindCompletion, CorrelationID: &correlation,
			Task: task, Tier: TierPremium, Provider: c.provider, ModelID: boundGemini,
			TokensIn: 1000, TokensOut: 200, ServedModel: c.servedModel, ServedIdentitySource: c.servedSource,
		}}); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
	// The test provider is bound with no model id and names itself as the model.
	if err := NewCallMeter(db).Record(ctx, []Call{{
		LogicalCallID: ids.NewV7(), Attempt: 1, IsTerminal: true, Kind: callKindCompletion, Task: TaskSummarize,
		Tier: TierCheapCloud, Provider: "fake",
		TokensIn: 10, TokensOut: 2, ServedModel: "fake", ServedIdentitySource: servedIdentitySourceResponse,
	}}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (c answeredCase) wantCost() int64 {
	return PriceCall(Usage{TokensIn: 1000, TokensOut: 200}, ModelRate{InputPerMTokMicroUSD: c.wantInputRate, OutputPerMTokMicroUSD: c.wantOutRate})
}

func TestTheCostReportPricesACallAtTheModelThatAnswered(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	report, err := NewRateStore(f.db).CostReport(f.ctx, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	byTask := map[Task]DayCost{}
	for _, line := range report {
		byTask[line.Task] = line
	}
	for i, c := range answeredCases {
		if got := byTask[f.tasks[i]]; got.CostMicroUSD != c.wantCost() || got.UnpricedCalls != 0 {
			t.Errorf("%s: cost line = %+v, want %d µUSD with nothing unpriced", c.name, got, c.wantCost())
		}
	}
}

func TestCallStatsPriceACallAtTheModelThatAnswered(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	rows, err := NewCallReadStore(f.db).CallStats(diagnosticsReader(f.ws), CallStatsQuery{Window: 24 * time.Hour, GroupBy: GroupByTask})
	if err != nil {
		t.Fatal(err)
	}
	byTask := map[string]CallStatsRow{}
	for _, row := range rows {
		byTask[row.Key] = row
	}
	for i, c := range answeredCases {
		if got := byTask[string(f.tasks[i])]; got.CostMicroUSD != c.wantCost() || got.Unpriced != 0 {
			t.Errorf("%s: figures = %+v, want %d µUSD with nothing unpriced", c.name, got, c.wantCost())
		}
	}
}

func TestARunSummaryPricesACallAtTheModelThatAnswered(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	reader := principal.WithActor(f.ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + ids.NewV7().String(), UserID: ids.NewV7(),
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"}, RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{"company": {Read: true}},
		},
	})
	for i, c := range answeredCases {
		summary, err := NewRunTransparency(f.db).Get(reader, f.correlations[i])
		if err != nil {
			t.Fatal(err)
		}
		if summary.EstimatedCostMicroUSD != c.wantCost() || summary.UnpricedCalls != 0 {
			t.Errorf("%s: run summary = %+v, want %d µUSD with nothing unpriced", c.name, summary, c.wantCost())
		}
	}
}

func TestCallStatsGroupByTheModelThatAnsweredAndCountTheSwitch(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	reader := NewCallReadStore(f.db)
	rows, err := reader.CallStats(diagnosticsReader(f.ws), CallStatsQuery{Window: 24 * time.Hour, GroupBy: GroupByServedModel, Filter: CallStatsFilter{Tier: string(TierPremium)}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]int64{}
	for _, row := range rows {
		got[row.Key] = [2]int64{row.Calls, row.Switched}
	}
	want := map[string][2]int64{answeredGemini: {2, 2}, answeredGemini + "-001": {1, 1}, boundGemini: {2, 0}, boundGemini + "-20260917": {1, 0}}
	if len(got) != len(want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	for key, figures := range want {
		if got[key] != figures {
			t.Errorf("%s: (calls, switched) = %v, want %v", key, got[key], figures)
		}
	}

	tiers, err := reader.CallStats(diagnosticsReader(f.ws), CallStatsQuery{Window: 24 * time.Hour, GroupBy: GroupByTier})
	if err != nil {
		t.Fatal(err)
	}
	byTier := map[string]CallStatsRow{}
	for _, row := range tiers {
		byTier[row.Key] = row
	}
	if premium := byTier[string(TierPremium)]; premium.Switched != 3 || premium.SwitchedTo != answeredGemini {
		t.Errorf("premium figures = %+v, want 3 of 6 calls switched, most to %s", premium, answeredGemini)
	}
	if fake := byTier[string(TierCheapCloud)]; fake.Calls != 1 || fake.Switched != 0 {
		t.Errorf("test provider figures = %+v, want its call counted and not switched", fake)
	}
}

func TestATaskStepNamesTheModelTheProviderSwitchedTo(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	reader := NewCallReadStore(f.db)
	for i, c := range answeredCases {
		flow, err := reader.TaskFlow(diagnosticsReader(f.ws), f.tasks[i], TaskLadder(f.tasks[i]), 24*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		wantSwitched, wantTo := int64(0), ""
		if c.switches {
			wantSwitched, wantTo = 1, c.servedModel
		}
		if len(flow.Steps) != 1 || flow.Steps[0].Switched != wantSwitched || flow.Steps[0].SwitchedTo != wantTo {
			t.Errorf("%s: steps = %+v, want one step switched %d to %q", c.name, flow.Steps, wantSwitched, wantTo)
		}
	}
}

func TestTheCallListNarrowsToTheModelThatAnswered(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	page, err := NewCallReadStore(f.db).ListCalls(diagnosticsReader(f.ws), nil, nil, CallListFilter{ServedModel: answeredGemini})
	if err != nil {
		t.Fatal(err)
	}
	// The echoed call reflected the same id but did not answer as it.
	if len(page.Items) != 2 || page.Items[0].Task == string(f.tasks[2]) || page.Items[1].Task == string(f.tasks[2]) {
		t.Fatalf("listed %+v, want only the call the provider answered as %s", page.Items, answeredGemini)
	}
}

func TestAPriceSyncReadsOnlyTheModelsAProviderSwitchedTo(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	got, err := NewRateStore(f.db).switchedServedModels(f.ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{answeredGemini, answeredGemini + "-001"}
	if len(got) != 2 || !slices.Equal(got[providerGemini], want) || !slices.Equal(got[providerGeminiVertex], want[:1]) {
		t.Errorf("switched models = %v, want gemini: %v, vertex: %v and no echoed or assumed model", got, want, want[:1])
	}
}

func TestAFailedAttemptIsNotCountedAsASwitch(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	if err := NewCallMeter(f.db).Record(f.ctx, []Call{{
		LogicalCallID: ids.NewV7(), Attempt: 1, IsTerminal: true, Kind: callKindCompletion, Task: f.tasks[0],
		Tier: TierLocalSmall, Provider: providerGemini, ModelID: boundGemini,
		ErrorSentinel: "schema_invalid", ServedModel: answeredGemini, ServedIdentitySource: servedIdentitySourceResponse,
	}}); err != nil {
		t.Fatal(err)
	}
	rows, err := NewCallReadStore(f.db).CallStats(diagnosticsReader(f.ws), CallStatsQuery{Window: 24 * time.Hour, GroupBy: GroupByTier, Filter: CallStatsFilter{Tier: string(TierLocalSmall)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Failed != 1 || rows[0].Switched != 0 {
		t.Errorf("figures = %+v, want one failed attempt and no switch", rows)
	}
}

func TestServedTaskTotalsSplitASliceByTheModelThatAnswered(t *testing.T) {
	t.Parallel()
	f := seedAnsweredCalls(t)
	totals, err := NewCallReadStore(f.db).ServedTaskTotals(f.ctx, f.tasks, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	byTask := map[Task]string{}
	for _, slice := range totals {
		byTask[slice.Task] = slice.AnsweredModel
	}
	for i, c := range answeredCases {
		want := boundGemini
		if c.servedSource == servedIdentitySourceResponse {
			want = c.servedModel
		}
		if got := byTask[f.tasks[i]]; got != want {
			t.Errorf("%s: answered model = %q, want %q", c.name, got, want)
		}
	}
}

func TestTheSwitchQueryAgreesWithSameServedModel(t *testing.T) {
	t.Parallel()
	env := setupRateStore(t)
	ws, ctx := env.seedWorkspace(context.Background(), t)
	err := env.dbFor(ws).Tx(ctx, func(tx pgx.Tx) error {
		for _, c := range servedModelCases {
			var switched bool
			if err := tx.QueryRow(ctx, `SELECT `+switchedModelSQL("ac")+`
				  FROM (VALUES ($1::text, $2::text, $3::text)) AS ac(served_identity_source, model_id, served_model)`,
				servedIdentitySourceResponse, c.bound, c.served).Scan(&switched); err != nil {
				return err
			}
			if switched == c.same {
				t.Errorf("%s: switchedModelSQL(%q, %q) = %v, want %v", c.name, c.bound, c.served, switched, !c.same)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
