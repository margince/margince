// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// What a lead's team read says about the team's weekly plans: each teammate's
// due promise under their own name, and which plans were never looked at.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// plansByOwner answers each owner's due plan, or that owner's failure, and
// records whose plans were asked for. A hidden owner is one the plan store
// refuses, so a set read leaves them out.
type plansByOwner struct {
	due    map[ids.UUID][]PlanWork
	failed map[ids.UUID]error
	hidden map[ids.UUID]bool
	asked  *[]ids.UUID
}

func (p plansByOwner) DuePlan(_ context.Context, owner ids.UUID, _ time.Time) ([]PlanWork, error) {
	if p.asked != nil {
		*p.asked = append(*p.asked, owner)
	}
	if err := p.failed[owner]; err != nil {
		return nil, err
	}
	return p.due[owner], nil
}

func (p plansByOwner) DuePlans(_ context.Context, owners []ids.UUID, _ time.Time) (map[ids.UUID][]PlanWork, error) {
	if p.asked != nil {
		*p.asked = append(*p.asked, owners...)
	}
	out := map[ids.UUID][]PlanWork{}
	for _, owner := range owners {
		if err := p.failed[owner]; err != nil {
			return nil, err
		}
		if !p.hidden[owner] {
			out[owner] = p.due[owner]
		}
	}
	return out, nil
}

func promiseBy(owner ids.UUID, label string) PlanWork {
	return PlanWork{ID: ids.NewV7(), OwnerID: owner, Label: label, DueAt: rankInstant.Add(-time.Hour)}
}

var theTeam = roster{
	{UserID: theReader, DisplayName: "Aa Reader"},
	{UserID: theColleague, DisplayName: "Bb Colleague"},
}

func teamPlanService(teammates Teammates, plans WeeklyPlans) *Service {
	return meetingPrepService(nil).WithTeammates(teammates).WithWeeklyPlans(plans)
}

func planRowOwners(day crmcontracts.Worklist) map[string]ids.UUID {
	owners := map[string]ids.UUID{}
	for _, row := range day.Queue {
		if row.Source == sourceWeeklyCommitment && row.Owner != nil && row.Owner.Id != nil {
			owners[*row.Title] = ids.UUID(*row.Owner.Id)
		}
	}
	return owners
}

func planSourceMissing(day crmcontracts.Worklist) (crmcontracts.WorklistSourceUnavailableReason, bool) {
	for _, missing := range day.SourcesUnavailable {
		if missing.Source == sourceWeeklyCommitment {
			return missing.Reason, true
		}
	}
	return "", false
}

func TestATeamReadCarriesEachTeammatesDuePromiseUnderTheirName(t *testing.T) {
	t.Parallel()
	svc := teamPlanService(theTeam, plansByOwner{due: map[ids.UUID][]PlanWork{
		theReader:    {promiseBy(theReader, "Send the proposal")},
		theColleague: {promiseBy(theColleague, "Call the buyer back")},
	}})
	day, err := svc.Worklist(meetingPrepReader(), scopeTeam, "", ids.UUID{}, 25, "")
	if err != nil {
		t.Fatal(err)
	}
	owners := planRowOwners(day)
	if owners["Send the proposal"] != theReader || owners["Call the buyer back"] != theColleague {
		t.Fatalf("each promise must sit under the teammate who made it: %v", owners)
	}
	if reason, missing := planSourceMissing(day); missing {
		t.Fatalf("a team whose plans all answered reported the source %s", reason)
	}
	if day.PlanCoverage == nil || len(day.PlanCoverage.Members) != 2 || day.PlanCoverage.Truncated {
		t.Fatalf("coverage must name both teammates, untruncated: %+v", day.PlanCoverage)
	}
	for _, member := range day.PlanCoverage.Members {
		if !member.Read {
			t.Errorf("%s answered but is reported unread", member.DisplayName)
		}
	}
	if len(svc.planRows) != 0 || svc.planCoverage != nil {
		t.Fatal("one reader's team plans escaped into the shared service")
	}
}

