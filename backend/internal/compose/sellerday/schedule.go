// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/winprobability"
)

// The nightly slot and eight updates are shared across workers, retries
// and replacement passports. The queue and run ledger both enforce uniqueness.
const reviewsPerDay = 1 + 8

// Scheduler uses the seller’s own passport to read and publish their day.
type Scheduler struct {
	DB         *database.DB
	Store      *runner.Store
	Identity   *identity.Service
	Seeded     *runner.SeededMemo
	Deals      *deals.Store
	Forecast   deals.WinChanceReader
	Activities *activities.Store
	SDRTeam    string
	Reusable   func(context.Context, time.Time, homereview.Input) bool
	Review     func(context.Context, time.Time, homereview.Input) (homereview.Result, error)
	Sent       func(context.Context, time.Time) ([]attention.AwaitedReply, bool, error)
	Mail       func(context.Context, time.Time, attention.WaitingFor) ([]activities.WaitingReply, map[ids.UUID]crmcontracts.EmailSummary, bool, error)
	// NotRight answers, by deal, the reason the reader called its advice not
	// right, while the row still gives that advice.
	NotRight func(context.Context, pgx.Tx, ids.UUID, time.Time, []ids.UUID) (map[ids.UUID]string, error)
}

// Seed starts each local day once. Only a seller on shift can receive updates.
func (s Scheduler) Seed(ctx context.Context, now time.Time) error {
	spec := runner.HomeReviewSpec()
	grants, err := s.dueReviews(ctx, now, spec.Name)
	if err != nil {
		return err
	}
	var failures []error
	for _, grant := range grants {
		ref := func(local time.Time) string { return spec.TriggerRef(calendarDate(local), grant.UserID) }
		if err := s.seedReview(ctx, now, spec, grant.PassportID, ref); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s Scheduler) seedReview(ctx context.Context, now time.Time, spec runner.AgentSpec, passport ids.PassportID, ref func(time.Time) string) error {
	agent, err := s.Identity.AuthenticateAgentByID(ctx, passport)
	if err != nil {
		return err
	}
	runCtx := principal.WithActor(ctx, agent.Principal())
	var stamp reviewStamp
	var day reviewDay
	var clearing bool
	err = s.DB.Tx(runCtx, func(tx pgx.Tx) error {
		var err error
		stamp, _, err = readReviewStamp(runCtx, tx, now, false)
		if err != nil || stamp.valid || stamp.passport != passport.UUID {
			return err
		}
		day, err = reviewDayTx(runCtx, tx, agent.OnBehalfOf, now)
		if err != nil {
			return err
		}
		if err = day.loadSlots(runCtx, tx, ref(day.local)); err != nil || !stamp.revision.IsZero() || day.last == nil || day.nextTrigger() == "" {
			return err
		}
		// If cleanup removed this review, wait for the burst to end
		// before spending the next hourly slot.
		var first, latest *time.Time
		if err := tx.QueryRow(runCtx, `WITH changes AS (
 SELECT occurred_at,lag(occurred_at) OVER (ORDER BY occurred_at) AS prior
 FROM audit_log WHERE occurred_at>@since AND occurred_at<=@now AND action IN ('erase','anonymize','restrict')
)
SELECT max(occurred_at) FILTER (WHERE prior IS NULL OR occurred_at-prior>=@quiet::interval), max(occurred_at)
 FROM changes`, pgx.NamedArgs{"since": now.Add(-cleanupLimit - cleanupQuiet), "now": now, "quiet": cleanupQuiet}).Scan(&first, &latest); err != nil {
			return err
		}
		clearing = cleanupActive(now, first, latest)
		return nil
	})
	if err != nil || clearing || day.local.IsZero() {
		return err
	}
	trigger := day.nextTrigger()
	restored, err := s.revalidate(runCtx, stamp, day.local, trigger != "")
	if errors.Is(err, apperrors.ErrConflict) {
		return nil
	}
	if err != nil || restored || trigger == "" || s.Seeded.Has(now, spec.Name, trigger) {
		return err
	}
	if err := s.Store.EnqueueJob(ctx, spec.Name, trigger, &passport, now); err != nil {
		return err
	}
	s.Seeded.Add(spec.Name, trigger)
	return nil
}

type reviewDay struct {
	local    time.Time
	onShift  bool
	triggers []string
	used     int
	last     *time.Time
}

func reviewDayTx(ctx context.Context, tx pgx.Tx, user ids.UserID, now time.Time) (reviewDay, error) {
	hours, _, err := identity.WorkingHoursOf(ctx, tx, user)
	if err != nil {
		return reviewDay{}, err
	}
	local, active, err := inReviewWindow(hours, now)
	if err != nil {
		return reviewDay{}, err
	}
	return reviewDay{local: local, onShift: active}, nil
}

func (d *reviewDay) loadSlots(ctx context.Context, tx pgx.Tx, key string) error {
	d.triggers = dayTriggers(key)
	// The highest reservation closes all earlier slots, even on failure.
	return tx.QueryRow(ctx, `SELECT coalesce(max(array_position($2::text[],trigger_ref)),0),max(due_at)
 FROM runner_job WHERE agent_spec=$1 AND trigger_ref=ANY($2::text[])`, runner.HomeReviewSpec().Name, d.triggers).Scan(&d.used, &d.last)
}

// TriggerRef normalizes to UTC. Keep the seller's calendar date.
func calendarDate(local time.Time) time.Time {
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

func dayTriggers(key string) []string {
	triggers := make([]string, reviewsPerDay)
	for i := range triggers {
		triggers[i] = key + "/" + strconv.Itoa(i)
	}
	return triggers
}

func (d reviewDay) nextTrigger() string {
	if d.used == 0 && d.onShift {
		return d.triggers[1]
	}
	if d.used >= len(d.triggers) {
		return ""
	}
	// Missed ticks do not cause a catch-up burst. An elapsed hour also
	// works across the repeated and missing hours at a DST boundary.
	if d.used != 0 && (!d.onShift || d.last == nil || d.local.Sub(*d.last) < time.Hour) {
		return ""
	}
	return d.triggers[d.used]
}

const (
	cleanupLimit = 10 * time.Minute
	cleanupQuiet = 2 * time.Minute
)

// Allow two quiet minutes after a cleanup, but never wait through a continuous stream.
func cleanupActive(now time.Time, first, latest *time.Time) bool {
	return first != nil && latest != nil && now.Sub(*latest) < cleanupQuiet && now.Sub(*first) < cleanupLimit
}

func (d reviewDay) current(trigger string) bool {
	if d.last == nil || d.used == 0 || d.used > len(d.triggers) || d.triggers[d.used-1] != trigger {
		return false
	}
	return d.last.In(d.local.Location()).Format(time.DateOnly) == d.local.Format(time.DateOnly) && (d.used > 1) == d.onShift
}

func inReviewWindow(hours identity.WorkingHours, now time.Time) (time.Time, bool, error) {
	loc, err := hours.Location()
	if err != nil {
		return time.Time{}, false, err
	}
	local := now.In(loc)
	minute := local.Hour()*60 + local.Minute()
	day := (int(local.Weekday())+6)%7 + 1
	return local, hours.Works(day) && minute >= hours.StartMinute && minute < hours.EndMinute, nil
}

// Run admits only the latest reservation on the seller's local calendar.
func (s Scheduler) Run(ctx context.Context, trigger string, now time.Time) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.ActsAsItsUser() {
		return apperrors.ErrPermissionDenied
	}
	var stamp reviewStamp
	var body []byte
	var day reviewDay
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		stamp, body, err = readReviewStamp(ctx, tx, now, true)
		if err != nil {
			return err
		}
		if stamp.valid || stamp.passport != actor.PassportID {
			return apperrors.ErrConflict
		}
		day, err = reviewDayTx(ctx, tx, ids.From[ids.UserKind](stamp.reader), now)
		if err != nil {
			return err
		}
		key := runner.HomeReviewSpec().TriggerRef(calendarDate(day.local), ids.From[ids.UserKind](stamp.reader))
		return day.loadSlots(ctx, tx, key)
	})
	if err != nil {
		return err
	}
	if !day.current(trigger) {
		return apperrors.ErrConflict
	}
	return s.assess(ctx, stamp, body, day.local)
}

