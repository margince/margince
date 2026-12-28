// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import "testing"

func TestPageInfoCarriesTheCursorAndTheTotal(t *testing.T) {
	t.Parallel()
	got := Page{NextCursor: "abc", HasMore: true, Total: new(0)}.PageInfo()
	if !got.HasMore || got.NextCursor == nil || *got.NextCursor != "abc" {
		t.Errorf("PageInfo = %+v, want has_more with its cursor", got)
	}
	if got.Total == nil || *got.Total != 0 {
		t.Errorf("total = %v, want a counted zero to be stated", got.Total)
	}
}

func TestPageInfoOmitsAnEmptyCursorAndAnUncountedTotal(t *testing.T) {
	t.Parallel()
	if got := (Page{}).PageInfo(); got.HasMore || got.NextCursor != nil || got.Total != nil {
		t.Errorf("PageInfo of an empty page = %+v, want no cursor and no total", got)
	}
}
