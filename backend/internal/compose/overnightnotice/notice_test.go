// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package overnightnotice

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/identity"
)

// A stop is told in the working hours of the first working day that begins after
// it, on the member's own clock.
func TestAStopIsToldOnTheNextWorkingDay(t *testing.T) {
	t.Parallel()
	saigon := time.FixedZone("UTC+7", 7*60*60)
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, time.March, day, hour, minute, 0, 0, saigon)
	}
	hours := identity.DefaultWorkingHours("Asia/Ho_Chi_Minh")
	begins, ends := hours.StartMinute, hours.EndMinute
	friday, monday := 6, 9
	for name, tc := range map[string]struct {
		stopped, now time.Time
		want         bool
	}{
		"the same day":                   {at(friday, begins/60+1, 0), at(friday, ends/60-1, 0), false},
		"the night before":               {at(friday, 2, 0), at(friday, begins/60, begins%60), true},
		"before the day begins":          {at(friday-1, 12, 0), at(friday, begins/60-1, 0), false},
		"after the day ended":            {at(friday-1, 12, 0), at(friday, ends/60, ends%60), false},
		"on the weekend":                 {at(friday, 12, 0), at(friday+1, 12, 0), false},
		"on the Monday after":            {at(friday, 12, 0), at(monday, 12, 0), true},
		"weeks before the product asked": {at(1, 12, 0).AddDate(0, -2, 0), at(monday, 12, 0), true},
	} {
		if got := dayBegan(tc.now, hours, tc.stopped); got != tc.want {
			t.Errorf("%s: told %v, want %v", name, got, tc.want)
		}
	}
}