func (s Scheduler) evidence(ctx context.Context, stamp reviewStamp, body []byte, local time.Time) (homereview.Input, error) {
	var input homereview.Input
	mail, err := s.reviewMail(ctx, stamp.reader, local)
	if err != nil {
		return input, err
	}
	err = s.DB.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		input, err = s.reviewInput(ctx, tx, stamp.reader, local)
		return err
	})
	if err != nil {
		return input, err
	}
	mail.include(&input)
	if err := bindReview(&input, stamp, local, body); err != nil {
		return input, err
	}
	input.Check = func(ctx context.Context) error {
		return s.DB.Tx(ctx, func(tx pgx.Tx) error { return stamp.check(ctx, tx, local) })
	}
	return input, nil
}

// A counter can change for an unrelated seller. Verify the whole authorized
// input before spending a slot, including when the hourly budget is exhausted.
func (s Scheduler) revalidate(ctx context.Context, stamp reviewStamp, local time.Time, due bool) (bool, error) {
	if stamp.revision.IsZero() || stamp.next <= local.UnixMicro() {
		return false, nil
	}
	const memo = "home_review:checked"
	// A real mismatch need not reload the portfolio on every tick. Check
	// again before reserving in case the change has since been undone.
	key := fmt.Sprintf("%s:%s:%d:%x", stamp.passport, stamp.revision, stamp.next, stamp.access)
	if s.Seeded.Has(local, memo, key) && !due {
		return false, nil
	}
	var body []byte
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		current, prior, err := readReviewStamp(ctx, tx, local, true)
		if err != nil {
			return err
		}
		if current != stamp {
			return apperrors.ErrConflict
		}
		body = prior
		return nil
	})
	if err != nil {
		return false, err
	}
	input, err := s.evidence(ctx, stamp, nil, local)
	if err != nil {
		return false, err
	}
	// An unrelated permission change can hide a valid review. Only verification
	// may see the candidate until the current snapshot and every tool read match.
	var candidate publication
	if err := json.Unmarshal(body, &candidate); err != nil {
		return false, fmt.Errorf("decode saved review: %w", err)
	}
	input.Prior = &candidate.Result
	if !s.Reusable(ctx, local, input) {
		// Another worker can finish verification while this one reopens a record.
		if err := input.Check(ctx); err != nil {
			return false, err
		}
		// A failed record read can recover before the next model slot.
		if !input.Prior.UsedTools || input.Revision != input.Prior.Revision {
			s.Seeded.Add(memo, key)
		}
		return false, nil
	}
	if candidate.Access == stamp.access {
		err = s.DB.Tx(ctx, func(tx pgx.Tx) error { return stamp.confirm(ctx, tx, candidate.Result, local) })
		return err == nil, err
	}
	candidate.WinProbability = nil
	candidate.WinChance = s.reviewProbabilities(ctx, local, input.Facts)
	err = s.DB.Tx(ctx, func(tx pgx.Tx) error {
		return stamp.publish(ctx, tx, *input.Prior, local, time.UnixMicro(stamp.next))
	})
	return err == nil, err
}

