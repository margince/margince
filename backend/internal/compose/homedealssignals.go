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

// homeUnchanged says the last morning email the relay accepted carried this
// very decision for the deal. A deal that email did not name has no record and
// is not unchanged. A row that is new since the brief is not either.
func homeUnchanged(f homeFacts, row crmcontracts.HomeDealRow) bool {
	if row.NewSinceBrief || f.sent == nil || !dealstatus.GivesAdvice(row.State) {
		return false
	}
	recorded, named := f.sent.Decisions[row.Id.String()]
	return named && recorded == dealstatus.AdviceDecision(row)
}

// homeContactZone is the contact's time zone, or nil when the record names no
// country whose zones share one offset all year. Germany gives Berlin and the
// United States gives none. A free-text country is not read as a code.
func homeContactZone(country string, now time.Time) *string {
	if len(country) != 2 {
		return nil
	}
	zone, single, err := cldrzone.CountryClockZone(country, now)
	if err != nil || !single {
		return nil
	}
	name := zone.String()
	return &name
}
