// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package workweek

import (
	"testing"
	"time"
)

func TestAReviewOnASaturdayMovesToMonday(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("Bangkok", 7*3600)
	saturday := time.Date(2026, 12, 12, 10, 30, 0, 0, zone)
	got, ok := OnWorkingDay([]int{1, 2, 3, 4, 5}, saturday, 9*60)
	if !ok {
		t.Fatal("Monday to Friday names a working day")
	}
	want := time.Date(2026, 12, 14, 9, 0, 0, 0, zone)
	if !got.Equal(want) {
		t.Fatalf("a Saturday review lands on %v, want Monday %v", got, want)
	}
}

func TestAWorkingDayStaysWhereItIs(t *testing.T) {
	t.Parallel()
	wednesday := time.Date(2026, 12, 16, 15, 45, 0, 0, time.UTC)
	got, ok := OnWorkingDay(nil, wednesday, 9*60)
	if !ok || !got.Equal(wednesday) {
		t.Fatalf("a Wednesday stays put, got %v, %v", got, ok)
	}
}

func TestADayInTheSellersZoneDecidesNotUTC(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("Bangkok", 7*3600)
	// Friday 23:00 UTC is Saturday 06:00 in Bangkok.
	at := time.Date(2026, 12, 11, 23, 0, 0, 0, time.UTC).In(zone)
	if Works([]int{1, 2, 3, 4, 5}, at) {
		t.Fatal("Saturday morning in Bangkok is not a working day")
	}
}

func TestNoWorkingDayAtAllIsSaid(t *testing.T) {
	t.Parallel()
	// Day 8 is not a weekday, so the seller works no day.
	if _, ok := NextStart([]int{8}, time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), 0); ok {
		t.Fatal("no weekday matches, so no start exists")
	}
}

func TestAWeekendSellerMovesOffTheWeekdays(t *testing.T) {
	t.Parallel()
	wednesday := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	got, ok := OnWorkingDay([]int{6, 7}, wednesday, 10*60)
	want := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	if !ok || !got.Equal(want) {
		t.Fatalf("a Saturday and Sunday seller moves a Wednesday to %v, got %v, %v", want, got, ok)
	}
}