func (s Scheduler) assess(ctx context.Context, stamp reviewStamp, body []byte, local time.Time) error {
	input, err := s.evidence(ctx, stamp, body, local)
	if err != nil {
		return err
	}
	result, err := s.Review(ctx, local, input)
	if err != nil {
		return err
	}
	if !input.CanPublish(result) {
		return errors.New("review did not cover the submitted work")
	}
	next := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, local.Location())
	if result.Next.After(local) && result.Next.Before(next) {
		next = result.Next
	}
	publish := func(snapshot reviewStamp) error {
		result.WinChance = s.reviewProbabilities(ctx, local, input.Facts)
		return s.DB.Tx(ctx, func(tx pgx.Tx) error { return snapshot.publish(ctx, tx, result, local, next) })
	}
	if err := publish(stamp); !errors.Is(err, apperrors.ErrConflict) {
		return err
	}
	// A cleanup can finish while the model answers. Never repeat inference
	// or transplant advice across a grant change to settle that race.
	fresh, err := s.verifyAfterChange(ctx, stamp, local, result)
	if err != nil {
		return err
	}
	return publish(fresh)
}

func (s Scheduler) verifyAfterChange(ctx context.Context, prior reviewStamp, local time.Time, result homereview.Result) (reviewStamp, error) {
	var fresh reviewStamp
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		fresh, _, err = readReviewStamp(ctx, tx, local, false)
		return err
	})
	if err != nil {
		return reviewStamp{}, err
	}
	if fresh.valid || fresh.reader != prior.reader || fresh.passport != prior.passport || fresh.revision != prior.revision || fresh.next != prior.next {
		return reviewStamp{}, apperrors.ErrConflict
	}
	current, err := s.evidence(ctx, fresh, nil, local)
	if err != nil {
		return reviewStamp{}, err
	}
	current.Prior = &result
	if !s.Reusable(ctx, local, current) {
		return reviewStamp{}, apperrors.ErrConflict
	}
	return fresh, nil
}

// Read the forecast once per review outside the model and the interactive Home request.
func (s Scheduler) reviewProbabilities(ctx context.Context, now time.Time, facts []homereview.Fact) map[string]winprobability.Chance {
	var keys []ids.UUID
	for _, f := range facts {
		if f.Kind == dealKind {
			id, err := ids.Parse(f.Record)
			if err != nil {
				slog.WarnContext(ctx, "invalid deal in review", "error", err)
				continue
			}
			keys = append(keys, id)
		}
	}
	if len(keys) == 0 || s.Forecast == nil {
		return nil
	}
	var result map[string]winprobability.Chance
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		resolved, err := s.Forecast(ctx, tx, now, keys)
		if err != nil {
			return err
		}
		result = make(map[string]winprobability.Chance, len(resolved))
		for id, chance := range resolved {
			result[id.String()] = chance
		}
		return nil
	})
	if err != nil {
		slog.WarnContext(ctx, "forecast unavailable for Home review", "error", err)
		return nil
	}
	return result
}
