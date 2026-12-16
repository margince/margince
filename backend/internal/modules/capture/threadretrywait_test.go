// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"testing"
	"time"
)

func TestAThreadWaitsAHalfHourThenOneThreeAndSevenDays(t *testing.T) {
	t.Parallel()
	quick := 30 * time.Minute
	day := 24 * time.Hour
	want := map[int]time.Duration{1: quick, 2: day, 3: 3 * day, 4: 7 * day}
	for attempts, wait := range want {
		if got := ThreadRetryWait(attempts, quick); got != wait {
			t.Errorf("after try %d the wait is %s, want %s", attempts, got, wait)
		}
	}
	if ThreadVerdictMaxAttempts != len(want)+1 {
		t.Errorf("the schedule covers %d waits but the bound is %d tries", len(want), ThreadVerdictMaxAttempts)
	}
}
