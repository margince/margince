// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"maps"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// GoalYearCountsFrom holds, per goal year, the day from which won deals count
// for that year's goal: "2027" to "2026-11-01". A year with no entry counts
// from 1 January. Progress reads it ungated, since it only decides which year a
// deal lands in. Its writes are gated like the goals.
var GoalYearCountsFrom = settings.Define[map[string]string](
	"reporting.goal_year_counts_from", "sales_target", "update", map[string]string{}, validGoalYearStarts,
).MachineryApplied()

// Definitions is reporting's share of the settings registry that the
// configuration registry does not hold.
func Definitions() []settings.Definition {
	return []settings.Definition{GoalYearCountsFrom}
}

// GoalYearStarts is the day each goal year counts from, where one is set.
type GoalYearStarts map[int]time.Time

// January1 is the day a goal year counts from when nothing is set.
func January1(year int) time.Time { return time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC) }

// CountsFrom is the day goal year `year` counts won deals from.
func (starts GoalYearStarts) CountsFrom(year int) time.Time {
	if day, ok := starts[year]; ok {
		return day
	}
	return January1(year)
}

// GoalYearWindow is the one answer to what a goal year counts: from the year's
// own start to the next year's start, in the reporting zone. A deal closed in
// the window counts for this year and no other.
func GoalYearWindow(starts GoalYearStarts, year int, zone *time.Location) commonapi.ReportingWindow {
	return commonapi.ReportingWindow{StartAt: inZone(starts.CountsFrom(year), zone), EndAt: inZone(starts.CountsFrom(year+1), zone)}
}

func inZone(day time.Time, zone *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
}

// goalYearStartError names why a day cannot start a goal year, or is nil. A
// year may start up to twelve months before 1 January and never after it.
func goalYearStartError(year int, day time.Time) error {
	switch {
	case day.After(January1(year)):
		return refuse("counts_from", "after_january", "deals can count from 1 January "+strconv.Itoa(year)+" at the latest")
	case day.Before(January1(year - 1)):
		return refuse("counts_from", "too_early", "deals can count from 1 January "+strconv.Itoa(year-1)+" at the earliest")
	}
	return nil
}

func validGoalYearStarts(raw map[string]string) error {
	_, err := parseGoalYearStarts(raw)
	return err
}

func parseGoalYearStarts(raw map[string]string) (GoalYearStarts, error) {
	out := make(GoalYearStarts, len(raw))
	for key, text := range raw {
		year, err := strconv.Atoi(key)
		if err != nil || year < minGoalYear || year > maxGoalYear {
			return nil, refuse("year", "out_of_range", "choose a year from 2000 to 2200")
		}
		day, err := time.Parse(time.DateOnly, text)
		if err != nil {
			return nil, refuse("counts_from", "invalid", "enter the day as YYYY-MM-DD")
		}
		if err := goalYearStartError(year, day); err != nil {
			return nil, err
		}
		out[year] = day
	}
	return out, nil
}

// GoalYearStarts reads the days goal years count from, inside the caller's
// transaction, so a progress reading and its goals share one snapshot. The day
// is a counting rule of the reporting readings, so it takes the read right they
// take.
func (s *Service) GoalYearStarts(ctx context.Context, tx pgx.Tx) (GoalYearStarts, error) {
	if err := auth.Require(ctx, "report_definition", principal.ActionRead); err != nil {
		return nil, err
	}
	return s.loadGoalYearStarts(ctx, tx)
}

// loadGoalYearStarts is GoalYearStarts for a caller past its own gate. Two callers
// qualify. The goal plan read shows the day beside the plan. The replay of an
// evaluation opens only under the report read right.
func (s *Service) loadGoalYearStarts(ctx context.Context, tx pgx.Tx) (GoalYearStarts, error) {
	raw, err := settings.ApplyTx(ctx, tx, GoalYearCountsFrom)
	if err != nil {
		return nil, err
	}
	return parseGoalYearStarts(raw)
}

// WithGoalYears gives the service the settings store the goal-year dates are
// written through.
func (s *Service) WithGoalYears(store *settings.Store) *Service {
	s.goalYears = store
	return s
}

// SetGoalYearCountsFrom sets the day goal year `year` counts won deals from,
// for the whole workspace. 1 January is the usual count and is kept as no entry.
// Only who may set goals for the whole workspace may set it.
func (s *Service) SetGoalYearCountsFrom(ctx context.Context, year int, day openapi_types.Date) (reportsapi.SalesGoalYear, error) {
	if year < minGoalYear || year > maxGoalYear {
		return reportsapi.SalesGoalYear{}, refuse("year", "out_of_range", "choose a year from 2000 to 2200")
	}
	if err := goalYearStartError(year, day.Time); err != nil {
		return reportsapi.SalesGoalYear{}, err
	}
	err := s.goalYears.WriteTx(ctx, func(tx pgx.Tx) error {
		if err := s.requireGoalYearEdit(ctx, tx); err != nil {
			return err
		}
		if err := settings.LockForWrite(ctx, tx, GoalYearCountsFrom.Key()); err != nil {
			return err
		}
		stored, err := settings.ApplyTx(ctx, tx, GoalYearCountsFrom)
		if err != nil {
			return err
		}
		next := maps.Clone(stored)
		if next == nil {
			next = map[string]string{}
		}
		if day.Equal(January1(year)) {
			delete(next, strconv.Itoa(year))
		} else {
			next[strconv.Itoa(year)] = day.Format(time.DateOnly)
		}
		return settings.SetTx(ctx, s.goalYears, tx, GoalYearCountsFrom, next)
	})
	if err != nil {
		return reportsapi.SalesGoalYear{}, err
	}
	return s.GetGoalYear(ctx, year)
}