func TestATeammateThePlanStoreRefusedIsReportedUnread(t *testing.T) {
	t.Parallel()
	svc := teamPlanService(theTeam, plansByOwner{
		due:    map[ids.UUID][]PlanWork{theReader: {promiseBy(theReader, "Send the proposal")}},
		hidden: map[ids.UUID]bool{theColleague: true},
	})
	scoped, missing := svc.readingPlan(meetingPrepReader(), rankInstant)
	if missing != nil {
		t.Fatalf("a read that worked named the source %+v", missing)
	}
	if scoped.planCoverage == nil || len(scoped.planCoverage.Members) != len(theTeam) {
		t.Fatalf("coverage must name every teammate: %+v", scoped.planCoverage)
	}
	for _, member := range scoped.planCoverage.Members {
		if member.Read != (member.UserId == openapi_types.UUID(theReader)) {
			t.Errorf("%s: read=%v, but only the reader's own plan was read", member.DisplayName, member.Read)
		}
	}
}

func TestATeamWhosePlansAllFailedNamesTheSourceUnavailable(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		err  error
		want crmcontracts.WorklistSourceUnavailableReason
	}{
		{errors.New("plan read failed"), crmcontracts.WorklistSourceUnavailableReasonFailed},
		{apperrors.ErrPermissionDenied, crmcontracts.WorklistSourceUnavailableReasonWithheld},
	} {
		svc := teamPlanService(theTeam, plansByOwner{failed: map[ids.UUID]error{theReader: tc.err, theColleague: tc.err}})
		day, err := svc.Worklist(meetingPrepReader(), scopeTeam, "", ids.UUID{}, 25, "")
		if err != nil {
			t.Fatal(err)
		}
		if reason, missing := planSourceMissing(day); !missing || reason != tc.want {
			t.Errorf("%v: every plan failing must read as %s, not an empty week; got %q", tc.err, tc.want, reason)
		}
	}
}

func TestATeamReadWithNoRosterNamesThePlansUnavailable(t *testing.T) {
	t.Parallel()
	var asked []ids.UUID
	scoped, missing := teamPlanService(teammatesFailing{}, plansByOwner{asked: &asked}).
		readingPlan(meetingPrepReader(), rankInstant)
	if missing == nil || missing.Reason != crmcontracts.WorklistSourceUnavailableReasonFailed {
		t.Fatalf("a roster that did not answer must leave the plans named failed, got %+v", missing)
	}
	if len(asked) != 0 || len(scoped.planRows) != 0 {
		t.Fatalf("with no roster nobody's plan may be read: asked=%v", asked)
	}
}

func TestACappedRosterSaysThePlanCoverageIsTruncated(t *testing.T) {
	t.Parallel()
	day, err := teamPlanService(cutRoster(theTeam), plansByOwner{}).
		Worklist(meetingPrepReader(), scopeTeam, "", ids.UUID{}, 25, "")
	if err != nil {
		t.Fatal(err)
	}
	if day.PlanCoverage == nil || !day.PlanCoverage.Truncated {
		t.Fatalf("teammates past the cap were never asked, and coverage must say so: %+v", day.PlanCoverage)
	}
	for _, reach := range day.Reach {
		if string(reach.Source) == sourceWeeklyCommitment {
			if !reach.MoreAvailable {
				t.Fatal("reach reported the promise lane fully seen past a capped roster")
			}
			return
		}
	}
	t.Fatal("a team read that asked for plans left the promise lane out of reach")
}

// budgetsSeen is a snapshot that records the statement budget each degradable
// read was given.
type budgetsSeen struct{ budgets *[]time.Duration }

func (b budgetsSeen) InSnapshot(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}

func (b budgetsSeen) Detached(ctx context.Context) context.Context { return ctx }

func (b budgetsSeen) Degradable(ctx context.Context, budget time.Duration, fn func(context.Context) error) error {
	*b.budgets = append(*b.budgets, budget)
	return fn(ctx)
}

