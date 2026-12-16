// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Bound retries for one unchanging portfolio. Both the queue and the run
// ledger key an occurrence by its trigger, including after a worker restart.
const (
	reviewRetryDelay  = 15 * time.Minute
	reviewRetrySuffix = ":retry"
)

func (s *RunnerService) seedHomeReviews(ctx context.Context, now time.Time) error {
	spec := homeReviewSpec()
	grants, err := s.store.LiveGrantsFor(ctx, spec.Name)
	if err != nil {
		return err
	}
	var failures []error
	for _, grant := range grants {
		if grant.PassportID == nil {
			continue
		}
		if err := s.seedReview(ctx, now, spec, *grant.PassportID); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s *RunnerService) seedReview(ctx context.Context, now time.Time, spec runner.AgentSpec, passport ids.PassportID) error {
	agent, err := s.identity.AuthenticateAgentByID(ctx, passport)
	if err != nil {
		return err
	}
	runCtx := principal.WithActor(ctx, agent.Principal())
	var trigger string
	err = database.WithTx(runCtx, s.pool, func(tx pgx.Tx) error {
		stamp, _, err := readReviewStamp(runCtx, tx, now, false)
		if err != nil || stamp.valid || stamp.passport != passport.UUID {
			return err
		}
		local, active, err := reviewTime(runCtx, tx, agent.OnBehalfOf, now)
		if err != nil || !active {
			return err
		}
		trigger = stamp.trigger(local)
		var retry bool
		err = tx.QueryRow(runCtx, `SELECT EXISTS (
    SELECT 1 FROM runner_job WHERE agent_spec=$1 AND trigger_ref=$2 AND passport_id=$3
     AND ((status='failed' AND due_at <= $4) OR (status='running' AND due_at <= $5)))`,
			spec.Name, trigger, passport, now.Add(-reviewRetryDelay), now.Add(-stuckRunGrace)).Scan(&retry)
		if retry {
			trigger += reviewRetrySuffix
		}
		return err
	})
	if err != nil || trigger == "" || s.seeded.Has(now, spec.Name, trigger) {
		return err
	}
	if err := s.store.EnqueueJob(ctx, spec.Name, trigger, &passport, now); err != nil {
		return err
	}
	s.seeded.Add(spec.Name, trigger)
	return nil
}

func reviewTime(ctx context.Context, tx pgx.Tx, user ids.UserID, now time.Time) (time.Time, bool, error) {
	hours, _, err := identity.WorkingHoursOf(ctx, tx, user)
	if err != nil {
		return time.Time{}, false, err
	}
	return inReviewWindow(hours, now)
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

// Include the previous publication so a clock-only change gets its own job.
// A burst between ticks produces just the latest cursor.
func (s reviewStamp) trigger(local time.Time) string {
	return fmt.Sprintf("%s:%s:%x:%s:%d", homeReviewSpec().Name, local.Format(time.DateOnly), s.cursor, s.revision, s.next)
}

func (s *RunnerService) runReview(ctx context.Context, trigger string, now time.Time) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.ActsAsItsUser() {
		return apperrors.ErrPermissionDenied
	}
	var stamp reviewStamp
	var input homereview.Input
	var body []byte
	var local time.Time
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		stamp, body, err = readReviewStamp(ctx, tx, now, true)
		if err != nil {
			return err
		}
		if stamp.valid || stamp.passport != actor.PassportID {
			return apperrors.ErrConflict
		}
		var active bool
		local, active, err = reviewTime(ctx, tx, ids.From[ids.UserKind](stamp.reader), now)
		if err != nil {
			return err
		}
		if !active || strings.TrimSuffix(trigger, reviewRetrySuffix) != stamp.trigger(local) {
			return apperrors.ErrConflict
		}
		input, err = s.reviewInput(ctx, tx, stamp.reader, local)
		return err
	})
	if err != nil {
		return err
	}
	if err := s.reviewMail(ctx, &input, stamp.reader, local); err != nil {
		return err
	}
	if err := bindReview(&input, stamp.passport, local, body); err != nil {
		return err
	}
	input.Check = func(ctx context.Context) error {
		return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error { return stamp.check(ctx, tx, now) })
	}
	result, err := s.reviewHome(ctx, local, input)
	if err != nil {
		return err
	}
	if len(result.Unassessed) > 0 || result.Revision != input.Revision || result.Day != input.Day {
		return errors.New("review did not cover the submitted work")
	}
	next := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, local.Location())
	if result.Next.After(now) && result.Next.Before(next) {
		next = result.Next
	}
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error { return stamp.publish(ctx, tx, result, now, next) })
}
