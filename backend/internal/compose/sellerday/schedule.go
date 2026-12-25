// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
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
	Identity   *identity.Service
	Seeded     *runner.SeededMemo
	Deals      *deals.Store
	Forecast   deals.WinChanceReader
	Activities *activities.Store
	SDRTeam    string
	ReadCheck  func(context.Context, time.Time, homereview.Input) func([]homereview.ReadProof) bool
	Review     func(context.Context, time.Time, homereview.Input) (homereview.Result, error)
	Sent       func(context.Context, time.Time) ([]attention.AwaitedReply, bool, error)
	Mail       func(context.Context, time.Time, attention.WaitingFor) ([]activities.WaitingReply, map[ids.UUID]commonapi.EmailSummary, bool, error)
	// NotRight answers, by deal, the reason the reader called its advice not
	// right, while the row still gives that advice.
	NotRight func(context.Context, pgx.Tx, ids.UUID, time.Time, []ids.UUID) (map[ids.UUID]Dismissal, error)
}

// Seed schedules ordinary updates during working hours and restores missing reviews even on days off.
func (s Scheduler) Seed(ctx context.Context, now time.Time) error {
	spec := runner.HomeReviewSpec()
	grants, err := s.dueReviews(ctx, now, spec.Name)
	if err != nil {
		return err
	}
	return s.schedule(ctx, now, grants)
}

// Manual and periodic requests share the same seat key and daily ledger.
func (s Scheduler) schedule(ctx context.Context, now time.Time, grants []reviewSeat) error {
	spec := runner.HomeReviewSpec()
	var failures []error
	for _, grant := range grants {
		ref := func(local time.Time) string { return spec.TriggerRef(calendarDate(local), grant.UserID) }
		var err error
		if grant.PassportID.IsZero() {
			err = s.reserve(ctx, now, "", ref)
		} else {
			err = s.seedReview(ctx, now, grant.PassportID, ref)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s Scheduler) seedReview(ctx context.Context, now time.Time, passport ids.PassportID, ref func(time.Time) string) error {
	agent, err := s.Identity.AuthenticateAgentByID(ctx, passport)
	if err != nil {
		return err
	}
	runCtx := principal.WithActor(ctx, agent.Principal())
	var stamp reviewStamp
	var day reviewDay
	var trigger string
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
		if err = day.loadSlots(runCtx, tx, ref(day.local)); err != nil {
			return err
		}
		trigger, err = day.availableTrigger(runCtx, tx, stamp, ref)
		return err
	})
	if err != nil || day.local.IsZero() || day.busy {
		return err
	}
	// Readable advice can wait for the next slot. Only a hidden or empty
	// review can gain anything from reopening the portfolio between slots.
	if trigger == "" && stamp.readable() {
		return nil
	}
	restored, err := s.revalidate(runCtx, stamp, day, ref, trigger != "")
	if errors.Is(err, apperrors.ErrConflict) {
		return nil
	}
	if err != nil || restored || trigger == "" {
		return err
	}
	return s.reserve(runCtx, now, trigger, ref)
}

