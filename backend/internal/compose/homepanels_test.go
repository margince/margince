// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestDealPanelKeepsTheTaskWhenQuoteEvidenceDisappears(t *testing.T) {
	t.Parallel()
	reader, other, deal, task, offer := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	instructions := "Send the annual quote for 25 seats ahead of the meeting"
	due := time.Date(2027, 1, 12, 9, 30, 0, 0, time.UTC)
	row := commonapi.HomeDealRow{
		Id: openapi_types.UUID(deal), Amount: &commonapi.Money{Currency: new("EUR"), AmountMinor: new(int64(123))}, Rank: 3,
		Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindOpenTask, TaskId: new(openapi_types.UUID(task))},
		Due:    &commonapi.HomeDealDue{At: due, Owner: commonapi.HomeDealDueOwnerSeller, HasTime: true},
		Source: commonapi.HomeDealSource{Ref: &commonapi.AttentionSubject{Type: "activity", Id: openapi_types.UUID(task)}, TaskInstructions: &instructions},
	}
	quote := deals.HomeQuote{ID: offer, Deal: deal, Version: 4, Minor: 950000, Currency: "EUR", Status: "draft"}
	owners := map[ids.UUID]ids.UUID{task: reader}
	got := dealPanelItem(reader, owners, row, &quote)
	if got.Action != instructions || got.Task != task || got.Quote == nil || got.Quote.Minor != 950000 || got.Due == nil || got.Due.At != due || got.Row.Rank != 3 {
		t.Fatalf("verified: %+v", got)
	}
	without := dealPanelItem(reader, owners, row, nil)
	if without.Quote != nil || without.Action != instructions || without.Task != task {
		t.Fatalf("missing quote: %+v", without)
	}
	owners[task] = other
	row.Source.TaskAssigneeId = new(openapi_types.UUID(other))
	colleague := dealPanelItem(reader, owners, row, &quote)
	if colleague.Row.Due != nil || colleague.Due != nil || colleague.Action != "" || colleague.Owner != other {
		t.Fatalf("colleague: %+v", colleague)
	}
}

func TestDealDisplayKeepsTheOriginalRanking(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -15)
	rows := []commonapi.HomeDealRow{
		{Rank: 1, Name: "West", CountsForToday: true},
		{Rank: 2, Name: "Atlas", CountsForToday: true, Source: commonapi.HomeDealSource{At: &old}},
		{Rank: 3, Name: "Birch"},
		{Rank: 4, Name: "North", CountsForToday: true},
	}
	p := HomePreferences{Fields: map[string]HomeValue{}}
	for _, field := range dealFields() {
		if !validHomeField(field) {
			t.Fatalf("unsupported deal setting: %+v", field)
		}
		p.Fields[field.Owner+"."+string(field.Name)] = HomeValue{Effective: field.Default}
	}
	visible, err := displayDeals(rows, p, now)
	if err != nil || len(visible) != len(rows) || visible[0].Rank != 1 {
		t.Fatalf("default order: %+v %v", visible, err)
	}
	for key, value := range map[string]string{"limit": "1", "history": "14", "order": "name", "filter": "today"} {
		p.Fields["pipeline."+key] = HomeValue{Effective: value}
	}
	visible, err = displayDeals(rows, p, now)
	if err != nil || len(visible) != 1 || visible[0].Rank != 4 || rows[0].Name != "West" || rows[3].Name != "North" {
		t.Fatalf("display changed rank: %+v %v", visible, err)
	}
}
