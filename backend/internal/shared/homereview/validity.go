// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/elapsed"
)

// AdviceReason explains whether a reader can still act on a suggestion.
type AdviceReason string

// AdviceUnavailable hides the distinction between missing and inaccessible evidence.
const (
	AdviceUnavailable AdviceReason = "unavailable"
	AdviceCurrent     AdviceReason = "current"
	AdviceDenied      AdviceReason = "denied"
	AdviceErased      AdviceReason = "erased"
	AdviceWithdrawn   AdviceReason = "withdrawn"
	AdviceDone        AdviceReason = "completed"
	AdviceRules       AdviceReason = "incompatible_rules"
	AdviceChanged     AdviceReason = "changed_evidence"
	AdviceDeadline    AdviceReason = "deadline"
	AdviceAged        AdviceReason = "age_limit"
	AdviceInvalid     AdviceReason = "invalid"
)

// AdviceTiming preserves the distinction between a calendar day and an instant.
type AdviceTiming struct {
	DueOn     string     `json:"due_on,omitempty"`
	WaitUntil *time.Time `json:"wait_until,omitempty"`
	MeetingAt *time.Time `json:"meeting_at,omitempty"`
	Zone      string     `json:"zone,omitempty"`
}

// AdviceCheck gathers the facts that can invalidate a saved suggestion.
type AdviceCheck struct {
	Now, Judged, GoodUntil               time.Time
	ReaderZone                           string
	Timing                               AdviceTiming
	MaxAge                               time.Duration
	Denied, Erased, Withdrawn, Completed bool
	RulesChanged, FactsChanged           bool
}

// AdviceValidity separates permission to act from the next time to check.
type AdviceValidity struct {
	Reason      AdviceReason
	AllowAction bool
	DayOffset   *int
	Next        time.Time
}

// AdviceFacts excludes display order, read time and the reader's current zone.
func AdviceFacts(versions []string, timing AdviceTiming) string {
	ordered := slices.Clone(versions)
	slices.Sort(ordered)
	instant := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%q/%q/%q", slices.Compact(ordered), timing.DueOn, timing.Zone, instant(timing.WaitUntil), instant(timing.MeetingAt))))
}

// Evaluate checks access before exposing any timing information.
func (c AdviceCheck) Evaluate() AdviceValidity {
	switch {
	case c.Denied:
		return AdviceValidity{Reason: AdviceDenied}
	case c.Erased:
		return AdviceValidity{Reason: AdviceErased}
	case c.Withdrawn:
		return AdviceValidity{Reason: AdviceWithdrawn}
	case c.Completed:
		return AdviceValidity{Reason: AdviceDone}
	case c.RulesChanged:
		return AdviceValidity{Reason: AdviceRules}
	case c.FactsChanged:
		return AdviceValidity{Reason: AdviceChanged}
	case c.Judged.IsZero() || c.Now.Before(c.Judged) || c.MaxAge <= 0 || !c.GoodUntil.After(c.Judged):
		return AdviceValidity{Reason: AdviceInvalid}
	}
	return c.checkTiming()
}

func (c AdviceCheck) checkTiming() AdviceValidity {
	reader, ok := adviceZone(c.ReaderZone)
	if !ok {
		return AdviceValidity{Reason: AdviceInvalid}
	}
	at, days, valid := c.Timing.boundary(c.Now, reader)
	if !valid {
		return AdviceValidity{Reason: AdviceInvalid}
	}
	// A review made after the event can recommend following up on overdue work.
	if !at.After(c.Judged) || c.GoodUntil.Before(at) {
		at = c.GoodUntil
	}
	result := AdviceValidity{Reason: AdviceCurrent, DayOffset: days, Next: at}
	age := c.Judged.Add(c.MaxAge)
	if age.Before(at) {
		result.Next = age
	}
	switch {
	case deadline.Arrived(&at, c.Now):
		result.Reason = AdviceDeadline
	case deadline.Arrived(&age, c.Now):
		result.Reason = AdviceAged
	default:
		result.AllowAction = true
	}
	if !result.Next.After(c.Now) {
		result.Next = time.Time{}
	}
	if days != nil {
		midnight := nextAdviceDay(c.Now, reader)
		if result.Next.IsZero() || midnight.Before(result.Next) {
			result.Next = midnight
		}
	}
	return result
}

// At a skipped midnight the first local time of the day can be 01:00.
func nextAdviceDay(day time.Time, zone *time.Location) time.Time {
	y, m, d := day.In(zone).Date()
	next := time.Date(y, m, d+1, 0, 0, 0, 0, zone)
	if !deadline.DayPassed(day, next, zone) {
		_, end := next.ZoneBounds()
		if end.After(next) {
			return end
		}
	}
	return next
}

func adviceZone(name string) (*time.Location, bool) {
	if name == "" || name == "Local" {
		return nil, false
	}
	zone, err := time.LoadLocation(name)
	return zone, err == nil
}

func (t AdviceTiming) boundary(now time.Time, reader *time.Location) (time.Time, *int, bool) {
	zone := reader
	if t.Zone != "" {
		var ok bool
		zone, ok = adviceZone(t.Zone)
		if !ok {
			return time.Time{}, nil, false
		}
	}
	if t.DueOn != "" {
		date, err := time.Parse(time.DateOnly, t.DueOn)
		if err != nil || t.MeetingAt != nil || t.WaitUntil != nil {
			return time.Time{}, nil, false
		}
		days, ok := deadline.WallDayOffset(t.DueOn, now, reader)
		noon := time.Date(date.Year(), date.Month(), date.Day(), 12, 0, 0, 0, zone)
		return nextAdviceDay(noon, zone), &days, ok && noon.Format(time.DateOnly) == t.DueOn
	}
	at := t.WaitUntil
	if t.MeetingAt != nil {
		if at != nil || t.Zone == "" {
			return time.Time{}, nil, false
		}
		at = t.MeetingAt
	}
	if at == nil {
		return time.Time{}, nil, t.Zone == ""
	}
	days := elapsed.Days(now, *at, reader)
	return *at, &days, !at.IsZero()
}