func reviewCleanupActive(ctx context.Context, tx pgx.Tx, now time.Time) (bool, error) {
	// If cleanup removed this review, wait for the burst to end
	// before spending the next hourly slot.
	var first, latest *time.Time
	if err := tx.QueryRow(ctx, `WITH changes AS (
 SELECT occurred_at,lag(occurred_at) OVER (ORDER BY occurred_at) AS prior
 FROM audit_log WHERE occurred_at>@since AND occurred_at<=@now AND action IN ('erase','anonymize','restrict')
)
SELECT max(occurred_at) FILTER (WHERE prior IS NULL OR occurred_at-prior>=@quiet::interval), max(occurred_at)
 FROM changes`, pgx.NamedArgs{"since": now.Add(-cleanupLimit - cleanupQuiet), "now": now, "quiet": cleanupQuiet}).Scan(&first, &latest); err != nil {
		return false, err
	}
	return cleanupActive(now, first, latest), nil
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
		if stamp.passport != actor.PassportID {
			return apperrors.ErrConflict
		}
		day, err = reviewDayTx(ctx, tx, ids.From[ids.UserKind](stamp.reader), now)
		if err != nil {
			return err
		}
		spec := runner.HomeReviewSpec()
		user := ids.From[ids.UserKind](stamp.reader)
		ref := func(local time.Time) string { return spec.TriggerRef(calendarDate(local), user) }
		key := ref(day.local)
		// The queued retry may belong to a different calendar date after travel.
		if strings.HasSuffix(trigger, retrySuffix) {
			day.keys(key)
			window, err := day.window(ctx, tx, ref, stamp)
			if err != nil {
				return err
			}
			day.latest, day.retry = window.latestRetry, window.latestRetry
			return nil
		}
		if err := day.loadSlots(ctx, tx, key); err != nil || day.latest != "" {
			return err
		}
		// Use today's evidence for a pending click from yesterday.
		previous := reviewDay{local: day.local}
		if err := previous.loadSlots(ctx, tx, ref(calendarDate(day.local).AddDate(0, 0, -1))); err != nil {
			return err
		}
		if previous.requestedRun(trigger) {
			day = previous
		}
		return nil
	})
	if err != nil {
		return err
	}
	if stamp.attempt.Trigger != trigger || (!day.requestedRun(trigger) && !day.admits(trigger, stamp)) {
		return apperrors.ErrConflict
	}
	return s.assess(ctx, stamp, body, day.local, day.requestedRun(trigger))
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
func (s Scheduler) revalidate(ctx context.Context, stamp reviewStamp, day reviewDay, ref func(time.Time) string, due bool) (bool, error) {
	local := day.local
	// A deadline cannot make a hidden review safe, or readable advice unsafe.
	if stamp.revision.IsZero() || (stamp.authorized() && stamp.next <= local.UnixMicro()) {
		return false, nil
	}
	const memo = "home_review:checked"
	// A real mismatch need not reload the portfolio on every tick. Check
	// again before reserving in case the change has since been undone.
	key := fmt.Sprintf("%s:%s:%d:%x:%d", stamp.passport, stamp.revision, stamp.next, stamp.access, local.Hour())
	if s.Seeded.Has(local, memo, key) && !due {
		return false, nil
	}
	candidate, err := s.savedReview(ctx, stamp, local)
	if err != nil {
		return false, err
	}
	if !stamp.matches(candidate) {
		return false, nil
	}
	input, err := s.evidence(ctx, stamp, nil, local)
	if err != nil {
		return false, err
	}
	fresh := stamp.fresh(candidate, input, local)
	visible, err := s.canRestore(ctx, stamp, candidate, input, local)
	if err != nil {
		return false, err
	}
	if !visible || (candidate.Access == stamp.access && !fresh) {
		// Retry an inaccessible record next hour, on a new access stamp or before a slot.
		s.Seeded.Add(memo, key)
		return false, nil
	}
	if candidate.Access != stamp.access {
		candidate.WinProbability = nil
		candidate.WinChance = s.reviewProbabilities(ctx, local, input.Facts)
	}
	err = s.restore(ctx, stamp, day, ref, candidate, fresh)
	// A normal shift slot can cover new work. A recovery slot is unnecessary once advice is back.
	recovered := candidate.Access != stamp.access && !day.onShift
	return err == nil && (fresh || recovered), err
}

func (stamp reviewStamp) matches(candidate publication) bool {
	return candidate.Reader == stamp.reader.String() && candidate.Revision == stamp.revision.String()
}

func (stamp reviewStamp) fresh(candidate publication, input homereview.Input, local time.Time) bool {
	return candidate.Revision == input.Revision && candidate.Next.After(local) && !candidate.Partial && !input.Partial && stamp.next > local.UnixMicro()
}

