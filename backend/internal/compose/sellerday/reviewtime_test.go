// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/identity"
)

func TestPersonalTimeFollowsTheWorkingDay(t *testing.T) {
	t.Parallel()
	hours := identity.WorkingHours{Timezone: "America/New_York", Days: []int{1, 2, 3, 4, 5, 6, 7}, StartMinute: 60, EndMinute: 17 * 60}
	for _, tc := range []struct {
		now, request, want string
		used               bool
	}{
		{"2026-03-08T05:00:00Z", "02:30", "2026-03-08T07:00:00Z", false},
		{"2026-11-01T04:00:00Z", "01:30", "2026-11-01T05:30:00Z", false},
		{"2026-11-01T06:00:00Z", "01:30", "2026-11-02T06:30:00Z", true},
		{"2026-11-01T16:00:00Z", "08:00", "2026-11-01T16:00:00Z", false},
		{"2026-11-01T16:00:00Z", "16:00", "2026-11-02T21:00:00Z", true},
		{"2026-11-01T16:00:00Z", "23:00", "2026-11-01T21:00:00Z", false},
	} {
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		next, err := nextDailyCheck(hours, now, tc.request, tc.used)
		if err != nil || next.UTC().Format(time.RFC3339) != tc.want {
			t.Errorf("%+v got %v %v", tc, next, err)
		}
	}
}

func TestPersonalTimeKeepsADayWithoutAMidnight(t *testing.T) {
	t.Parallel()
	hours := identity.WorkingHours{Timezone: "America/Santiago", Days: []int{1, 2, 3, 4, 5, 6, 7}, StartMinute: 9 * 60, EndMinute: 17 * 60}
	for _, tc := range []struct {
		now, request, want string
		used               bool
	}{
		{"2026-09-06T08:00:00-03:00", "09:00", "2026-09-06T09:00:00-03:00", false},
		{"2026-09-05T18:00:00-04:00", "09:00", "2026-09-06T09:00:00-03:00", true},
		{"2026-09-05T18:00:00-04:00", "", "2026-09-06T01:00:00-03:00", true},
	} {
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		next, err := nextDailyCheck(hours, now, tc.request, tc.used)
		if err != nil || next.Format(time.RFC3339) != tc.want {
			t.Errorf("%+v got %v %v", tc, next, err)
		}
	}
}
