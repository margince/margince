// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type reviewDay struct {
	reader        ids.UUID
	hours         identity.WorkingHours
	preferred     string
	latest        string
	retry         string
	recovery      []string
	lastSucceeded bool
	local         time.Time
	onShift       bool
	triggers      []string
	manualHours   []string
	used          int
	last          *time.Time
	extras        []string
	requested     int
	lastRequest   *time.Time
	busy          bool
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
	return reviewDay{reader: user.UUID, hours: hours, local: local, onShift: active}, nil
}

func (d *reviewDay) keys(key string) {
	d.retry = key + retrySuffix
	d.triggers = dayTriggers(key)
	d.manualHours = dayTriggers(key + "/manual")
	d.extras = []string{key + "/refresh/1", key + "/refresh/2", key + "/refresh/3"}
	d.recovery = []string{key + "/recover/1", key + "/recover/2"}
}

const reviewBusySQL = `status='queued' OR (status='running' AND (due_at>@cutoff OR EXISTS (SELECT FROM agent_run ar WHERE ar.trigger_ref=runner_job.trigger_ref AND ar.status='running' AND ar.created_at>@cutoff)))`

func (d *reviewDay) loadSlots(ctx context.Context, tx pgx.Tx, key string) error {
	d.keys(key)
	extra := slices.Concat(d.extras, d.recovery)
	return tx.QueryRow(ctx, `SELECT coalesce(max(coalesce(array_position(@regular::text[],trigger_ref),array_position(@manual::text[],trigger_ref))),0),
 max(due_at) FILTER (WHERE trigger_ref=ANY(@regular::text[]) OR trigger_ref=ANY(@manual::text[])),
 count(*) FILTER (WHERE trigger_ref=ANY(@extra::text[])),
 coalesce((array_agg(trigger_ref ORDER BY due_at DESC,trigger_ref))[1],''),
 max(due_at) FILTER (WHERE trigger_ref=ANY(@extra::text[]) OR trigger_ref=@retry),
 coalesce((array_agg(status='done' AND EXISTS (SELECT FROM agent_run ar WHERE ar.trigger_ref=runner_job.trigger_ref AND ar.status='completed') ORDER BY due_at DESC,trigger_ref))[1],false),
 coalesce(bool_or(`+reviewBusySQL+`),false),
 coalesce((SELECT CASE WHEN preferences->(@field::text)->>'version'='1' THEN preferences->(@field::text)->>'value' ELSE 'unavailable' END
 FROM home_layout WHERE user_id=@reader AND preferences ? @field),'')
 FROM runner_job WHERE agent_spec=@agentSpec AND trigger_ref=ANY(@refs::text[])`, pgx.NamedArgs{
		"field": ReviewTimeKey, adviceReaderArg: d.reader, "regular": d.triggers, "manual": d.manualHours, "extra": extra, "retry": d.retry, "refs": append(slices.Concat(d.triggers, d.manualHours, extra), d.retry),
		"agentSpec": runner.HomeReviewSpec().Name, "cutoff": d.local.Add(-15 * time.Minute),
	}).Scan(&d.used, &d.last, &d.requested, &d.latest, &d.lastRequest, &d.lastSucceeded, &d.busy, &d.preferred)
}

const refreshCooldown = 10 * time.Minute
const retrySuffix = "/superseded"

// RefreshLimit uses the reader's next local midnight, including a short or long day.
type RefreshLimit struct {
	Daily      bool
	RetryAfter time.Duration
}

func (e *RefreshLimit) Error() string { return apperrors.ErrConflict.Error() }
func (e *RefreshLimit) Unwrap() error { return apperrors.ErrConflict }

func (d reviewDay) midnight() time.Time {
	return storekit.StartOfNextDay(d.local, d.local.Location())
}

// Once the last hourly slot is spent, a hidden review cannot wait for another shift.
func (d reviewDay) canRecover(stamp reviewStamp) bool {
	return stamp.revision.IsZero() || ((!d.onShift || d.used >= len(d.triggers)) && !stamp.authorized())
}

