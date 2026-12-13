// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The signals a Home deal row carries beside its state. They are the softer
// readiness signals, the "unchanged since the last brief" mark and the advice's
// name with the reader's "Not right". The buyer's time zone is here too.

import (
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/cldrzone"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
)

// homeSoftWeight sums the weight of the softer readiness signals a standing
// holds, one per message.
func homeSoftWeight(read dealstatus.StoredRead) float64 {
	weight := 0.0
	for _, piece := range read.Readiness {
		if buyerreadiness.Soft(piece.Kind) {
			weight += buyerreadiness.SoftSignalWeight
		}
	}
	return weight
}

// homeSoftSignal is the newest softer signal of a standing, named with its
// message. A Suggested row already says the buyer shows readiness.
func homeSoftSignal(shown dealstatus.Shown, read dealstatus.StoredRead) *crmcontracts.HomeDealSoftSignal {
	if shown.State == dealstatus.StateSuggested {
		return nil
	}
	for _, piece := range read.Readiness {
		if buyerreadiness.Soft(piece.Kind) {
			return &crmcontracts.HomeDealSoftSignal{
				Kind: crmcontracts.HomeDealSoftSignalKind(piece.Kind),
				Ref:  crmcontracts.AttentionSubject{Type: crmcontracts.AttentionSubjectTypeActivity, Id: openapi_types.UUID(piece.ActivityID)},
			}
		}
	}
	return nil
}

// homeUnchanged says the advice rests on a passage that was already there at
// the brief before the newest one. A row that is new since the brief is not.
func homeUnchanged(f homeFacts, shown dealstatus.Shown, isNew bool) bool {
	if isNew || f.priorBrief == nil || shown.EventAt == nil {
		return false
	}
	switch shown.State {
	case dealstatus.StateActNow, dealstatus.StateSuggested, dealstatus.StateReview:
		return !shown.EventAt.After(*f.priorBrief)
	}
	return false
}

// homeAdvice puts the advice's name on the row of the deal's owner, and the
// reader's "Not right" while it holds. A deal that is held back has no action.
func homeAdvice(f homeFacts, d deals.HomeDeal, row *crmcontracts.HomeDealRow, owner bool) {
	raw, read, _ := homeStanding(f, d.ID)
	rec := homeRecommendation(raw, read)
	if owner && rec != "" {
		row.RecommendationId = &rec
	}
	if mark, held := homeNotRight(f, d.ID, raw, read); held {
		row.NotRight = &crmcontracts.HomeDealNotRight{
			Reason: crmcontracts.HomeDealNotRightReason(mark.Reason), RecommendationId: mark.Fingerprint,
		}
	}
}

// homeContactZone is the contact's time zone, or nil when the record names no
// country whose zones share one offset all year. Germany gives Berlin and the
// United States gives none. A free-text country is not read as a code.
func homeContactZone(country string) *string {
	if len(country) != 2 {
		return nil
	}
	zone, single, err := cldrzone.CountryClockZone(country, time.Now())
	if err != nil || !single {
		return nil
	}
	name := zone.String()
	return &name
}
