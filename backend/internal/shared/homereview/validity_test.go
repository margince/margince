// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"testing"
	"time"
)

func TestAdviceCalendarCrossesMidnightWithoutChangingFacts(t *testing.T) {
	t.Parallel()
	monday := time.Date(2027, 1, 4, 16, 59, 0, 0, time.UTC)
	at := AdviceTiming{DueOn: "2027-01-05", Zone: "America/New_York"}
	facts := []string{"mail-1:v2", "quote-2:v3"}
	key := AdviceFacts(facts, at)
	check := AdviceCheck{Now: monday, ReaderZone: "Asia/Ho_Chi_Minh", Judged: monday, GoodUntil: monday.Add(48 * time.Hour), MaxAge: 48 * time.Hour, Timing: at}
	before := check.Evaluate()
	check.Now = monday.Add(2 * time.Minute)
	after := check.Evaluate()
	if before.Reason != AdviceCurrent || after.Reason != AdviceCurrent || before.DayOffset == nil || after.DayOffset == nil || *before.DayOffset != 1 || *after.DayOffset != 0 {
		t.Fatalf("midnight %v -> %v", before, after)
	}
	if key != AdviceFacts([]string{facts[1], facts[0]}, at) {
		t.Fatal("display order changed the evidence")
	}
	if key == AdviceFacts([]string{facts[0], "quote-2:v4"}, at) {
		t.Fatal("a new version reused the old proof")
	}
	check.Now = time.Date(2027, 1, 6, 4, 59, 0, 0, time.UTC)
	if check.Evaluate().Reason != AdviceCurrent {
		t.Fatal("expired before midnight in the business zone")
	}
	check.Now = check.Now.Add(time.Minute)
	if check.Evaluate().Reason != AdviceDeadline {
		t.Fatal("ignored business midnight")
	}
}

func TestAdviceBoundariesAndPrecedence(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 3, 14, 7, 0, 0, 0, time.UTC)
	check := AdviceCheck{Now: now, ReaderZone: "America/New_York", Judged: now.Add(-time.Hour), GoodUntil: now.Add(time.Hour), MaxAge: time.Hour}
	for _, step := range []struct {
		edit func()
		want AdviceReason
	}{
		{func() {}, AdviceAged},
		{func() { check.GoodUntil = now }, AdviceDeadline},
		{func() {
			check.GoodUntil = now.Add(time.Hour)
			check.Timing = AdviceTiming{MeetingAt: &now, Zone: "America/New_York"}
		}, AdviceDeadline},
		{func() { check.FactsChanged = true }, AdviceChanged},
		{func() { check.RulesChanged = true }, AdviceRules},
		{func() { check.Completed = true }, AdviceDone},
		{func() { check.Withdrawn = true }, AdviceWithdrawn},
		{func() { check.Erased = true }, AdviceErased},
		{func() { check.Denied = true }, AdviceDenied},
	} {
		step.edit()
		got := check.Evaluate()
		if got.Reason != step.want || got.AllowAction {
			t.Fatalf("got %+v, want %s", got, step.want)
		}
	}
}

func TestAdviceTimedMeetingSurvivesDaylightSaving(t *testing.T) {
	t.Parallel()
	at := time.Date(2027, 3, 14, 7, 30, 0, 0, time.UTC)
	check := AdviceCheck{ReaderZone: "Asia/Tokyo", Now: at.Add(-time.Hour), Timing: AdviceTiming{MeetingAt: &at, Zone: "America/New_York"}, Judged: at.Add(-time.Hour), GoodUntil: at.Add(time.Hour), MaxAge: 3 * time.Hour}
	got := check.Evaluate()
	if !got.AllowAction || !got.Next.Equal(at) {
		t.Fatalf("meeting: %+v", got)
	}
	check.Now = at
	if got := check.Evaluate(); got.Reason != AdviceDeadline {
		t.Fatalf("at meeting: %+v", got)
	}
	for _, bad := range []AdviceTiming{{DueOn: "2027-02-30"}, {DueOn: "today"}, {MeetingAt: &at}, {Zone: "invalid", DueOn: "2027-01-01"}, {MeetingAt: &at, Zone: "UTC", DueOn: "2027-01-01"}} {
		check.Timing = bad
		if got := check.Evaluate(); got.Reason != AdviceInvalid || got.AllowAction {
			t.Fatalf("malformed timing %+v: %+v", bad, got)
		}
	}
}

func TestAdviceOverdueFollowUpAndLocalDayLengths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		date, zone string
		hours      int
	}{
		{"2027-03-14", "America/New_York", 23},
		{"2027-11-07", "America/New_York", 25},
		{"2018-11-03", "America/Sao_Paulo", 24},
	} {
		start, err := time.ParseInLocation(time.DateOnly, tc.date, timeLocation(t, tc.zone))
		if err != nil {
			t.Fatal(err)
		}
		end := start.Add(time.Duration(tc.hours) * time.Hour)
		c := AdviceCheck{Now: start, Judged: start, GoodUntil: end.Add(time.Hour), MaxAge: 48 * time.Hour, ReaderZone: tc.zone, Timing: AdviceTiming{DueOn: tc.date}}
		if got := c.Evaluate(); !got.AllowAction || !got.Next.Equal(end) {
			t.Fatalf("%s: %+v", tc.date, got)
		}
		c.Now = end
		if got := c.Evaluate(); got.Reason != AdviceDeadline || !got.Next.After(end) {
			t.Fatalf("expired: %+v", got)
		}
		c.Judged = end
		if got := c.Evaluate(); !got.AllowAction || got.DayOffset == nil || *got.DayOffset != -1 {
			t.Fatalf("overdue: %+v", got)
		}
	}
}

func timeLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