// Only an available slot can bypass the evidence memo. The locked reservation
// checks the ledger again because a click may spend that slot during verification.
func (d *reviewDay) availableTrigger(ctx context.Context, tx pgx.Tx, stamp reviewStamp, ref func(time.Time) string, manual bool) (string, error) {
	if err := d.loadSlots(ctx, tx, ref(d.local)); err != nil || d.busy {
		return "", err
	}
	var trigger string
	var err error
	if manual {
		trigger, err = d.manual(stamp)
		if err != nil {
			return "", err
		}
	} else {
		trigger = d.automatic(stamp)
		if trigger == "" && stamp.readable() {
			return "", nil
		}
	}
	window, err := d.window(ctx, tx, ref, stamp)
	if err != nil || window.busy {
		d.busy = window.busy
		return "", err
	}
	trigger, err = window.allowedTrigger(d.local, trigger, d.retry, manual)
	if err != nil || manual || trigger == "" {
		return trigger, err
	}
	if clearing, err := d.reviewCleanupActive(ctx, tx, stamp, trigger); err != nil || clearing {
		return "", err
	}
	return trigger, nil
}

func (d reviewDay) automatic(stamp reviewStamp) string {
	if d.lastRequest != nil && d.local.Sub(*d.lastRequest) < refreshCooldown {
		return ""
	}
	if d.deferDaily(stamp) {
		return ""
	}
	if regular := d.nextTrigger(); regular != "" {
		return regular
	}
	// An outage should use the usual hourly retries while on shift.
	if !d.lastSucceeded && (d.onShift || d.last == nil || d.local.Sub(*d.last) < time.Hour) {
		return ""
	}
	// Reserve the last extra attempt for a human. A stale but readable
	// publication waits for normal hours, even after a failed update.
	if !d.canRecover(stamp) || d.last == nil || d.local.Sub(*d.last) < refreshCooldown {
		return ""
	}
	if d.requested < len(d.recovery) {
		return d.recovery[d.requested]
	}
	// Recover a lost publication from the remaining hours, never loop
	// through them after a provider failure.
	if d.lastSucceeded && !d.onShift && d.used < len(d.triggers) && !d.local.Before(d.nextHour(time.Hour)) {
		return d.triggers[d.used]
	}
	return ""
}

func (d reviewDay) nextHour(extraWait time.Duration) time.Time {
	var next time.Time
	if d.last != nil {
		next = d.last.Add(time.Hour)
	}
	if d.lastRequest != nil && d.lastRequest.Add(extraWait).After(next) {
		next = d.lastRequest.Add(extraWait)
	}
	return next
}

// When there is nothing safe to show, a reader can spend the next unused
// hour instead of waiting for tomorrow. Both keys spend the same hour.
func (d reviewDay) manual(stamp reviewStamp) (string, error) {
	midnight := d.midnight()
	if d.requested < len(d.extras) {
		if d.lastRequest == nil || d.local.Sub(*d.lastRequest) >= refreshCooldown {
			return d.extras[d.requested], nil
		}
		wait := min(refreshCooldown-d.local.Sub(*d.lastRequest), midnight.Sub(d.local))
		return "", &RefreshLimit{RetryAfter: wait}
	}
	next := d.nextHour(refreshCooldown)
	if stamp.readable() || d.used >= len(d.triggers) || !next.Before(midnight) {
		return "", &RefreshLimit{Daily: true, RetryAfter: midnight.Sub(d.local)}
	}
	if next.After(d.local) {
		return "", &RefreshLimit{RetryAfter: next.Sub(d.local)}
	}
	return d.manualHours[d.nextIndex()], nil
}

// Refresh may only spend the signed-in reader's existing grant.
func (s Scheduler) Refresh(ctx context.Context, now time.Time) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || auth.RequireHuman(ctx) != nil {
		return apperrors.ErrPermissionDenied
	}
	return s.schedule(ctx, now, []reviewSeat{{UserID: ids.From[ids.UserKind](actor.UserID)}})
}

