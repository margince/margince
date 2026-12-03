// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Write authority over either end decides a filed pair, and over neither it
// does not. A caller OfferMerge lets merge the pair may also dismiss it, so no
// card offers the bigger step and withholds "not duplicates".
func TestMayDecidePairNeedsEitherEnd(t *testing.T) {
	cases := []struct {
		writers PairWriters
		want    bool
	}{
		{PairWriters{}, false},
		{PairWriters{Left: true}, true},
		{PairWriters{Right: true}, true},
		{PairWriters{Left: true, Right: true}, true},
	}
	for _, tc := range cases {
		if got := MayDecidePair(tc.writers); got != tc.want {
			t.Errorf("MayDecidePair(%+v) = %v, want %v", tc.writers, got, tc.want)
		}
		if OfferMerge(ids.NewV7(), ids.NewV7(), tc.writers, true).May && !MayDecidePair(tc.writers) {
			t.Errorf("%+v may merge the filed pair but not dismiss it", tc.writers)
		}
	}
}
