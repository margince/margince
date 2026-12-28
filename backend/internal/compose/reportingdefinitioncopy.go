// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"github.com/margince/margince/backend/internal/compose/metriccopy"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

// The words reporting says live in metriccopy; these names keep the
// compose package's spelling.
var (
	reportingMetricNames         = metriccopy.Names
	reportingDefinitionWords     = metriccopy.Definitions
	reportingAttributionWords    = metriccopy.Attribution
	reportingIncompleteWords     = metriccopy.Incomplete
	reportingLabelWords          = metriccopy.Labels
	reportingBreakdownLabels     = metriccopy.BreakdownLabels
	reportingLeadStatusLabels    = metriccopy.LeadStatusLabels
	reportingCoverageWords       = metriccopy.Coverage
	reportingForecastWords       = metriccopy.ForecastWords
	reportingForecastCaveats     = metriccopy.ForecastCaveats
	cohortWords                  = metriccopy.CohortWords
	reportingComponentKindLabels = metriccopy.ComponentKindLabels

	reportingWords                  = metriccopy.FigureWords
	entryCohortWords                = metriccopy.EntryCohortWords
	reportingInitiativeOriginLabels = metriccopy.InitiativeOriginLabels
	overviewReview                  = metriccopy.Overview.Review
	forecastRemedyWords             = metriccopy.ForecastRemedies
	assessmentForecastLabels        = metriccopy.AssessmentLabels
	assessmentBasisWords            = metriccopy.AssessmentBasis
	assessmentTargetStatusWords     = metriccopy.AssessmentTargetStatus
	assessmentWorkWords             = metriccopy.AssessmentWork
)

// reportingMetricName names a metric in the language of names. An edition keeps no
// name, so a metric retired since it was captured says so.
func reportingMetricName(names langcopy.Spoken, metric commonapi.ReportingMetricID) string {
	name, ok := reportingMetricNames[metric]
	if !ok {
		name = reportingLabelWords.MetricRetired
	}
	return names.Say(name)
}
