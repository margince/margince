// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package calloutcome

import (
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("loading the zone: %v", err)
	}
	return loc
}

func weekdays(t *testing.T, startMinute int) Hours {
	t.Helper()
	return Hours{StartMinute: startMinute, EndMinute: 17 * 60, Days: []int{1, 2, 3, 4, 5}, Loc: berlin(t)}
}

func at(t *testing.T, value string) time.Time {
	t.Helper()
	moment, err := time.ParseInLocation("2006-01-02 15:04", value, berlin(t))
	if err != nil {
		t.Fatalf("parsing %q: %v", value, err)
	}
	return moment
}

func TestNextAttemptInsideTheBuyersWindowFallsTwentyMinutesBeforeItEnds(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	now := at(t, "2026-12-09 10:12")
	end := at(t, "2026-12-09 11:00")
	got, err := NextAttempt(now, 1, hours, &end)
	if err != nil {
		t.Fatalf("next attempt: %v", err)
	}
	if want := at(t, "2026-12-09 10:40"); !got.At.Equal(want) || got.WindowCannotBeMet {
		t.Fatalf("next attempt %v (window missed %v), want %v", got.At, got.WindowCannotBeMet, want)
	}
}

func TestNextAttemptSaysTheWindowCannotBeMetWhenTheFloorCutsIt(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	end := at(t, "2026-12-09 11:00")
	// The inside time is 10:40. It needs 15 minutes from now, so 10:25 is the last minute that fits.
	for _, tc := range []struct {
		now    string
		missed bool
	}{
		{"2026-12-09 10:50", true},
		{"2026-12-09 10:12", false},
		{"2026-12-09 10:25", false},
		{"2026-12-09 10:26", true},
	} {
		got, err := NextAttempt(at(t, tc.now), 1, hours, &end)
		if err != nil {
			t.Fatalf("next attempt at %s: %v", tc.now, err)
		}
		if got.WindowCannotBeMet != tc.missed {
			t.Errorf("now %s: window missed = %v, want %v", tc.now, got.WindowCannotBeMet, tc.missed)
		}
		if tc.missed && !got.At.After(end) {
			t.Errorf("now %s: a missed window keeps the ordinary time, got %v", tc.now, got.At)
		}
	}
}

func TestNextAttemptOnAFridayAfternoonCountsOnlyWorkingHours(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 8*60)
	got, err := NextAttempt(at(t, "2026-12-11 16:00"), 1, hours, nil)
	if err != nil {
		t.Fatalf("next attempt: %v", err)
	}
	// One hour is left on Friday, so three working hours fall on Monday from 08:00.
	if want := at(t, "2026-12-14 11:00"); !got.At.Equal(want) {
		t.Fatalf("second attempt %v, want %v", got.At, want)
	}
}

func TestNextAttemptCountsFourWorkingHoursOnTheSameDay(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	got, err := NextAttempt(at(t, "2026-12-09 09:30"), 1, hours, nil)
	if err != nil {
		t.Fatalf("next attempt: %v", err)
	}
	if want := at(t, "2026-12-09 13:30"); !got.At.Equal(want) {
		t.Fatalf("second attempt %v, want %v", got.At, want)
	}
}

func TestNextAttemptBeforeWorkStartsCountsFromTheStartOfWork(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	got, err := NextAttempt(at(t, "2026-12-12 07:00"), 1, hours, nil)
	if err != nil {
		t.Fatalf("next attempt: %v", err)
	}
	// A Saturday call has no working time, so the count starts on Monday at 09:00.
	if want := at(t, "2026-12-14 13:00"); !got.At.Equal(want) {
		t.Fatalf("second attempt %v, want %v", got.At, want)
	}
}

func TestNextAttemptAfterTheSecondFallsOnTheNextWorkingDay(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	got, err := NextAttempt(at(t, "2026-12-11 15:00"), 2, hours, nil)
	if err != nil {
		t.Fatalf("next attempt: %v", err)
	}
	if want := at(t, "2026-12-14 09:00"); !got.At.Equal(want) {
		t.Fatalf("third attempt %v, want %v", got.At, want)
	}
	if got.ProposeEmail {
		t.Error("the email is proposed one attempt too early")
	}
}

