// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"
	"time"
)

func TestOwedBacklogFloorIsTheWindowBeforeAsOf(t *testing.T) {
	t.Parallel()
	asOf := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	got := owedBacklogFloor(asOf)
	if want := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("floor = %v, want %v", got, want)
	}
}
