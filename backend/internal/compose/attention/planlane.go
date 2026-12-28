// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const sourceWeeklyCommitment = "weekly_commitment"

// PlanWork retains the plan writer’s identity so agenda completion settles the same obligation.
type PlanWork struct {
	ID      ids.UUID
	OwnerID ids.UUID
	Label   string
	DueAt   time.Time
	Subject *commonapi.AttentionSubject
}

// WeeklyPlans supplies due commitments through the plan store’s read authority.
type WeeklyPlans interface {
	DuePlan(context.Context, ids.UUID, time.Time) ([]PlanWork, error)
	// DuePlans reads the named owners' plans together, so a team read costs
	// the same statements for six members as for one. An owner the reader may
	// read is present, with no work when no open plan is due. An owner the
	// reader may not read is absent.
	DuePlans(context.Context, []ids.UUID, time.Time) (map[ids.UUID][]PlanWork, error)
}

// WithWeeklyPlans connects weekly planning to the shared attention ranking.
func (s *Service) WithWeeklyPlans(plans WeeklyPlans) *Service {
	s.weeklyPlans = plans
	return s
}

// Plan work joins the same ranking used by the browser and the worklist tool.
// The request copy carries it; the shared service never holds a reader's plan.
func (s *Service) readingPlan(ctx context.Context, now time.Time) (*Service, *briefapi.WorklistSourceUnavailable) {
	defer timeStage(ctx, "plan")()
	scoped := *s
	if s.weeklyPlans == nil || s.taskScope == TasksUnassigned {
		return &scoped, nil
	}
	// All reads the plans Team reads, the reader's own and their teammates'.
	// So the wider scope never counts fewer promises than the narrower one.
	if s.taskScope == TasksVisible {
		return s.readingTeamPlans(ctx, now)
	}
	entries, refusal := s.duePlan(ctx, laneBudget, s.taskOwner, now)
	scoped.planRows = planRowsOf(entries, now)
	return &scoped, refusal
}

// readingTeamPlans reads the roster's plans in one read through the plan store's
// own lead authority. A read that fails leaves the whole roster uncovered and
// names the source unavailable, as a failed single read does.
func (s *Service) readingTeamPlans(ctx context.Context, now time.Time) (*Service, *briefapi.WorklistSourceUnavailable) {
	scoped := *s
	// Fails closed, as keepTeams does: without a roster there is no team to read for.
	if s.teammates == nil {
		return &scoped, planUnavailable(briefapi.WorklistSourceUnavailableReasonFailed)
	}
	roster, cut, err := s.degradableRoster(ctx)
	if err != nil {
		return &scoped, planUnavailable(briefapi.WorklistSourceUnavailableReasonFailed)
	}
	owners := make([]ids.UUID, 0, len(roster))
	for _, member := range roster {
		owners = append(owners, member.UserID)
	}
	var plans map[ids.UUID][]PlanWork
	refusal := s.degradablePlanRead(ctx, laneBudget, func(ctx context.Context) error {
		var err error
		plans, err = s.weeklyPlans.DuePlans(ctx, owners, now)
		return err
	})
	coverage := briefapi.WorklistPlanCoverage{
		Members: make([]briefapi.WorklistPlanCoverageMember, 0, len(roster)), Truncated: cut,
	}
	for _, member := range roster {
		work, read := plans[member.UserID]
		read = read && refusal == nil
		coverage.Members = append(coverage.Members, briefapi.WorklistPlanCoverageMember{
			UserId: openapi_types.UUID(member.UserID), DisplayName: member.DisplayName, Read: read,
		})
		if read {
			scoped.planRows = append(scoped.planRows, planRowsOf(work, now)...)
		}
	}
	scoped.planCoverage = &coverage
	return &scoped, refusal
}

// duePlan is one owner's due commitments, read so a failure is named by the page
// rather than aborting the snapshot every other source shares.
func (s *Service) duePlan(ctx context.Context, budget time.Duration, owner ids.UUID, now time.Time) ([]PlanWork, *briefapi.WorklistSourceUnavailable) {
	var entries []PlanWork
	refusal := s.degradablePlanRead(ctx, budget, func(ctx context.Context) error {
		var err error
		entries, err = s.weeklyPlans.DuePlan(ctx, owner, now)
		return err
	})
	return entries, refusal
}

// degradablePlanRead runs a plan read as a degradable lane and names why it gave
// nothing. A refused grant reads as withheld, any other error as failed, and a
// read that worked as nil.
func (s *Service) degradablePlanRead(ctx context.Context, budget time.Duration, read func(context.Context) error) *briefapi.WorklistSourceUnavailable {
	err := s.degradable(ctx, sourceWeeklyCommitment, budget, read)
	switch {
	case errors.Is(err, apperrors.ErrPermissionDenied):
		return planUnavailable(briefapi.WorklistSourceUnavailableReasonWithheld)
	case err != nil:
		return planUnavailable(briefapi.WorklistSourceUnavailableReasonFailed)
	}
	return nil
}

func planUnavailable(reason briefapi.WorklistSourceUnavailableReason) *briefapi.WorklistSourceUnavailable {
	return &briefapi.WorklistSourceUnavailable{Source: sourceWeeklyCommitment, Reason: reason}
}

// planRowsOf ranks due commitments under the owner who wrote them, so the scope
// filters judge a teammate's promise as theirs rather than the reader's.
func planRowsOf(entries []PlanWork, now time.Time) []ranked {
	rows := make([]ranked, 0, len(entries))
	for _, entry := range entries {
		due := entry.DueAt
		row := briefapi.WorklistItem{
			Id: entry.ID.String(), Source: sourceWeeklyCommitment, Category: "tasks",
			Level: levelPromise, Title: &entry.Label, DueAt: &due, Subject: entry.Subject,
			Consequence: "promise_breaks", Because: []briefapi.WorklistReason{},
			Actions: []briefapi.WorklistItemActions{},
		}
		stampDeadline(&row, &due, now)
		rows = append(rows, ranked{item: row, ownerRef: ownedBy(entry.OwnerID), deadlineAt: due, overdue: deadline.Passed(&due, now), occurredAt: now})
	}
	return rows
}