func (s *Service) requireGoalYearEdit(ctx context.Context, tx pgx.Tx) error {
	allowed, err := s.mayEditGoalYear(ctx, tx)
	if err != nil {
		return err
	}
	if !allowed {
		return apperrors.ErrPermissionDenied
	}
	return nil
}

// mayEditGoalYear asks the target write rule of the workspace scope, because
// the day moves every team's figures. The route is a human's alone.
func (s *Service) mayEditGoalYear(ctx context.Context, tx pgx.Tx) (bool, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || !auth.Allows(ctx, "sales_target", principal.ActionUpdate) {
		return false, nil
	}
	return s.writeReaches(ctx, tx, commonapi.ReportingScope{Kind: reportingWorkspace})
}

// GetGoalYear reads the day a goal year counts from.
func (s *Service) GetGoalYear(ctx context.Context, year int) (reportsapi.SalesGoalYear, error) {
	if year < minGoalYear || year > maxGoalYear {
		return reportsapi.SalesGoalYear{}, refuse("year", "out_of_range", "choose a year from 2000 to 2200")
	}
	if err := auth.Require(ctx, "report_definition", principal.ActionRead); err != nil {
		return reportsapi.SalesGoalYear{}, err
	}
	var out reportsapi.SalesGoalYear
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = s.goalYearView(ctx, tx, year)
		return err
	})
	return out, err
}

func (s *Service) goalYearView(ctx context.Context, tx pgx.Tx, year int) (reportsapi.SalesGoalYear, error) {
	starts, err := s.loadGoalYearStarts(ctx, tx)
	if err != nil {
		return reportsapi.SalesGoalYear{}, err
	}
	return goalYearOf(starts, year), nil
}

func goalYearOf(starts GoalYearStarts, year int) reportsapi.SalesGoalYear {
	return reportsapi.SalesGoalYear{
		Year: year, CountsFrom: openapi_types.Date{Time: starts.CountsFrom(year)},
		Earliest: openapi_types.Date{Time: January1(year - 1)}, Latest: openapi_types.Date{Time: January1(year)},
	}
}

// maxWindowMonths is the longest interval a reading may name. A goal year can
// start twelve months before 1 January and end at the next year's start. A
// reading of one may therefore run twice as long.
const (
	maxWindowMonths     = 12
	maxGoalWindowMonths = 24
)

type goalYearReading struct{}

// ForGoalYear marks the evaluations run under the returned context as reading
// a goal year, so they admit its longer counting window.
func ForGoalYear(ctx context.Context) context.Context {
	return context.WithValue(ctx, goalYearReading{}, true)
}

func windowMonthsFor(ctx context.Context) int {
	if reading, ok := ctx.Value(goalYearReading{}).(bool); ok && reading {
		return maxGoalWindowMonths
	}
	return maxWindowMonths
}

// goalYearReplay marks the evaluation of a selection whose interval is a goal
// year's counting window as a goal-year reading. A replay such as evidence
// rebuilds the selection from the wire, which carries the window and no flag.
// So the interval itself decides the longer limit.
func (s *Service) goalYearReplay(ctx context.Context, tx pgx.Tx, selection commonapi.ReportingSelection) (context.Context, error) {
	if selection.Period != reportingCustom || selection.Interval == nil {
		return ctx, nil
	}
	calendar, err := s.calendar(ctx, tx)
	if err != nil {
		return ctx, err
	}
	zone, err := location(calendar)
	if err != nil {
		return ctx, err
	}
	starts, err := s.loadGoalYearStarts(ctx, tx)
	if err != nil {
		return ctx, err
	}
	first := selection.Interval.StartAt.In(zone).Year()
	for _, year := range []int{first, first + 1} {
		window := GoalYearWindow(starts, year, zone)
		if window.StartAt.Equal(selection.Interval.StartAt) && window.EndAt.Equal(selection.Interval.EndAt) {
			return ForGoalYear(ctx), nil
		}
	}
	return ctx, nil
}

// WindowIsEmpty reports a window with no time in it: a goal year whose next year starts
// counting on the day it does.
func WindowIsEmpty(window commonapi.ReportingWindow) bool {
	return !window.EndAt.After(window.StartAt)
}
