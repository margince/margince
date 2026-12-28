// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"slices"
	"testing"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestBatchNamesUseOnlyVisibleDuplicateFaces(t *testing.T) {
	left, right := ids.NewV7(), ids.NewV7()
	service := new(Service)
	pair := DuplicatePair{EntityType: "company", LeftID: left, RightID: right}
	faces := pairFaces{"company": {left: {Label: "North"}, right: {Label: "North Ltd"}}}
	group := ContactCase{Face: briefapi.AttentionContactCase{Members: []briefapi.AttentionPairSide{{Label: "Anna"}, {Label: "Ann"}, {Label: "A."}, {Label: "Ana"}}}}
	items := []briefapi.AttentionItem{
		service.duplicateItem(pair, nil, nil, nil, nil),
		service.duplicateItem(pair, faces, nil, nil, nil),
		caseItem(group, nil),
		{Title: new("Third")},
		{Title: new("Fourth")},
	}
	var rows []ranked
	for _, item := range items {
		rows = append(rows, ranked{item: base(item, 1, "", "")})
	}
	if got := batchSampleTitles(rows); !slices.Equal(got, []string{"North / North Ltd", "Anna / Ann / A. …", "Third"}) {
		t.Fatalf("visible examples: %q", got)
	}
}