func (s Scheduler) canRestore(ctx context.Context, stamp reviewStamp, candidate publication, input homereview.Input, local time.Time) (bool, error) {
	if candidate.Access != stamp.access && candidate.Revision != input.Revision {
		if err := stamp.bindOriginalDay(&input, candidate.Result); err != nil {
			return false, err
		}
	}
	input.Prior = &candidate.Result
	if input.CanDisplay(local, s.ReadCheck(ctx, local, input)) {
		return true, nil
	}
	if !candidate.At.After(local) && selfContained(candidate.Result) && candidate.Continuity.covers(input, stamp.passport) {
		var visible bool
		err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			visible, err = candidate.Continuity.allVisible(ctx, tx, stamp.reader)
			return err
		})
		return visible, err
	}
	// Another worker can finish verification while this one reopens a record.
	return false, input.Check(ctx)
}

func (s Scheduler) savedReview(ctx context.Context, stamp reviewStamp, local time.Time) (publication, error) {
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
		return publication{}, err
	}
	// An unrelated permission change can hide a valid review. Only verification
	// may see the candidate until the current snapshot and every tool read match.
	var candidate publication
	if err := json.Unmarshal(body, &candidate); err != nil {
		return candidate, fmt.Errorf("decode saved review: %w", err)
	}
	return candidate, nil
}

func (s Scheduler) restore(ctx context.Context, stamp reviewStamp, day reviewDay, ref func(time.Time) string, candidate publication, fresh bool) error {
	local := day.local
	return s.DB.Tx(ctx, func(tx pgx.Tx) error {
		// A click during verification must win. Moving the saved deadline
		// under a running job would make its new answer look superseded.
		if err := lockReviewSeat(ctx, tx, stamp.reader); err != nil {
			return err
		}
		window, err := day.window(ctx, tx, ref, stamp)
		if err != nil {
			return err
		}
		if window.busy {
			return apperrors.ErrConflict
		}
		if candidate.Access == stamp.access {
			return stamp.confirm(ctx, tx, candidate.Result, local)
		}
		next := time.UnixMicro(stamp.next)
		if !fresh && next.After(local) {
			next = local
		}
		return stamp.publish(ctx, tx, candidate.Result, nil, local, next, candidate.Continuity)
	})
}

func (s Scheduler) assess(ctx context.Context, stamp reviewStamp, body []byte, local time.Time, requested bool) error {
	input, err := s.evidence(ctx, stamp, body, local)
	if err != nil {
		return err
	}
	// The runner bounds the whole review. The router bounds each model attempt.
	candidate, replacement := input, false
	if requested {
		candidate, replacement, err = input.Replacement(local)
		if err != nil {
			return err
		}
	}
	result, err := s.Review(ctx, local, candidate)
	if err != nil {
		return err
	}
	if !input.CanPublish(result) || (replacement && !input.CoversReplacement(result)) {
		return errors.New("review did not cover the submitted work")
	}
	// The reviewer already checked every read on reuse. Confirm its cursor
	// without replacing the original preparation time.
	if input.Prior != nil && result.Revision == input.Prior.Revision && result.At.Equal(input.Prior.At) {
		return s.DB.Tx(ctx, func(tx pgx.Tx) error {
			return stamp.confirm(ctx, tx, result, local)
		})
	}
	next := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, local.Location())
	if result.Next.After(local) && result.Next.Before(next) {
		next = result.Next
	}
	proof := displayProof(input, stamp.passport, result)
	publish := func(snapshot reviewStamp) error {
		result.WinChance = s.reviewProbabilities(ctx, local, input.Facts)
		return s.DB.Tx(ctx, func(tx pgx.Tx) error { return snapshot.publish(ctx, tx, result, input.Prior, local, next, proof) })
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
	if fresh.attempt.ID != prior.attempt.ID || fresh.attempt.Attempts != prior.attempt.Attempts || fresh.valid || fresh.reader != prior.reader || fresh.passport != prior.passport || fresh.revision != prior.revision || fresh.next != prior.next {
		return reviewStamp{}, apperrors.ErrConflict
	}
	current, err := s.evidence(ctx, fresh, nil, local)
	if err != nil {
		return reviewStamp{}, err
	}
	current.Prior = &result
	// A partial answer cannot replace a later review. It can still finish
	// its own publication if the same input and all reads pass again.
	if !result.Next.After(local) || !current.CanPublish(result) || !current.CanDisplay(local, s.ReadCheck(ctx, local, current)) {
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
