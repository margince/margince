// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A count of qualified deals reads no amount or currency, so a mask on either
// leaves the deal counted. The qualified pipeline sums the money and drops it.
func TestADealMoneyMaskWithholdsTheQualifiedPipelineAndNotTheQualifiedCount(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	stages := apptest.DiscoverSeededPipeline(t, e)
	qualifyOnTheOpenStage(t, e, stages)
	createdID(t, e, "/v1/deals", AnyMap{
		"name": "Qualified on entry", "pipeline_id": stages.PipelineID, "stage_id": stages.Open,
		"source": "manual", "amount_minor": 70_000, "currency": "EUR",
	})

	narrowSignedInRole(t, e, "qualified_count_money_mask", `{}`)
	if count := reportingValue(t, e, "qualified_opportunities_created"); count != "1" {
		t.Fatalf("an unmasked seat counts %s qualified deals, want 1, so the masks below would prove nothing", count)
	}
	if sum := reportingValue(t, e, "qualified_pipeline_created"); sum != "70000" {
		t.Fatalf("an unmasked seat's qualified pipeline = %s, want 70000", sum)
	}
	for _, field := range []string{"currency", "amount_minor"} {
		t.Run(field, func(t *testing.T) {
			maskDealField(t, e, "qualified_count_money_mask", field, "always")
			if count := reportingValue(t, e, "qualified_opportunities_created"); count != "1" {
				t.Errorf("a seat with deal.%s masked counts %s qualified deals, want the 1 a count reads no money for", field, count)
			}
			if sum := reportingValue(t, e, "qualified_pipeline_created"); sum != "0" {
				t.Errorf("a seat with deal.%s masked reads the qualified pipeline as %s, want 0", field, sum)
			}
		})
	}
}

// qualifyOnTheOpenStage publishes a framework whose deals qualify on entering
// the seeded pipeline's open stage, so a deal created there counts at once.
func qualifyOnTheOpenStage(t *testing.T, e *apptest.AppEnv, stages apptest.SeededStages) {
	t.Helper()
	pipeline, err := ids.Parse(stages.PipelineID)
	if err != nil {
		t.Fatal(err)
	}
	open, err := ids.Parse(stages.Open)
	if err != nil {
		t.Fatal(err)
	}
	var framework crmcontracts.ReportingFramework
	mustCall(t, e, http.MethodGet, "/v1/analytics/framework", nil, http.StatusOK, &framework)
	input := crmcontracts.ReportingFrameworkInput{
		Template: "sales", Reason: "Qualify on the open stage", CaptureContexts: []crmcontracts.ReportingCaptureContext{},
		Qualification: []crmcontracts.ReportingQualification{
			{PipelineId: openapi_types.UUID(pipeline), StageIds: []openapi_types.UUID{openapi_types.UUID(open)}},
		},
	}
	if status := e.Call(t, http.MethodPut, "/v1/analytics/framework", input,
		map[string]string{"If-Match": strconv.FormatInt(framework.Version, 10)}, nil); status != http.StatusOK {
		t.Fatalf("publishing the qualification = %d", status)
	}
}

// reportingValue evaluates one metric for this month as the signed-in seat,
// and answers its value as text, or "none" when the reading carries none.
func reportingValue(t *testing.T, e *apptest.AppEnv, metric string) string {
	t.Helper()
	query := url.Values{"period": {"this_month"}, "target_basis": {"month"}, "close_window": {"all_open"}, "metrics": {metric}}
	var evaluation crmcontracts.ReportingEvaluation
	mustCall(t, e, http.MethodGet, "/v1/analytics/evaluate?"+query.Encode(), nil, http.StatusOK, &evaluation)
	if len(evaluation.Metrics) != 1 || evaluation.Metrics[0].Value == nil {
		return "none"
	}
	return strconv.FormatFloat(*evaluation.Metrics[0].Value, 'f', -1, 64)
}
