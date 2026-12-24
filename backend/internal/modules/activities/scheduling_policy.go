// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func (s *Store) strictHours(ctx context.Context, host ids.UserID) (WorkingHours, error) {
	if s.workingHours == nil {
		return WorkingHours{}, apperrors.ErrPermissionDenied
	}
	hours, err := s.workingHours(ctx, host)
	if err != nil {
		return hours, err
	}
	if hours.Location == nil {
		return hours, errors.New("scheduling: host time zone unavailable")
	}
	return hours, nil
}

// calendarBusy reads the host's calendars. exclude names the host's own event
// on the booking calendar, which holds no time against its own move.
func (s *Store) calendarBusy(ctx context.Context, host ids.UserID, p activitiesapi.SchedulingProfile, from, to time.Time, exclude string) ([]slot, error) {
	return s.providerBusy(ctx, host, p, from, to, func(calendar string, interval connector.CalendarInterval) bool {
		return exclude != "" && calendar == p.CalendarId && interval.EventID == exclude
	})
}

// providerBusy reads busy time from every calendar the settings name, padded
// by their buffer. skip leaves out the one event a move must not count.
func (s *Store) providerBusy(ctx context.Context, host ids.UserID, p activitiesapi.SchedulingProfile, from, to time.Time, skip func(calendar string, interval connector.CalendarInterval) bool) ([]slot, error) {
	if s.calendar == nil {
		return nil, apperrors.ErrPermissionDenied
	}
	calendars := []string{p.CalendarId}
	if p.BlockingCalendars != nil {
		calendars = append(calendars, (*p.BlockingCalendars)...)
	}
	seen := map[string]bool{}
	busy := []slot{}
	buffer := time.Duration(p.BufferMinutes) * time.Minute
	for _, calendar := range calendars {
		if seen[calendar] {
			continue
		}
		seen[calendar] = true
		intervals, err := s.calendar.Busy(ctx, host, string(p.Provider), calendar, from.Add(-buffer), to.Add(buffer))
		if err != nil {
			return nil, calendarReadFailure(ctx, host, string(p.Provider), calendar, err)
		}
		for _, interval := range intervals {
			if skip(calendar, interval) {
				continue
			}
			occupied, err := connector.CalendarOccupancy(interval.Start, interval.End)
			if err != nil {
				return nil, calendarReadFailure(ctx, host, string(p.Provider), calendar,
					connector.NewCalendarUnavailable(calendar, "invalid_interval", err))
			}
			if !occupied {
				continue
			}
			busy = append(busy, slot{Start: interval.Start.Add(-buffer), End: interval.End.Add(buffer)})
		}
	}
	return busy, nil
}

func (s *Store) reliableBusy(ctx context.Context, host ids.UserID, p activitiesapi.SchedulingProfile, from, to time.Time, exclude ids.UUID, event string) ([]slot, error) {
	busy, err := s.calendarBusy(ctx, host, p, from, to, event)
	if err != nil {
		return nil, err
	}
	return s.withLocalBusy(ctx, host, p, from, to, exclude, busy)
}

// withLocalBusy adds the local holds of host to busy, padded by the buffer of p.
func (s *Store) withLocalBusy(ctx context.Context, host ids.UserID, p activitiesapi.SchedulingProfile, from, to time.Time, exclude ids.UUID, busy []slot) ([]slot, error) {
	buffer := time.Duration(p.BufferMinutes) * time.Minute
	err := s.tx(ctx, func(tx pgx.Tx) error {
		local, err := localMeetingSlots(ctx, tx, host, from.Add(-buffer), to.Add(buffer), exclude)
		if err != nil {
			return err
		}
		for _, interval := range local {
			busy = append(busy, slot{Start: interval.Start.Add(-buffer), End: interval.End.Add(buffer)})
		}
		return nil
	})
	return busy, err
}

// errNoCalendarToRead marks a host who has no calendar connected. The host and
// their agent are asked to connect one; a guest's door answers as a paused page.
var errNoCalendarToRead = errors.New("the host has no calendar connected")

