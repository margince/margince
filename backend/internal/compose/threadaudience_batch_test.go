// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A batch stopped at a thread lists that thread and every later one it never
// reached, each once, and leaves out what it already decided.
func TestABatchStoppedPartWayListsWhatItNeverReached(t *testing.T) {
	colleague := ids.NewV7()
	decided := ThreadDecisionTarget{ThreadKey: "one"}
	failed := ThreadDecisionTarget{ThreadKey: "two"}
	rest := []ThreadDecisionTarget{
		failed,
		decided,
		{ThreadKey: "three"},
		{ThreadKey: "three"},
		{ThreadKey: "three", Seat: colleague},
	}
	seen := map[ThreadDecisionTarget]bool{decided: true, failed: true}

	got := unreachedKeys(rest, seen, failed)

	if want := []string{"two", "three", "three"}; !slices.Equal(got, want) {
		t.Fatalf("unreached keys = %v, want %v", got, want)
	}
}
