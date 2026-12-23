// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package workweek

import (
	"errors"
	"testing"
	"time"
)

func at(t *testing.T, zone, clock string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	when, err := time.ParseInLocation("2006-01-02 15:04", clock, loc)
	if err != nil {
		t.Fatal(err)
	}
	return when
}

func TestDueAtCountsOnlyWorkingTime(t *testing.T) {
	t.Parallel()
	const zone = "Asia/Ho_Chi_Minh"
	hours := DefaultHours(at(t, zone, "2027-01-08 00:00").Location())
	for name, test := range map[string]struct {
		from, due string
		wait      time.Duration
	}{
		"within a day":            {"2027-01-08 09:00", "2027-01-08 13:00", 4 * time.Hour},
		"over a weekend":          {"2027-01-08 16:30", "2027-01-11 12:30", 4 * time.Hour},
		"from a night":            {"2027-01-07 23:10", "2027-01-08 13:00", 4 * time.Hour},
		"from a Sunday":           {"2027-01-10 08:00", "2027-01-11 13:00", 4 * time.Hour},
		"up to the end of a day":  {"2027-01-08 13:00", "2027-01-08 17:00", 4 * time.Hour},
		"seven days of work time": {"2027-01-04 09:00", "2027-02-01 17:00", 7 * 24 * time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := hours.DueAt(at(t, zone, test.from), test.wait)
			if want := at(t, zone, test.due); err != nil || !got.Equal(want) {
				t.Fatalf("due %v (%v), want %v", got, err, want)
			}
		})
	}
}

// A list filters by StartedBy and a row shows DueAt, so the two must agree on
// every lead, whatever the hour.
func TestStartedByAgreesWithDueAt(t *testing.T) {
	t.Parallel()
	hours := DefaultHours(at(t, "Europe/Berlin", "2027-03-26 00:00").Location())
	first := at(t, "Europe/Berlin", "2027-03-25 00:07")
	for hour := range 24 * 9 {
		now := first.Add(time.Duration(hour)*time.Hour + 3*time.Minute)
		cutoff, err := hours.StartedBy(now, 4*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		for began := range 24 * 9 {
			start := first.Add(time.Duration(began) * time.Hour)
			due, err := hours.DueAt(start, 4*time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if due.Before(now) != start.Before(cutoff) {
				t.Fatalf("started %v, now %v: due %v but the cutoff is %v", start, now, due, cutoff)
			}
		}
	}
}

func TestHoursWithoutAWorkingDayAreNeverDue(t *testing.T) {
	t.Parallel()
	if _, err := (Hours{StartMinute: 9 * 60, EndMinute: 17 * 60}).DueAt(time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC), time.Hour); !errors.Is(err, ErrNoWorkingDay) {
		t.Fatalf("err = %v, want ErrNoWorkingDay", err)
	}
}