// ReliableAvailability combines provider occupancy with pending local reservations.
func (s *Store) ReliableAvailability(ctx context.Context, host ids.UserID, from, to time.Time, duration time.Duration) ([]slot, bool, error) {
	if err := mayReadLiveCalendar(ctx, host); err != nil {
		return nil, false, err
	}
	return s.hostReliableAvailability(ctx, host, from, to, duration, nil)
}

// PageAvailability is the free time a standing booking page offers. It is the
// host's free time, cut down to the times each member of the page's team is free.
func (s *Store) PageAvailability(ctx context.Context, host ids.UserID, team []teamCalendar, from, to time.Time, duration time.Duration) ([]slot, bool, error) {
	if err := mayReadLiveCalendar(ctx, host); err != nil {
		return nil, false, err
	}
	return s.hostReliableAvailability(ctx, host, from, to, duration, team)
}

// mayReadLiveCalendar admits the host and the system principal the public page
// runs as. A team page reads its members only through that page.
func mayReadLiveCalendar(ctx context.Context, host ids.UserID) error {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || (actor.Type != principal.PrincipalSystem && actor.UserID != host.UUID) {
		return apperrors.ErrPermissionDenied
	}
	return nil
}

// calendarReadable asks calendarBlocker, the one readiness decision, and words
// the answer as a refusal. The host can connect a calendar, but only an
// operator can add a missing calendar service.
func (s *Store) calendarReadable(ctx context.Context, host ids.UserID, profile activitiesapi.SchedulingProfile) error {
	blocker, err := s.calendarBlocker(ctx, host, profile)
	if err != nil {
		return err
	}
	switch {
	case blocker == activitiesapi.SchedulingProfileBlockerNoCalendar:
		return fmt.Errorf("%w: %w", errNoCalendarToRead, errCalendarNotConnected())
	case blocker != activitiesapi.SchedulingProfileBlockerCalendarUnavailable:
		return nil
	case s.calendar == nil:
		return connector.NewCalendarUnavailable("", "no_service", nil)
	}
	return errCalendarNotConnected()
}

func (s *Store) hostReliableAvailability(ctx context.Context, host ids.UserID, from, to time.Time, duration time.Duration, team []teamCalendar) ([]slot, bool, error) {
	profile, err := s.hostSchedulingProfile(ctx, host)
	if err != nil {
		return nil, false, err
	}
	if err := s.calendarReadable(ctx, host, profile); err != nil {
		return nil, false, err
	}
	if duration <= 0 {
		duration = time.Duration(profile.DurationMinutes) * time.Minute
	}
	if duration < minSlotDuration || duration > maxSlotDuration {
		return nil, false, errAvailabilityDurationOutOfRange
	}
	if !to.After(from) || to.Sub(from) > maxAvailabilityWindow {
		return nil, false, errAvailabilityWindowTooWide
	}
	from, to, err = s.bookingWindow(profile, from, to)
	if err != nil {
		return nil, false, err
	}
	return s.freeTime(ctx, host, profile, from, to, duration, team)
}

// freeTime walks the window for the host and the team: each one's busy time
// and working hours.
func (s *Store) freeTime(ctx context.Context, host ids.UserID, profile activitiesapi.SchedulingProfile, from, to time.Time, duration time.Duration, team []teamCalendar) ([]slot, bool, error) {
	hours, err := s.strictHours(ctx, host)
	if err != nil {
		return nil, false, err
	}
	busy, err := s.reliableBusy(ctx, host, profile, from, to, ids.Nil, "")
	if err != nil {
		return nil, false, err
	}
	teamBusy, teamHours, err := s.teamOccupancy(ctx, team, profile, from, to, ids.Nil, nil)
	if err != nil {
		return nil, false, err
	}
	free, truncated := policySlots(from, to, duration, append(busy, teamBusy...), hours, teamHours...)
	return free, truncated, nil
}

