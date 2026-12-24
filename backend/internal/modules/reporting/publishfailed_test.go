// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAnEditionWithAFailedMetricIsNotPublished(t *testing.T) {
	evaluation := commonapi.ReportingEvaluation{Metrics: []commonapi.ReportingMetric{
		{Id: "bookings_won", Coverage: commonapi.ReportingCoverage{Status: commonapi.ReportingStatusOk}},
		{Id: "stage_age", Coverage: commonapi.ReportingCoverage{Status: commonapi.ReportingStatusFailed}},
	}}
	if err := requireEveryMetricCalculated(evaluation); err == nil {
		t.Fatal("an edition with a failed metric would be published")
	}
	evaluation.Metrics[1].Coverage.Status = commonapi.ReportingStatusUnavailable
	if err := requireEveryMetricCalculated(evaluation); err != nil {
		t.Fatalf("an unavailable metric blocked publication: %v", err)
	}
}

func TestAFailedOwnerChartGetsNoZeroRowsPerMember(t *testing.T) {
	chart := commonapi.ReportingChart{
		Kind:     "owner_attainment",
		Coverage: commonapi.ReportingCoverage{Status: commonapi.ReportingStatusFailed},
		Points:   []commonapi.ReportingPoint{},
	}
	frame := commonapi.ReportingContext{MemberIds: []openapi_types.UUID{openapi_types.UUID(ids.NewV7())}}
	points, takesTargets, err := ownerTargetPoints(context.Background(), nil, frame, &chart)
	if err != nil {
		t.Fatal(err)
	}
	if takesTargets || len(points) != 0 {
		t.Errorf("a failed calculation takes targets for %v", points)
	}
	if len(chart.Points) != 0 {
		t.Errorf("points = %+v, want none for a failed calculation", chart.Points)
	}
}
