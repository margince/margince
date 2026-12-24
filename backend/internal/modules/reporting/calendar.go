// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/reportperiod"
)

func location(calendar Calendar) (*time.Location, error) {
	if calendar.FiscalStartMonth < 1 || calendar.FiscalStartMonth > 12 {
		return nil, invalid("reporting fiscal calendar is unavailable")
	}
	zone, err := time.LoadLocation(calendar.Timezone)
	if err != nil {
		return nil, invalid("reporting timezone is unavailable")
	}
	return zone, nil
}

// Interval resolves relative periods in the installation calendar.
func Interval(selection commonapi.ReportingSelection, calendar Calendar, at time.Time) (commonapi.ReportingWindow, error) {
	return intervalWithin(selection, calendar, at, maxWindowMonths)
}

// IntervalFor is Interval for the evaluation running under ctx, which may be a
// goal-year reading and then admits the longer window a goal year counts.
func IntervalFor(ctx context.Context, selection commonapi.ReportingSelection, calendar Calendar, at time.Time) (commonapi.ReportingWindow, error) {
	return intervalWithin(selection, calendar, at, windowMonthsFor(ctx))
}

func intervalWithin(selection commonapi.ReportingSelection, calendar Calendar, at time.Time, months int) (commonapi.ReportingWindow, error) {
	zone, err := location(calendar)
	if err != nil {
		return commonapi.ReportingWindow{}, err
	}
	day := at.In(zone)
	start := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, zone)
	end := at
	switch selection.Period {
	case reportingThisMonth:
	case "last_month":
		end = start
		start = start.AddDate(0, -1, 0)
	case reportingThisWeek:
		start = reportperiod.WeekStart(at, zone)
		// At Monday midnight the week holds no time yet. The answer says so
		// with an empty interval rather than a made-up first second.
		if !at.After(start) {
			return commonapi.ReportingWindow{StartAt: start, EndAt: start}, nil
		}
	case "last_week":
		monday := reportperiod.WeekStart(at, zone)
		start, end = monday.AddDate(0, 0, -7), monday
	case reportingThisQuarter:
		start = quarterStart(day, calendar.FiscalStartMonth)
	case reportingLastQuarter:
		end = quarterStart(day, calendar.FiscalStartMonth)
		start = end.AddDate(0, -3, 0)
	case reportingLastYear:
		end = fiscalPeriodStart(reportperiod.GrainYear, day, calendar.FiscalStartMonth)
		start = end.AddDate(-1, 0, 0)
	case reportingCustom:
		if selection.Interval == nil {
			return commonapi.ReportingWindow{}, intervalError{intervalMissing, "choose the reporting interval"}
		}
		start, end = selection.Interval.StartAt.In(zone), selection.Interval.EndAt.In(zone)
	default:
		return commonapi.ReportingWindow{}, invalid("choose a supported reporting period: this_week, last_week, this_month, last_month, this_quarter, last_quarter, last_year or custom")
	}
	return checkedInterval(start, end, at, months)
}

// checkedInterval refuses a window that is empty, longer than months or past
// the cutoff, and stops one still running at the cutoff.
func checkedInterval(start, end, at time.Time, months int) (commonapi.ReportingWindow, error) {
	if !end.After(start) {
		return commonapi.ReportingWindow{}, intervalError{intervalEndBeforeStart, "choose an end date after the start date"}
	}
	if end.After(start.AddDate(0, months, 0)) {
		return commonapi.ReportingWindow{}, intervalError{intervalLongerThanAYear, "choose an interval of no more than " + monthsInWords(months)}
	}
	if !start.Before(at) {
		return commonapi.ReportingWindow{}, intervalError{intervalAfterCutoff, "choose a start date before the reporting cutoff"}
	}
	if end.After(at) {
		end = at
	}
	return commonapi.ReportingWindow{StartAt: start, EndAt: end}, nil
}

// monthsInWords words a longest interval; twelve months is the one a client sees.
func monthsInWords(months int) string {
	if months == maxWindowMonths {
		return "twelve months"
	}
	return strconv.Itoa(months) + " months"
}

// quarterStart is the first instant of day's fiscal quarter.
func quarterStart(day time.Time, fiscalStart int) time.Time {
	return fiscalPeriodStart(reportperiod.GrainQuarter, day, fiscalStart)
}

// fiscalPeriodStart is the first instant of day's fiscal period of grain. Its
// callers validate fiscalStart through location, which is all Containing refuses.
func fiscalPeriodStart(grain reportperiod.Grain, day time.Time, fiscalStart int) time.Time {
	start, _, _ := reportperiod.Containing(grain, day, day.Location(), fiscalStart)
	return start
}

