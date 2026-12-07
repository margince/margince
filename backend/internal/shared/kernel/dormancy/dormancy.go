// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package dormancy is the one ladder that says how cold an account has gone:
// active, cooling, dormant and stale, read from the company's stored
// last_activity_at. An account nobody has spoken to yet is new until it is as
// old as the first day of the ladder. The company page, the company list
// filter and the agent tools all read this ladder. Nothing stores the rung, so it moves when time
// passes and needs no sweep.
package dormancy

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// Rung is one step of the ladder.
type Rung string

// The rungs, warmest first. New is no step of the silence ladder: it is an
// account with no activity that is too young to call stale.
const (
	New     Rung = "new"
	Active  Rung = "active"
	Cooling Rung = "cooling"
	Dormant Rung = "dormant"
	Stale   Rung = "stale"
)

// Rungs answers every rung a reading can name, new first and stale last.
func Rungs() []Rung { return []Rung{New, Active, Cooling, Dormant, Stale} }

// silenceRungs are the steps counted from the last activity.
func silenceRungs() []Rung { return []Rung{Active, Cooling, Dormant, Stale} }

// Cold reports whether the account has gone quiet enough to win back: dormant
// or stale.
func (r Rung) Cold() bool { return r == Dormant || r == Stale }

// Ladder holds the silent day on which each rung after active begins.
type Ladder struct {
	Cooling, Dormant, Stale int
}

// Default is the ladder an installation gets when it chose none.
var Default = Ladder{Cooling: 30, Dormant: 60, Stale: 90}

// DefaultDays is Default in the form the installation setting stores.
func DefaultDays() []int { return Default.Days() }

// maxDay bounds each day of the ladder at ten years. A larger day is a typo,
// and the list filter subtracts it from today's date.
const maxDay = 3650

var errLadderShape = errors.New("name three whole days from 1 to 3650, each larger than the one before it, such as 30, 60 and 90")

// FromDays reads the stored setting: three positive days that ascend.
func FromDays(days []int) (Ladder, error) {
	if len(days) != 3 || days[0] < 1 || days[0] >= days[1] || days[1] >= days[2] || days[2] > maxDay {
		return Ladder{}, errLadderShape
	}
	return Ladder{Cooling: days[0], Dormant: days[1], Stale: days[2]}, nil
}

// Days is the ladder in the form the installation setting stores.
func (l Ladder) Days() []int { return []int{l.Cooling, l.Dormant, l.Stale} }

// Reading is where one account stands on the ladder, with the evidence behind it.
type Reading struct {
	Rung Rung
	// SilentDays counts calendar days in the installation zone from the last
	// activity to today. Zero when NoActivity.
	SilentDays int
	// NoActivity is an account with no activity recorded at all. It reads as
	// new or stale, by its age, and says why.
	NoActivity bool
}

// ReadAccount places an account created at created. One with no activity is
// new while it is younger than the first day of the ladder: it has not gone
// quiet, nobody has started yet.
func (l Ladder) ReadAccount(last *occurredday.Moment, created, now time.Time, zone *time.Location) Reading {
	reading := l.Read(last, now, zone)
	if reading.NoActivity && occurredday.DaysSince(occurredday.Moment{At: created}, now, zone) < l.Cooling {
		reading.Rung = New
	}
	return reading
}

// Read places an account on the silence ladder by its last activity. A nil
// last is an account with no activity at all, stale whatever its age; an
// account's page reads ReadAccount. A date-only last activity counts its
// silence from its own date.
func (l Ladder) Read(last *occurredday.Moment, now time.Time, zone *time.Location) Reading {
	if last == nil {
		return Reading{Rung: Stale, NoActivity: true}
	}
	days := max(occurredday.DaysSince(*last, now, zone), 0)
	return Reading{Rung: l.rungAt(days), SilentDays: days}
}

func (l Ladder) rungAt(days int) Rung {
	switch {
	case days >= l.Stale:
		return Stale
	case days >= l.Dormant:
		return Dormant
	case days >= l.Cooling:
		return Cooling
	}
	return Active
}