func (s *Store) bookingWindow(profile activitiesapi.SchedulingProfile, from, to time.Time) (time.Time, time.Time, error) {
	now := s.now()
	earliest := now.Add(time.Duration(profile.NoticeMinutes) * time.Minute)
	latest := now.AddDate(0, 0, profile.HorizonDays)
	if !from.Before(latest) {
		return from, to, &SchedulingArgumentError{Field: "from", Code: "booking_horizon", Message: fmt.Sprintf("This date is outside the booking window. Choose a date within the next %d days.", profile.HorizonDays)} //nolint:goconst // Request field, unrelated to the email sender role.
	}
	if !earliest.Before(latest) {
		return from, to, &SchedulingArgumentError{Field: "notice_minutes", Code: "booking_limits", Message: "Booking limits leave no bookable times. Reduce minimum notice or extend the booking horizon."}
	}
	if !to.After(earliest) {
		return from, to, &SchedulingArgumentError{Field: "to", Code: "booking_notice", Message: fmt.Sprintf("This window ends before bookings are allowed. Choose a future time with at least %d minutes of notice.", profile.NoticeMinutes)}
	}
	if from.Before(earliest) {
		from = earliest
	}
	if to.After(latest) {
		to = latest
	}
	return from, to, nil
}

// policySlots walks the host's grid. A slot must also lie in each of the
// members' working hours, each read in that member's own zone.
func policySlots(from, to time.Time, duration time.Duration, busy []slot, hours WorkingHours, members ...WorkingHours) ([]slot, bool) {
	free := []slot{}
	local := from.In(hours.Location)
	cursor := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute()/15*15, 0, 0, hours.Location)
	if cursor.Before(from) {
		cursor = cursor.Add(15 * time.Minute)
	}
	for ; !cursor.Add(duration).After(to); cursor = cursor.Add(15 * time.Minute) {
		candidate := slot{Start: cursor.UTC(), End: cursor.Add(duration).UTC()}
		if !hours.covers(candidate.Start, candidate.End) || !allCover(members, candidate) || overlapsAny(candidate, busy) {
			continue
		}
		free = append(free, candidate)
		if len(free) > maxProposedSlots {
			return free[:maxProposedSlots], true
		}
	}
	return free, false
}

func (s *Store) validateInvitationTime(ctx context.Context, host ids.UserID, start, end time.Time) (activitiesapi.SchedulingProfile, error) {
	profile, err := s.hostSchedulingProfile(ctx, host)
	if err != nil {
		return profile, err
	}
	if err := s.validateBookingCalendars(ctx, host, &profile); err != nil {
		return profile, err
	}
	if err := s.validatePolicyTime(ctx, host, profile, start, end); err != nil {
		return profile, err
	}

	busy, err := s.calendarBusy(ctx, host, profile, start, end, "")
	if err != nil {
		return profile, err
	}
	if overlapsAny(slot{Start: start, End: end}, busy) {
		return profile, &SlotTakenError{Start: start}
	}
	return profile, nil
}

func (s *Store) validatePolicyTime(ctx context.Context, host ids.UserID, profile activitiesapi.SchedulingProfile, start, end time.Time) error {
	hours, err := s.strictHours(ctx, host)
	if err != nil {
		return err
	}
	duration := end.Sub(start)
	now := s.now()
	if duration < minSlotDuration || duration > maxSlotDuration || start.Before(now.Add(time.Duration(profile.NoticeMinutes)*time.Minute)) ||
		end.After(now.AddDate(0, 0, profile.HorizonDays)) || !hours.covers(start, end) {
		return &SchedulingArgumentError{Field: fieldStart, Code: codeOutsideAvailability, Message: "Choose a future time within the host's bookable hours and notice period"}
	}
	if s.calendar == nil {
		return apperrors.ErrPermissionDenied
	}
	return unconnectedAsRefusal(s.calendar.Check(ctx, host, string(profile.Provider)))
}

// Graph all-day responses can retain midnight wall dates despite a UTC preference.
// Converted instants with a non-midnight boundary already carry their offset.
func validateActivityDuration(seconds *int) error {
	if seconds != nil && (*seconds < 0 || *seconds > 31*24*60*60) {
		return &SchedulingArgumentError{Field: fieldDurationSeconds, Code: "out_of_range", Message: "Duration must be between zero and 31 days"}
	}
	return nil
}

func allCover(members []WorkingHours, candidate slot) bool {
	for _, hours := range members {
		if !hours.covers(candidate.Start, candidate.End) {
			return false
		}
	}
	return true
}
