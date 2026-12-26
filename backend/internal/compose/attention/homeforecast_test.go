// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/winprobability"
)

func TestHomeKeepsForecastAndBasisTogetherAcrossPublication(t *testing.T) {
	t.Parallel()
	var row commonapi.HomeDealRow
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
	var row commonapi.HomeDealRow
	old := homereview.Result{WinProbability: map[string]int{row.Id.String(): 0}}
	priorities := PersonalPriorities(old, true)
	priorities.Describe(&row, time.Time{})
	if row.WinProbability == nil || *row.WinProbability != 0 || row.WinProbabilitySource != nil || row.WinChance != nil {
		t.Fatalf("invented basis or dropped 0%%: %+v", row)
	}
}

// readLive answers the live read from live and says which deals it was asked for.
func readLive(t *testing.T, p *HomePriorities, open []deals.HomeDeal, live map[ids.UUID]winprobability.Chance) []ids.UUID {
	t.Helper()
	var asked []ids.UUID
	err := p.ReadLiveChances(t.Context(), nil, time.Time{}, open,
		func(_ context.Context, _ pgx.Tx, _ time.Time, dealIDs []ids.UUID) (map[ids.UUID]winprobability.Chance, error) {
			asked = append(asked, dealIDs...)
			return live, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	return asked
}

func TestHomeShowsTheLiveChanceOnlyWhereTheReviewHoldsNone(t *testing.T) {
	t.Parallel()
	explained, bare, unreviewed, unread := ids.UUID{1}, ids.UUID{2}, ids.UUID{3}, ids.UUID{4}
	live := map[ids.UUID]winprobability.Chance{
		explained:  {Source: "stage", Percent: 90, Typed: 90, InUse: 90},
		bare:       {Source: "stage", Percent: 90, Typed: 90, InUse: 90},
		unreviewed: {Source: "human", Percent: 70, Typed: 20, InUse: 20},
	}
	priorities := PersonalPriorities(homereview.Result{
		WinChance:      map[string]winprobability.Chance{explained.String(): {Source: "stage", Percent: 25, Typed: 60, InUse: 50}},
		WinProbability: map[string]int{bare.String(): 0},
	}, true)
	open := []deals.HomeDeal{{ID: explained}, {ID: bare}, {ID: unreviewed}, {ID: unread}}
	if got := readLive(t, &priorities, open, live); !slices.Equal(got, []ids.UUID{unreviewed, unread}) {
		t.Fatalf("deals read live = %v, want only the two the review holds no chance for", got)
	}

	for _, tc := range []struct {
		name    string
		deal    ids.UUID
		percent *int
		source  string
	}{
		{"the reviewed chance stands", explained, new(25), "stage"},
		{"an older review's bare 0% stands without a source", bare, new(0), ""},
		{"a probability a colleague set keeps its label", unreviewed, new(70), "human"},
		{"a deal with neither shows no chance", unread, nil, ""},
	} {
		row := commonapi.HomeDealRow{Id: openapi_types.UUID(tc.deal)}
		priorities.Describe(&row, time.Time{})
		if (row.WinProbability == nil) != (tc.percent == nil) || tc.percent != nil && *row.WinProbability != *tc.percent {
			t.Errorf("%s: win_probability = %v", tc.name, row.WinProbability)
		}
		if (row.WinProbabilitySource == nil) != (tc.source == "") || tc.source != "" && string(*row.WinProbabilitySource) != tc.source {
			t.Errorf("%s: source = %v, want %q", tc.name, row.WinProbabilitySource, tc.source)
		}
		if (row.WinChance == nil) != (tc.source == "") {
			t.Errorf("%s: win_chance = %+v", tc.name, row.WinChance)
		}
	}
}

func TestHomeWithoutAReviewReadsEveryDealsChanceLive(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{1}
	priorities := PersonalPriorities(homereview.Result{}, false)
	live := map[ids.UUID]winprobability.Chance{deal: {Source: "stage", Percent: 0, Typed: 0}}
	if got := readLive(t, &priorities, []deals.HomeDeal{{ID: deal}}, live); !slices.Equal(got, []ids.UUID{deal}) {
		t.Fatalf("deals read live = %v, want the one listed deal", got)
	}
	row := commonapi.HomeDealRow{Id: openapi_types.UUID(deal)}
	priorities.Describe(&row, time.Time{})
	if row.WinProbability == nil || *row.WinProbability != 0 || row.WinChance == nil {
		t.Fatalf("a live 0%% was dropped: %+v", row)
	}
}

func TestHomeSkipsTheLiveChanceReadWhenTheReviewCoversEveryDeal(t *testing.T) {
	t.Parallel()
	deal := ids.UUID{1}
	priorities := PersonalPriorities(homereview.Result{WinChance: map[string]winprobability.Chance{deal.String(): {Source: "stage", Percent: 25}}}, true)
	if got := readLive(t, &priorities, []deals.HomeDeal{{ID: deal}}, nil); len(got) != 0 {
		t.Fatalf("deals read live = %v, want no read", got)
	}
}