func lockReviewSeat(ctx context.Context, tx pgx.Tx, reader ids.UUID) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(@lockKey,0))`, pgx.NamedArgs{"lockKey": "home_review:" + reader.String()})
	return err
}

// The button and a scheduled tick can choose different keys. Serialize the
// final check per reader, without holding a lock while verifying evidence.
func (s Scheduler) reserve(ctx context.Context, now time.Time, automatic string, ref func(time.Time) string) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	spec := runner.HomeReviewSpec()
	return s.DB.Tx(ctx, func(tx pgx.Tx) error {
		if err := lockReviewSeat(ctx, tx, actor.UserID); err != nil {
			return err
		}
		stamp, _, err := readReviewStamp(ctx, tx, now, false)
		if err != nil {
			return err
		}
		if stamp.passport.IsZero() {
			return apperrors.ErrPermissionDenied
		}
		user := ids.From[ids.UserKind](stamp.reader)
		day, err := reviewDayTx(ctx, tx, user, now)
		if err != nil {
			return err
		}
		manual := automatic == ""
		if !manual && (stamp.valid || stamp.passport != actor.PassportID) {
			return nil
		}
		trigger, err := day.availableTrigger(ctx, tx, stamp, ref, manual)
		if err != nil || trigger == "" || !manual && trigger != automatic {
			return err
		}
		passport := ids.From[ids.PassportKind](stamp.passport)
		return runner.EnqueueJobTx(ctx, tx, spec.Name, trigger, &passport, now)
	})
}

type reviewWindow struct {
	latestRetry    string
	limit, retryAt time.Time
	busy           bool
}

// A zone change must not refill either allowance. The retry belongs to the
// latest failed publication, across every local date in the rolling window.
func (d reviewDay) window(ctx context.Context, tx pgx.Tx, ref func(time.Time) string, stamp reviewStamp) (reviewWindow, error) {
	var keys, retries []string
	for delta := -3; delta <= 2; delta++ {
		var day reviewDay
		day.keys(ref(calendarDate(d.local).AddDate(0, 0, delta)))
		keys = append(keys, day.triggers...)
		keys = append(keys, day.manualHours...)
		keys = append(keys, day.extras...)
		keys = append(keys, day.recovery...)
		retries = append(retries, day.retry)
	}
	var window reviewWindow
	var oldest, conflict *time.Time
	err := tx.QueryRow(ctx, `WITH recent AS (
 SELECT trigger_ref,due_at,status,passport_id,`+reviewBusySQL+` AS busy,trigger_ref=ANY(@retries::text[]) AS retry
 FROM runner_job WHERE agent_spec=@agentSpec AND trigger_ref=ANY(@keys::text[]) AND due_at>@since
), latest AS (SELECT * FROM recent ORDER BY due_at DESC,trigger_ref LIMIT 1)
SELECT coalesce((SELECT trigger_ref FROM latest WHERE retry AND passport_id=@passport),''), EXISTS(SELECT FROM recent WHERE busy), (SELECT due_at FROM recent WHERE NOT retry ORDER BY due_at DESC OFFSET @offset LIMIT 1),
 (SELECT l.due_at FROM latest l JOIN agent_run a USING(trigger_ref)
  WHERE l.status='done' AND l.passport_id=@passport AND a.status='degraded'
  AND a.degrade_reason=@superseded AND NOT EXISTS (SELECT FROM recent WHERE retry)
  AND NOT EXISTS (SELECT FROM runner_job WHERE agent_spec=@agentSpec AND trigger_ref=@todayRetry))`,
		pgx.NamedArgs{
			"keys": append(keys, retries...), "retries": retries, "agentSpec": runner.HomeReviewSpec().Name,
			"cutoff": d.local.Add(-15 * time.Minute), "since": d.local.Add(-24 * time.Hour), "offset": len(d.triggers) + len(d.extras) - 1,
			"passport": stamp.passport, "todayRetry": d.retry, "superseded": runner.ReasonReviewSuperseded,
		}).Scan(&window.latestRetry, &window.busy, &oldest, &conflict)
	if err != nil {
		return reviewWindow{}, err
	}
	if oldest != nil {
		window.limit = oldest.Add(24 * time.Hour)
	}
	if conflict != nil && !stamp.readable() {
		window.retryAt = conflict.Add(refreshCooldown)
	}
	return window, nil
}

// NextCheck reports the earliest automatic retry allowed by the rolling limits.
// A check may still wait for a worker or a quiet period after cleanup.
func (r Read) NextCheck(ctx context.Context, tx pgx.Tx, now time.Time) (time.Time, error) {
	if !r.Granted() || r.stamp.readable() {
		return time.Time{}, nil
	}
	user := ids.From[ids.UserKind](r.stamp.reader)
	day, err := reviewDayTx(ctx, tx, user, now)
	if err != nil {
		return time.Time{}, err
	}
	spec := runner.HomeReviewSpec()
	ref := func(local time.Time) string { return spec.TriggerRef(calendarDate(local), user) }
	day.keys(ref(day.local))
	window, err := day.window(ctx, tx, ref, r.stamp)
	if err != nil || window.busy {
		return time.Time{}, err
	}
	return window.nextCheck(now), nil
}

// A manual request cannot spend the separate retry reserved for a superseded review.
func (window reviewWindow) allowedTrigger(now time.Time, trigger, retry string, manual bool) (string, error) {
	limited := window.limit.After(now)
	switch {
	case manual && limited:
		return "", &RefreshLimit{RetryAfter: window.limit.Sub(now)}
	case manual:
		return trigger, nil
	case !window.nextCheck(now).IsZero():
		return "", nil
	case !window.retryAt.IsZero() && (trigger == "" || limited):
		return retry, nil
	default:
		return trigger, nil
	}
}

// A superseded review has its own cooldown, even when ordinary slots are exhausted.
func (window reviewWindow) nextCheck(now time.Time) time.Time {
	at := window.limit
	if !window.retryAt.IsZero() {
		at = window.retryAt
	}
	if at.After(now) {
		return at
	}
	return time.Time{}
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

func (d reviewDay) nextIndex() int {
	if d.used == 0 && d.onShift {
		return 1
	}
	return d.used
}

// A manual request can still verify the evidence after a background restore.
func (d reviewDay) requestedRun(trigger string) bool {
	return d.latest == trigger && (slices.Contains(d.extras, trigger) || slices.Contains(d.manualHours, trigger))
}

func (d reviewDay) nextTrigger() string {
	if d.used >= len(d.triggers) {
		return ""
	}
	// Missed ticks do not cause a catch-up burst. An elapsed hour also
	// works across the repeated and missing hours at a DST boundary.
	if d.used != 0 && (!d.onShift || d.last == nil || d.local.Sub(*d.last) < time.Hour) {
		return ""
	}
	return d.triggers[d.nextIndex()]
}

const (
	cleanupLimit = 10 * time.Minute
	cleanupQuiet = 2 * time.Minute
)

// Allow two quiet minutes after a cleanup, but never wait through a continuous stream.
func cleanupActive(now time.Time, first, latest *time.Time) bool {
	return first != nil && latest != nil && now.Sub(*latest) < cleanupQuiet && now.Sub(*first) < cleanupLimit
}

func (d reviewDay) admits(trigger string, stamp reviewStamp) bool {
	if stamp.valid || d.latest != trigger {
		return false
	}
	if trigger == d.retry && trigger != "" {
		return !stamp.readable()
	}
	if slices.Contains(d.recovery, trigger) {
		return d.canRecover(stamp)
	}
	return d.current(trigger) || (!d.onShift && d.used > 1 && d.used <= len(d.triggers) && trigger == d.triggers[d.used-1] && !stamp.readable())
}

func (d reviewDay) current(trigger string) bool {
	if d.last == nil || d.used == 0 || d.used > len(d.triggers) || d.triggers[d.used-1] != trigger {
		return false
	}
	return d.last.In(d.local.Location()).Format(time.DateOnly) == d.local.Format(time.DateOnly) && (d.used > 1) == d.onShift
}

// ReviewRetry identifies the follow-up slot after a superseded review.
func ReviewRetry(trigger string) bool { return strings.HasSuffix(trigger, retrySuffix) }