func TestATeamReadReadsEveryPlanInOneReadBoundedByOneLaneBudget(t *testing.T) {
	t.Parallel()
	var asked []ids.UUID
	var budgets []time.Duration
	svc := teamPlanService(theTeam, plansByOwner{asked: &asked}).WithSnapshots(budgetsSeen{budgets: &budgets})
	svc.readingPlan(meetingPrepReader(), rankInstant)
	if !slices.Equal(asked, []ids.UUID{theReader, theColleague}) {
		t.Fatalf("the whole roster must be asked for together, asked=%v", asked)
	}
	// The roster read comes first, then the one read of every plan.
	if want := []time.Duration{laneBudget, laneBudget}; !slices.Equal(budgets, want) {
		t.Fatalf("the team's plans must be one read on one lane budget: got %v, want %v", budgets, want)
	}
}

func TestAFailedTeamPlanReadLeavesEveryMemberUncovered(t *testing.T) {
	t.Parallel()
	svc := teamPlanService(theTeam, plansByOwner{
		due:    map[ids.UUID][]PlanWork{theReader: {promiseBy(theReader, "Send the proposal")}},
		failed: map[ids.UUID]error{theColleague: errors.New("plan read failed")},
	})
	scoped, missing := svc.readingPlan(meetingPrepReader(), rankInstant)
	if missing == nil || missing.Reason != crmcontracts.WorklistSourceUnavailableReasonFailed {
		t.Fatalf("a failed plan read must name the source failed, got %+v", missing)
	}
	if len(scoped.planRows) != 0 {
		t.Fatal("a failed read must not show promises it did not read")
	}
	for _, member := range scoped.planCoverage.Members {
		if member.Read {
			t.Errorf("%s is reported read after the read failed", member.DisplayName)
		}
	}
}

// rosterAsks counts how many times the page asked for the reader's roster.
type rosterAsks struct {
	roster
	asks *int
}

func (r rosterAsks) LiveTeammatesOfCaller(ctx context.Context) ([]TeamMember, bool, error) {
	*r.asks++
	return r.roster.LiveTeammatesOfCaller(ctx)
}

func TestATeamPageAsksForItsRosterWhereTheScopeResolvesAndReusesIt(t *testing.T) {
	t.Parallel()
	asks := 0
	svc := teamPlanService(rosterAsks{roster: theTeam, asks: &asks}, plansByOwner{})
	ctx := meetingPrepReader()
	reader, err := svc.readerFor(ctx, scopeTeam, ids.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	reader.keepTeams(ctx, nil)
	scoped, _ := reader.readingPlan(ctx, rankInstant)
	if asks != 1 {
		t.Fatalf("the scope filter and the plan lane asked again: %d roster reads, want the scope's one", asks)
	}
	if len(scoped.planCoverage.Members) != len(theTeam) {
		t.Fatalf("the plan lane must cover the roster the scope read: %+v", scoped.planCoverage)
	}
}

// All holds every row Team holds, so it reads the same plans and states the
// same exact task total. A withheld plan lane left All's tasks without a total.
func TestTheAllScopeReadsTheTeamsPlansAndCountsTasksExactly(t *testing.T) {
	t.Parallel()
	svc := teamPlanService(theTeam, plansByOwner{due: map[ids.UUID][]PlanWork{
		theReader:    {promiseBy(theReader, "Send the proposal")},
		theColleague: {promiseBy(theColleague, "Call the buyer back")},
	}})
	totals := map[string]*int{}
	for _, scope := range []string{scopeTeam, scopeAll} {
		day, err := svc.Worklist(meetingPrepReader(), scope, "", ids.UUID{}, 25, "")
		if err != nil {
			t.Fatal(err)
		}
		if reason, missing := planSourceMissing(day); missing {
			t.Fatalf("%s: the plan lane answered %s, want read", scope, reason)
		}
		if owners := planRowOwners(day); owners["Call the buyer back"] != theColleague {
			t.Fatalf("%s: a teammate's promise is missing: %v", scope, owners)
		}
		for _, count := range day.Counts {
			if count.Category == crmcontracts.WorklistCountCategory(categoryOfSource(sourceWeeklyCommitment)) {
				totals[scope] = count.Total
			}
		}
	}
	if totals[scopeAll] == nil || totals[scopeTeam] == nil || *totals[scopeAll] != *totals[scopeTeam] {
		t.Fatalf("all and team must state one exact task total: all=%v team=%v", totals[scopeAll], totals[scopeTeam])
	}
}