func TestNextAttemptProposesTheEmailFromTheThirdUnreachedAttempt(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	for unreached, want := range map[int]bool{1: false, 2: false, 3: true, 4: true} {
		got, err := NextAttempt(at(t, "2026-12-09 10:00"), unreached, hours, nil)
		if err != nil {
			t.Fatalf("attempt %d: %v", unreached, err)
		}
		if got.ProposeEmail != want {
			t.Errorf("attempt %d proposes the email = %v, want %v", unreached, got.ProposeEmail, want)
		}
	}
}

func TestNextAttemptKeepsTheOrdinaryTimeWhenItFallsInsideTheWindow(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	now := at(t, "2026-12-09 09:30")
	end := at(t, "2026-12-09 18:00")
	got, err := NextAttempt(now, 1, hours, &end)
	if err != nil {
		t.Fatalf("next attempt: %v", err)
	}
	if want := at(t, "2026-12-09 13:30"); !got.At.Equal(want) {
		t.Fatalf("next attempt %v, want the ordinary %v", got.At, want)
	}
}

func TestNextAttemptRefusesHoursWithoutAWorkingDay(t *testing.T) {
	t.Parallel()
	if _, err := NextAttempt(clocktest.Now(t), 1, Hours{StartMinute: 540, EndMinute: 1020}, nil); !errors.Is(err, ErrNoWorkingDay) {
		t.Fatalf("got %v, want ErrNoWorkingDay", err)
	}
}

func TestAdmitEntryTakesATimeOfDayToday(t *testing.T) {
	t.Parallel()
	now := at(t, "2026-12-09 10:00")
	when := at(t, "2026-12-09 14:00")
	got, err := AdmitEntry(now, berlin(t), &when, true)
	if err != nil || !got.HasTime || !got.At.Equal(when) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestAdmitEntryRefusesATimeOfDayInThePast(t *testing.T) {
	t.Parallel()
	now := at(t, "2026-12-09 10:00")
	when := at(t, "2026-12-09 09:00")
	if _, err := AdmitEntry(now, berlin(t), &when, true); !errors.Is(err, ErrInvalidTime) {
		t.Fatalf("got %v, want ErrInvalidTime", err)
	}
}

func TestAdmitEntryRefusesAMissingTime(t *testing.T) {
	t.Parallel()
	if _, err := AdmitEntry(clocktest.Now(t), berlin(t), nil, true); !errors.Is(err, ErrInvalidTime) {
		t.Fatalf("got %v, want ErrInvalidTime", err)
	}
}

func TestAdmitEntryDuesADayAtItsEndInTheSellersZone(t *testing.T) {
	t.Parallel()
	now := at(t, "2026-12-09 10:00")
	day := at(t, "2026-12-14 03:00")
	got, err := AdmitEntry(now, berlin(t), &day, false)
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	if want := at(t, "2026-12-14 23:59").Add(59 * time.Second); got.HasTime || !got.At.Equal(want) {
		t.Fatalf("got %+v, want the end of 14 December without a time", got)
	}
}

func TestAdmitEntryTakesTodayAsADayAfterWorkHoursHavePassed(t *testing.T) {
	t.Parallel()
	now := at(t, "2026-12-09 22:00")
	day := at(t, "2026-12-09 00:00")
	if _, err := AdmitEntry(now, berlin(t), &day, false); err != nil {
		t.Fatalf("today as a day was refused: %v", err)
	}
	yesterday := at(t, "2026-12-08 12:00")
	if _, err := AdmitEntry(now, berlin(t), &yesterday, false); !errors.Is(err, ErrInvalidTime) {
		t.Fatalf("yesterday: got %v, want ErrInvalidTime", err)
	}
}

func TestNextAttemptNeverFallsInsideAWindowOnADayTheSellerDoesNotWork(t *testing.T) {
	t.Parallel()
	hours := weekdays(t, 9*60)
	now := at(t, "2026-12-11 16:00")
	end := at(t, "2026-12-12 11:00")
	asked := end
	got, err := NextAttempt(now, 1, hours, &end)
	if err != nil {
		t.Fatalf("next attempt: %v", err)
	}
	if want := at(t, "2026-12-14 12:00"); !got.At.Equal(want) || !got.WindowCannotBeMet {
		t.Fatalf("next attempt %v (window missed %v), want Monday %v with the window missed", got.At, got.WindowCannotBeMet, want)
	}
	if !end.Equal(asked) {
		t.Fatalf("the buyer's window end moved from %v to %v", asked, end)
	}
}
