// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"github.com/margince/margince/backend/internal/compose/metriccopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

// cohortOutcomeWords name what became of a cohort member, as a stage or lead
// cohort point lists it.
var cohortOutcomeWords = map[string]langcopy.Phrase{
	cohortAdvanced:       metriccopy.CohortOutcomes.Advanced,
	cohortWon:            metriccopy.CohortOutcomes.Won,
	cohortLost:           metriccopy.CohortOutcomes.Lost,
	cohortRegressed:      metriccopy.CohortOutcomes.Regressed,
	cohortLeftPipeline:   metriccopy.CohortOutcomes.LeftPipeline,
	cohortUnresolved:     metriccopy.CohortOutcomes.Unresolved,
	cohortHistoryPartial: metriccopy.CohortOutcomes.HistoryPartial,
	cohortAccepted:       metriccopy.CohortOutcomes.Accepted,
	cohortQualified:      metriccopy.CohortOutcomes.Qualified,
	cohortDisqualified:   metriccopy.CohortOutcomes.Disqualified,
}

// cohortEntryWords name how a deal entered the stage it is followed from.
var cohortEntryWords = map[string]langcopy.Phrase{
	cohortEntryFirst:    metriccopy.CohortEntries.First,
	cohortEntryRepeat:   metriccopy.CohortEntries.Repeat,
	cohortEntryReopened: metriccopy.CohortEntries.Reopened,
}
