// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"encoding/json"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/winprobability"
)

func TestHomeKeepsForecastAndBasisTogetherAcrossPublication(t *testing.T) {
	t.Parallel()
	var row crmcontracts.HomeDealRow
	id := row.Id.String()
	forecast := winprobability.Chance{Source: "stage", Percent: 25, Typed: 60, InUse: 50, EvidenceN: new(40), WonShare: 45, SelfCorrecting: true, Effect: new(0.333), EffectSignal: "quiet", EffectDays: new(12)}
	review := homereview.Result{WinChance: map[string]winprobability.Chance{id: forecast}}
	body, err := json.Marshal(review)
	if err != nil {
		t.Fatal(err)
	}
	var stored homereview.Result
	if err := json.Unmarshal(body, &stored); err != nil {
		t.Fatal(err)
	}
	priorities := PersonalPriorities(stored, true)
	priorities.Describe(&row, time.Time{})
	if row.WinProbability == nil || *row.WinProbability != forecast.Percent || row.WinProbabilitySource == nil || string(*row.WinProbabilitySource) != forecast.Source {
		t.Fatalf("forecast lost its value or source: %+v", row)
	}
	details := row.WinChance
	if details == nil || details.Typed != forecast.Typed || details.InUse != forecast.InUse || details.EffectSignal == nil || string(*details.EffectSignal) != forecast.EffectSignal || details.EvidenceN == nil || *details.EvidenceN != 40 {
		t.Fatalf("forecast missing basis: %+v", details)
	}
}

func TestHomeKeepsZeroWithoutGuessingItsSource(t *testing.T) {
	t.Parallel()
	var row crmcontracts.HomeDealRow
	old := homereview.Result{WinProbability: map[string]int{row.Id.String(): 0}}
	priorities := PersonalPriorities(old, true)
	priorities.Describe(&row, time.Time{})
	if row.WinProbability == nil || *row.WinProbability != 0 || row.WinProbabilitySource != nil || row.WinChance != nil {
		t.Fatalf("invented basis or dropped 0%%: %+v", row)
	}
}