// firstDay is the silent day on which r begins.
func (l Ladder) firstDay(r Rung) int {
	switch r {
	case Cooling:
		return l.Cooling
	case Dormant:
		return l.Dormant
	case Stale:
		return l.Stale
	}
	return 0
}

// next is the rung after r on the silence ladder, and false for the last one.
func next(r Rung) (Rung, bool) {
	rungs := silenceRungs()
	for i, rung := range rungs[:len(rungs)-1] {
		if rung == r {
			return rungs[i+1], true
		}
	}
	return "", false
}

// Window is ReadAccount turned into bounds on last_activity_at, for a list
// filter. Each bound is the start of a day so many days before today, in the
// installation zone. A row is on the rung when it is at or after the From day
// and before the Before day. A nil bound is open. IncludesNone says an account
// with no activity is on the rung too, when its creation is inside the
// NoneCreated bounds, read the same way. OnlyNone admits no account with activity.
type Window struct {
	FromDaysBack, BeforeDaysBack                       *int
	IncludesNone, OnlyNone                             bool
	NoneCreatedFromDaysBack, NoneCreatedBeforeDaysBack *int
}

// DateStartLead bounds how many days after its date's start a date-only clock
// is stored. Far east of UTC its noon UTC is a day and a few hours later.
const DateStartLead = 2

// Loosened is the window with its later bound moved DateStartLead days later.
// Every clock the window admits on its date's start is inside it as stored, so
// it can be an indexed range on the column.
func (w Window) Loosened() Window {
	if w.BeforeDaysBack != nil {
		w.BeforeDaysBack = new(*w.BeforeDaysBack - DateStartLead)
	}
	return w
}

// WindowOf answers the window of rung r. A last activity dated d days before
// today is silent d days. So a rung that begins on silent day n takes the day
// n days back and earlier, and stops where day n-1 back starts.
// An account with no activity created d days back is new while d is under the
// first day of the ladder, the same count ReadAccount makes.
func (l Ladder) WindowOf(r Rung) Window {
	youngest := l.Cooling - 1
	if r == New {
		return Window{IncludesNone: true, OnlyNone: true, NoneCreatedFromDaysBack: &youngest}
	}
	out := Window{IncludesNone: r == Stale}
	if r == Stale {
		out.NoneCreatedBeforeDaysBack = &youngest
	}
	if r != Active {
		out.BeforeDaysBack = new(l.firstDay(r) - 1)
	}
	if after, ok := next(r); ok {
		out.FromDaysBack = new(l.firstDay(after) - 1)
	}
	return out
}

// SQL is the window as a predicate on column at asOf, cut in the installation
// zone; created is the account's creation instant. column, created and asOf
// are SQL the caller renders, never request text.
func (w Window) SQL(column, created, asOf string) string {
	dayStart := func(daysBack int) string {
		return occurredday.DayStartSQL(fmt.Sprintf("%s - %d", occurredday.TodaySQL(asOf), daysBack))
	}
	none := []string{column + " IS NULL"}
	if w.NoneCreatedFromDaysBack != nil {
		none = append(none, created+" >= "+dayStart(*w.NoneCreatedFromDaysBack))
	}
	if w.NoneCreatedBeforeDaysBack != nil {
		none = append(none, created+" < "+dayStart(*w.NoneCreatedBeforeDaysBack))
	}
	if w.OnlyNone {
		return "(" + strings.Join(none, " AND ") + ")"
	}
	bounds := []string{"true"}
	if w.FromDaysBack != nil {
		bounds = append(bounds, column+" >= "+dayStart(*w.FromDaysBack))
	}
	if w.BeforeDaysBack != nil {
		bounds = append(bounds, column+" < "+dayStart(*w.BeforeDaysBack))
	}
	inside := "(" + strings.Join(bounds, " AND ") + ")"
	if w.IncludesNone {
		return "((" + strings.Join(none, " AND ") + ") OR " + inside + ")"
	}
	return "(" + column + " IS NOT NULL AND " + inside + ")"
}
