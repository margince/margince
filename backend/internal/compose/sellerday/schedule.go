// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
)

// Bound retries for one unchanging portfolio. Both the queue and the run
// ledger key an occurrence by its trigger, including after a worker restart.
const (
	reviewRetryDelay  = 15 * time.Minute
	reviewRetrySuffix = ":retry"
)

// Scheduler uses the seller’s own passport to read and publish their day.
type Scheduler struct {
	DB         *database.DB
	Store      *runner.Store
	Identity   *identity.Service
	Seeded     *runner.SeededMemo
	Grace      time.Duration
	Deals      *deals.Store
	Activities *activities.Store
	SDRTeam    string
	Review     func(context.Context, time.Time, homereview.Input) (homereview.Result, error)
	Mail       func(context.Context, time.Time, attention.WaitingFor) ([]activities.WaitingReply, map[ids.UUID]crmcontracts.EmailSummary, bool, error)
}

// Seed queues stale reviews during each seller’s working hours.
func (s Scheduler) Seed(ctx context.Context, now time.Time) error {
	spec := runner.HomeReviewSpec()
	grants, err := s.Store.LiveGrantsFor(ctx, spec.Name)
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

func (s Scheduler) seedReview(ctx context.Context, now time.Time, spec runner.AgentSpec, passport ids.PassportID) error {
	agent, err := s.Identity.AuthenticateAgentByID(ctx, passport)
	if err != nil {
		return err
	}
	runCtx := principal.WithActor(ctx, agent.Principal())
	var trigger string
	err = s.DB.Tx(runCtx, func(tx pgx.Tx) error {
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
     AND ((status='failed' AND due_at < $4) OR (status='running' AND due_at < $5)))`,
			spec.Name, trigger, passport, now.Add(-reviewRetryDelay), now.Add(-s.Grace)).Scan(&retry)
		if retry {
			trigger += reviewRetrySuffix
		}
		return err
	})
	if err != nil || trigger == "" || s.Seeded.Has(now, spec.Name, trigger) {
		return err
	}
	if err := s.Store.EnqueueJob(ctx, spec.Name, trigger, &passport, now); err != nil {
		return err
	}
	s.Seeded.Add(spec.Name, trigger)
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
	return fmt.Sprintf("%s:%s:%x:%s:%d", runner.HomeReviewSpec().Name, local.Format(time.DateOnly), s.cursor, s.revision, s.next)
}

// Run rejects a superseded job before inference and checks again at publication.
func (s Scheduler) Run(ctx context.Context, trigger string, now time.Time) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.ActsAsItsUser() {
		return apperrors.ErrPermissionDenied
	}
	var stamp reviewStamp
	var input homereview.Input
	var local time.Time
	var body []byte
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		stamp, body, err = readReviewStamp(ctx, tx, now, true)
		if err != nil {
			return err
		}
		local, err = stamp.jobTime(ctx, tx, actor.PassportID, trigger, now)
		if err != nil {
			return err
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
		return s.DB.Tx(ctx, func(tx pgx.Tx) error { return stamp.check(ctx, tx, now) })
	}
	result, err := s.Review(ctx, local, input)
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
	return s.DB.Tx(ctx, func(tx pgx.Tx) error { return stamp.publish(ctx, tx, result, now, next) })
}

func (s reviewStamp) jobTime(ctx context.Context, tx pgx.Tx, passport ids.UUID, trigger string, now time.Time) (time.Time, error) {
	if s.valid || s.passport != passport {
		return time.Time{}, apperrors.ErrConflict
	}
	local, active, err := reviewTime(ctx, tx, ids.From[ids.UserKind](s.reader), now)
	if err != nil {
		return time.Time{}, err
	}
	if !active || strings.TrimSuffix(trigger, reviewRetrySuffix) != s.trigger(local) {
		return time.Time{}, apperrors.ErrConflict
	}
	return local, nil
}
