// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func TestGoalYearWindowCountsFromJanuaryWhenNoDayIsSet(t *testing.T) {
	zone := time.FixedZone("CET", 3600)
	window := GoalYearWindow(GoalYearStarts{}, 2027, zone)
	if want := time.Date(2027, time.January, 1, 0, 0, 0, 0, zone); !window.StartAt.Equal(want) {
		t.Fatalf("start = %v, want %v", window.StartAt, want)
	}
	if want := time.Date(2028, time.January, 1, 0, 0, 0, 0, zone); !window.EndAt.Equal(want) {
		t.Fatalf("end = %v, want %v", window.EndAt, want)
	}
}

func TestGoalYearWindowRunsFromItsOwnDayToTheNextYearsDay(t *testing.T) {
	zone := time.UTC
	starts := GoalYearStarts{2027: day(2026, time.November, 1)}
	next := GoalYearWindow(starts, 2027, zone)
	if !next.StartAt.Equal(day(2026, time.November, 1)) || !next.EndAt.Equal(day(2028, time.January, 1)) {
		t.Fatalf("year 2027 = %v..%v", next.StartAt, next.EndAt)
	}
	previous := GoalYearWindow(starts, 2026, zone)
	if !previous.StartAt.Equal(day(2026, time.January, 1)) || !previous.EndAt.Equal(day(2026, time.November, 1)) {
		t.Fatalf("a year without a day after a year with one = %v..%v, want January to the next year's day", previous.StartAt, previous.EndAt)
	}
}

func TestGoalYearWindowsOfNeighboursNeverOverlapOrLeaveAGap(t *testing.T) {
	starts := GoalYearStarts{2027: day(2026, time.March, 15), 2028: day(2027, time.January, 1)}
	for year := 2026; year <= 2028; year++ {
		if this, after := GoalYearWindow(starts, year, time.UTC), GoalYearWindow(starts, year+1, time.UTC); !this.EndAt.Equal(after.StartAt) {
			t.Fatalf("year %d ends %v, year %d starts %v", year, this.EndAt, year+1, after.StartAt)
		}
	}
}

func TestGoalYearStartIsRefusedAfterJanuaryOrMoreThanTwelveMonthsBefore(t *testing.T) {
	cases := map[string]struct {
		day  time.Time
		want string
	}{
		"after":    {day(2027, time.January, 2), "after_january"},
		"too_soon": {day(2025, time.December, 31), "too_early"},
	}
	for name, tc := range cases {
		err := goalYearStartError(2027, tc.day)
		var refusal *fieldRefusal
		if !errors.As(err, &refusal) || refusal.code != tc.want || !errors.Is(err, apperrors.ErrInvalidArgument) {
			t.Fatalf("%s: err = %v, want a %s refusal", name, err, tc.want)
		}
	}
	for _, ok := range []time.Time{day(2027, time.January, 1), day(2026, time.January, 1), day(2026, time.November, 1)} {
		if err := goalYearStartError(2027, ok); err != nil {
			t.Fatalf("%v refused: %v", ok, err)
		}
	}
}

func TestStoredGoalYearDaysAreParsedAndEachOneChecked(t *testing.T) {
	starts, err := parseGoalYearStarts(map[string]string{"2027": "2026-11-01"})
	if err != nil || !starts.CountsFrom(2027).Equal(day(2026, time.November, 1)) {
		t.Fatalf("starts = %v, err = %v", starts, err)
	}
	for _, bad := range []map[string]string{{"2027": "2027-02-01"}, {"2027": "1 Nov"}, {"1999": "1999-01-01"}, {"year": "2026-11-01"}} {
		if _, err := parseGoalYearStarts(bad); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
}

func TestOnlyAGoalYearReadingAdmitsATwoYearWindow(t *testing.T) {
	if windowMonthsFor(context.Background()) != 12 || windowMonthsFor(ForGoalYear(context.Background())) != 24 {
		t.Fatal("a goal-year reading alone may name a window of twenty-four months")
	}
}
