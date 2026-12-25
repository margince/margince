// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package timeorder

import (
	"testing"
	"time"
)

func TestMissingDatesStayLastInBothDirections(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	later := first.Add(time.Minute)
	same := first.In(time.FixedZone("west", -7*3600))
	for _, pair := range []struct {
		a, b            *time.Time
		soonest, newest int
	}{
		{&first, &later, -1, 1},
		{&later, &first, 1, -1},
		{&first, &same, 0, 0},
		{nil, &first, 1, 1},
		{&first, nil, -1, -1},
		{nil, nil, 0, 0},
	} {
		if got := SoonestFirst(pair.a, pair.b); got != pair.soonest {
			t.Errorf("soonest first for %v and %v got %d, want %d", pair.a, pair.b, got, pair.soonest)
		}
		if got := NewestFirst(pair.a, pair.b); got != pair.newest {
			t.Errorf("newest first for %v and %v got %d, want %d", pair.a, pair.b, got, pair.newest)
		}
	}
}