// Horizon is the whole period a selection names. Interval stops at the
// cutoff, so a current week, month or quarter runs on here to its own end.
func Horizon(selection commonapi.ReportingSelection, calendar Calendar, interval commonapi.ReportingWindow) (commonapi.ReportingWindow, error) {
	zone, err := location(calendar)
	if err != nil {
		return commonapi.ReportingWindow{}, err
	}
	start := interval.StartAt.In(zone)
	out := commonapi.ReportingWindow{StartAt: start, EndAt: interval.EndAt}
	switch selection.Period {
	case reportingThisWeek:
		out.EndAt = start.AddDate(0, 0, 7)
	case reportingThisMonth:
		out.EndAt = start.AddDate(0, 1, 0)
	case reportingThisQuarter:
		out.EndAt = start.AddDate(0, 3, 0)
	case reportingCustom:
		if selection.Interval != nil {
			out.EndAt = selection.Interval.EndAt.In(zone)
		}
	}
	return out, nil
}

// TargetWindow uses the complete containing period for target attainment.
func TargetWindow(interval commonapi.ReportingWindow, basis string, calendar Calendar) (commonapi.ReportingWindow, error) {
	zone, err := location(calendar)
	if err != nil {
		return commonapi.ReportingWindow{}, err
	}
	// The containing period holds the interval's last instant; an empty
	// interval has none, so its start stands in.
	last := interval.EndAt
	if last.After(interval.StartAt) {
		last = last.Add(-time.Nanosecond)
	}
	day := last.In(zone)
	start := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, zone)
	months := 1
	switch basis {
	case "month":
	case reportingFiscalQuarter:
		start = quarterStart(day, calendar.FiscalStartMonth)
		months = 3
	default:
		return commonapi.ReportingWindow{}, invalid("choose target_basis month or fiscal_quarter; it is required even when you read no target")
	}
	return commonapi.ReportingWindow{StartAt: start, EndAt: start.AddDate(0, months, 0)}, nil
}

// NextDue resolves local run times across DST gaps and repeated hours.
func NextDue(rule reportsapi.ReportingScheduleInput, timezone string, after time.Time) (time.Time, error) {
	zone, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, invalid("choose a valid reporting timezone")
	}
	minutes, err := scheduleMinutes(rule)
	if err != nil {
		return time.Time{}, err
	}
	local := after.In(zone)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	for i := range 63 {
		candidateDay := day.AddDate(0, 0, i)
		if !scheduledDay(rule, candidateDay) {
			continue
		}
		candidate := localRunTime(candidateDay, minutes)
		if candidate.After(after) {
			return candidate, nil
		}
	}
	return time.Time{}, invalid("the schedule has no next run")
}

func scheduleMinutes(rule reportsapi.ReportingScheduleInput) (int, error) {
	if rule.Day < 1 || (rule.Frequency == reportingWeekly && rule.Day > 7) || rule.Day > 31 {
		return 0, refuse("day", "out_of_range", "choose a valid run day")
	}
	if rule.Frequency != reportingWeekly && rule.Frequency != "monthly" {
		return 0, refuse("frequency", "invalid", "choose weekly or monthly")
	}
	return reportingClockMinutes(rule.LocalTime)
}

func scheduledDay(rule reportsapi.ReportingScheduleInput, day time.Time) bool {
	if rule.Frequency == reportingWeekly {
		return (int(day.Weekday())+6)%7+1 == rule.Day
	}
	last := time.Date(day.Year(), day.Month()+1, 0, 0, 0, 0, 0, day.Location()).Day()
	return day.Day() == min(rule.Day, last)
}

// Walking instants selects the first repeated clock time and the next valid
// minute after a DST gap; time.Date alone does not promise either policy.
func localRunTime(day time.Time, minute int) time.Time {
	for instant := day; instant.Before(day.AddDate(0, 0, 1)); instant = instant.Add(time.Minute) {
		local := instant.In(day.Location())
		if local.Hour()*60+local.Minute() >= minute {
			return instant
		}
	}
	return day.AddDate(0, 0, 1)
}

func invalid(message string) error {
	return fmt.Errorf("%s: %w", message, apperrors.ErrInvalidArgument)
}

func reportingClockMinutes(localTime string) (int, error) {
	clock := strings.Split(localTime, ":")
	if len(clock) != 2 || len(clock[0]) != 2 || len(clock[1]) != 2 {
		return 0, refuse("local_time", "invalid", "enter a time as HH:MM")
	}
	hour, err := strconv.Atoi(clock[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, refuse("local_time", "invalid", "enter a valid hour")
	}
	minute, err := strconv.Atoi(clock[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, refuse("local_time", "invalid", "enter a valid minute")
	}
	return hour*60 + minute, nil
}
