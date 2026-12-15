// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package workweek

import (
	"testing"
	"time"
)

func TestTheNextWorkingDayAfterASaturdayIsMonday(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("Bangkok", 7*3600)
	saturday := time.Date(2026, 12, 12, 10, 30, 0, 0, zone)
	got, ok := NextStart([]int{1, 2, 3, 4, 5}, saturday, 9*60)
	want := time.Date(2026, 12, 14, 9, 0, 0, 0, zone)
	if !ok || !got.Equal(want) {
		t.Fatalf("the next start after a Saturday is %v, %v, want Monday %v", got, ok, want)
	}
}

func TestThePreviousWorkingDayBeforeAMondayIsFriday(t *testing.T) {
	t.Parallel()
	monday := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	got, ok := PreviousStart(nil, monday, 0)
	want := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if !ok || !got.Equal(want) {
		t.Fatalf("the start before a Monday is %v, %v, want Friday %v", got, ok, want)
	}
}

func TestADayInTheSellersZoneDecidesNotUTC(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("Bangkok", 7*3600)
	at := time.Date(2026, 12, 11, 23, 0, 0, 0, time.UTC).In(zone)
	if Works([]int{1, 2, 3, 4, 5}, at) {
		t.Fatal("Saturday morning in Bangkok is not a working day")
	}
}

func TestNoDaysMeansWeekdaysForWorksAndNoDayForIncludes(t *testing.T) {
	t.Parallel()
	wednesday := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	if !Works(nil, wednesday) {
		t.Error("a seller who chose no days works Monday to Friday")
	}
	if Includes(nil, wednesday) {
		t.Error("a host whose hours list no day is booked on none")
	}
}

func TestNoWorkingDayAtAllIsSaid(t *testing.T) {
	t.Parallel()
	if _, ok := NextStart([]int{8}, time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), 0); ok {
		t.Fatal("no weekday matches, so no start exists")
	}
}

func TestASundayIsSeven(t *testing.T) {
	t.Parallel()
	sunday := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	if ISOWeekday(sunday.Weekday()) != 7 || !Includes([]int{7}, sunday) {
		t.Fatal("Sunday is ISO weekday 7")
	}
}
