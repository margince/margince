// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A goal year that counts won deals from a day before 1 January, read through
// the routes the goal editor and Progress use.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// wonOn files a won deal of amount and moves its close to the given instant.
func wonOn(t *testing.T, e *apptest.AppEnv, amount int64, closed time.Time) {
	t.Helper()
	if _, err := e.Owner.Exec(t.Context(), `UPDATE deal SET closed_at = $2 WHERE id = $1`, wonDeal(t, e, amount), closed); err != nil {
		t.Fatalf("moving the close of a won deal: %v", err)
	}
}

func closedOf(t *testing.T, progress crmcontracts.SalesProgress) int64 {
	t.Helper()
	if progress.Closed.AmountMinor == nil {
		t.Fatalf("closed revenue is %+v, want an amount", progress.Closed)
	}
	return *progress.Closed.AmountMinor
}

func TestAYearCountsDealsWonBeforeJanuaryFromTheDayTheTeamSets(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	owner := signedInUser(t, e)
	now := clocktest.Now(t)
	year := now.Year()
	november := time.Date(year-1, time.November, 15, 10, 0, 0, 0, time.UTC)
	wonOn(t, e, 300_000, november)
	wonOn(t, e, 100_000, now)

	yearQuery := func(y int) string { return fmt.Sprintf("period=year&year=%d&scope_kind=owner&scope_id=%s", y, owner) }
	if got := readProgress(t, e, yearQuery(year)); closedOf(t, got) != 100_000 || got.BeforeJanuary != nil || got.CountsFrom.Format(time.DateOnly) != fmt.Sprintf("%d-01-01", year) {
		t.Fatalf("with no day set, year %d = closed %+v from %s before %+v, want 100000 from 1 January and no earlier column", year, got.Closed, got.CountsFrom.Format(time.DateOnly), got.BeforeJanuary)
	}
	if got := readProgress(t, e, yearQuery(year-1)); closedOf(t, got) != 300_000 {
		t.Fatalf("with no day set, year %d closed %+v, want the 300000 won in November", year-1, got.Closed)
	}

	var set crmcontracts.SalesGoalYear
	from := fmt.Sprintf("%d-11-01", year-1)
	mustCall(t, e, "PUT", fmt.Sprintf("/v1/analytics/sales-goal-years/%d", year), AnyMap{"counts_from": from}, http.StatusOK, &set)
	if set.CountsFrom.Format(time.DateOnly) != from {
		t.Fatalf("the saved day = %s, want %s", set.CountsFrom.Format(time.DateOnly), from)
	}

	counted := readProgress(t, e, yearQuery(year))
	if closedOf(t, counted) != 400_000 || counted.BeforeJanuary == nil || counted.BeforeJanuary.AmountMinor == nil || *counted.BeforeJanuary.AmountMinor != 300_000 {
		t.Fatalf("year %d = closed %+v, before January %+v, want 400000 holding 300000 won in November", year, counted.Closed, counted.BeforeJanuary)
	}
	if counted.CountsFrom.Format(time.DateOnly) != from || !counted.Horizon.StartAt.Equal(time.Date(year-1, time.November, 1, 0, 0, 0, 0, counted.Horizon.StartAt.Location())) {
		t.Errorf("the reading counts from %s over %v, want %s", counted.CountsFrom.Format(time.DateOnly), counted.Horizon, from)
	}
	for _, month := range counted.Months {
		if month.Month == int(now.Month()) && (month.Closed.AmountMinor == nil || *month.Closed.AmountMinor != 100_000) {
			t.Errorf("this month shows %+v, want the 100000 won now", month.Closed)
		}
	}
	if previous := readProgress(t, e, yearQuery(year-1)); closedOf(t, previous) != 0 || previous.BeforeJanuary != nil {
		t.Errorf("year %d = closed %+v, want nothing: the November deal counts toward %d", year-1, previous.Closed, year)
	}
	novemberMonth := readProgress(t, e, fmt.Sprintf("period=month&year=%d&month=11&scope_kind=owner&scope_id=%s", year-1, owner))
	if closedOf(t, novemberMonth) != 300_000 {
		t.Errorf("the monthly reading of November = %+v, want the deal still in November", novemberMonth.Closed)
	}

	team := createdRecord(t, e, "/v1/teams", AnyMap{"name": "Field sales"})
	mustCall(t, e, http.MethodPut, "/v1/teams/"+team+"/members/"+owner, nil, http.StatusNoContent, nil)
	byTeam := readProgress(t, e, fmt.Sprintf("period=year&year=%d&scope_kind=team&scope_id=%s", year, team))
	if byTeam.BeforeJanuary == nil || byTeam.BeforeJanuary.AmountMinor == nil || *byTeam.BeforeJanuary.AmountMinor != 300_000 || len(byTeam.Members) != 1 ||
		byTeam.Members[0].BeforeJanuary == nil || *byTeam.Members[0].BeforeJanuary.AmountMinor != 300_000 {
		t.Errorf("the team reading = before January %+v, members %+v, want 300000 in total and for its seller", byTeam.BeforeJanuary, byTeam.Members)
	}

	var plan crmcontracts.SalesGoalPlan
	mustCall(t, e, "GET", fmt.Sprintf("/v1/analytics/sales-goals/%s/%d", owner, year), nil, http.StatusOK, &plan)
	if plan.CountsFrom.Format(time.DateOnly) != from {
		t.Errorf("the goal plan counts from %s, want %s", plan.CountsFrom.Format(time.DateOnly), from)
	}
}

func TestAGoalYearDayAfterJanuaryOrMoreThanTwelveMonthsBeforeIsRefused(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	year := clocktest.Now(t).Year()
	path := fmt.Sprintf("/v1/analytics/sales-goal-years/%d", year)
	for _, day := range []string{fmt.Sprintf("%d-01-02", year), fmt.Sprintf("%d-12-31", year-2)} {
		if status := e.Call(t, "PUT", path, AnyMap{"counts_from": day}, nil, nil); status != http.StatusUnprocessableEntity {
			t.Errorf("saving %s → %d, want 422", day, status)
		}
	}
	mustCall(t, e, "PUT", path, AnyMap{"counts_from": fmt.Sprintf("%d-01-01", year-1)}, http.StatusOK, nil)
	var cleared crmcontracts.SalesGoalYear
	mustCall(t, e, "PUT", path, AnyMap{"counts_from": fmt.Sprintf("%d-01-01", year)}, http.StatusOK, &cleared)
	if cleared.CountsFrom.Format(time.DateOnly) != fmt.Sprintf("%d-01-01", year) {
		t.Errorf("a day set back to 1 January reads %s, want 1 January", cleared.CountsFrom.Format(time.DateOnly))
	}
}

func TestTheWonDealEvidenceOfAFourteenMonthGoalYearOpens(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	owner := signedInUser(t, e)
	now := clocktest.Now(t)
	year := now.Year()
	wonOn(t, e, 300_000, time.Date(year-1, time.November, 15, 10, 0, 0, 0, time.UTC))
	mustCall(t, e, "PUT", fmt.Sprintf("/v1/analytics/sales-goal-years/%d", year), AnyMap{"counts_from": fmt.Sprintf("%d-11-01", year-1)}, http.StatusOK, nil)

	progress := readProgress(t, e, fmt.Sprintf("period=year&year=%d&scope_kind=owner&scope_id=%s", year, owner))
	if progress.Evaluation == nil {
		t.Fatal("the yearly reading carries no evaluation to open evidence from")
	}
	selection := progress.Evaluation.Selection
	query := url.Values{
		"scope_kind": {"owner"}, "scope_id": {owner}, "period": {"custom"}, "target_basis": {"month"}, "close_window": {"custom"},
		"start_at": {selection.Interval.StartAt.Format(time.RFC3339Nano)}, "end_at": {selection.Interval.EndAt.Format(time.RFC3339Nano)},
		"close_start_at": {selection.CloseInterval.StartAt.Format(time.RFC3339Nano)}, "close_end_at": {selection.CloseInterval.EndAt.Format(time.RFC3339Nano)},
		"evaluation_key": {progress.Evaluation.EvaluationKey}, "evaluated_at": {progress.Evaluation.Context.EvaluatedAt.Format(time.RFC3339Nano)},
		"framework_revision": {fmt.Sprint(progress.Evaluation.Context.FrameworkRevision)}, "context_id": {"interval"}, "metric": {"bookings_won"},
		"metrics": {"bookings_won", "bookings_mix", "open_pipeline"},
	}
	var evidence crmcontracts.ReportingEvidence
	var problem AnyMap
	if status := e.Call(t, "GET", "/v1/analytics/evidence?"+query.Encode(), nil, nil, &problem); status != http.StatusOK {
		t.Fatalf("opening the evidence → %d %v", status, problem)
	}
	mustCall(t, e, "GET", "/v1/analytics/evidence?"+query.Encode(), nil, http.StatusOK, &evidence)
	if len(evidence.Rows) != 1 {
		t.Errorf("the evidence holds %d rows, want the one deal won in November", len(evidence.Rows))
	}
}

func TestAGoalYearThatCountsNoTimeReadsAsZero(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	owner := signedInUser(t, e)
	year := clocktest.Now(t).Year() - 1
	mustCall(t, e, "PUT", fmt.Sprintf("/v1/analytics/sales-goal-years/%d", year+1), AnyMap{"counts_from": fmt.Sprintf("%d-01-01", year)}, http.StatusOK, nil)
	mustCall(t, e, "PUT", fmt.Sprintf("/v1/analytics/sales-goal-years/%d", year), AnyMap{"counts_from": fmt.Sprintf("%d-01-01", year)}, http.StatusOK, nil)

	team := createdRecord(t, e, "/v1/teams", AnyMap{"name": "Field sales"})
	mustCall(t, e, http.MethodPut, "/v1/teams/"+team+"/members/"+owner, nil, http.StatusNoContent, nil)
	for _, scope := range []string{"owner&scope_id=" + owner, "team&scope_id=" + team} {
		got := readProgress(t, e, fmt.Sprintf("period=year&year=%d&scope_kind=%s", year, scope))
		if closedOf(t, got) != 0 || got.Closed.Status != "ok" || got.Planned.AmountMinor == nil || *got.Planned.AmountMinor != 0 || len(got.Months) != 12 {
			t.Errorf("an empty year (%s) = closed %+v planned %+v with %d months, want zero over twelve months", scope, got.Closed, got.Planned, len(got.Months))
		}
		for _, member := range got.Members {
			if member.Closed.AmountMinor == nil || *member.Closed.AmountMinor != 0 {
				t.Errorf("a member of an empty year closed %+v, want zero", member.Closed)
			}
		}
	}
}

func TestTheGoalYearDayTakesTheReportReadRightAndItsYearIsChecked(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	service := compose.ReportingServiceFor(e.Pool, func() time.Time { return clocktest.Now(t) })
	as := func(objects ...string) context.Context {
		grants := map[string]principal.ObjectGrant{}
		for _, object := range objects {
			grants[object] = principal.ObjectGrant{Read: true}
		}
		return principal.WithActor(context.Background(), principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:" + ids.NewV7().String(), UserID: ids.NewV7(),
			Permissions: principal.Permissions{Objects: grants, RowScope: principal.RowScopeAll},
		})
	}
	if _, err := service.GetGoalYear(as("report_definition"), 2027); err != nil {
		t.Errorf("a reader of reports reading the day: %v", err)
	}
	for _, objects := range [][]string{{"sales_target"}, {}} {
		if _, err := service.GetGoalYear(as(objects...), 2027); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("a seat holding %v reading the day: %v, want a refusal", objects, err)
		}
	}
	if status := e.Call(t, "GET", "/v1/analytics/sales-goal-years/1999", nil, nil, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("reading the day of year 1999 → %d, want 422", status)
	}
}

// The day moves every team's figures, so a manager who may set their own
// team's goals, and their own, may read it and not set it.
func TestATeamsManagerSetsGoalsButNotTheDayTheWorkspacesYearCountsFrom(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	e.DescribeCompany(t)
	admin := signedInUser(t, e)
	year := clocktest.Now(t).Year()
	const email, password = "manager@goal-year.test", "goal-year-manager-password"
	var user struct {
		ID string `json:"id"`
	}
	mustCall(t, e, http.MethodPost, "/v1/users", AnyMap{"email": email, "display_name": "Mia Manager", "role": "manager"}, http.StatusCreated, &user)
	apptest.SetPasswordByLink(t, e, user.ID, password)
	team := createdRecord(t, e, "/v1/teams", AnyMap{"name": "Field sales"})
	mustCall(t, e, http.MethodPut, "/v1/teams/"+team+"/members/"+user.ID, nil, http.StatusNoContent, nil)
	manager := e.AsSecondSeat(t, email, password)

	path := fmt.Sprintf("/v1/analytics/sales-goal-years/%d", year)
	day := AnyMap{"counts_from": fmt.Sprintf("%d-11-01", year-1)}
	var plan crmcontracts.SalesGoalPlan
	mustCall(t, manager, "GET", fmt.Sprintf("/v1/analytics/sales-goals/%s/%d", user.ID, year), nil, http.StatusOK, &plan)
	if !plan.Capabilities.Edit || plan.Capabilities.SetCountsFrom {
		t.Errorf("the manager's capabilities = %+v, want to edit the goals and not the day", plan.Capabilities)
	}
	if status := manager.Call(t, "PUT", path, day, nil, nil); status != http.StatusForbidden {
		t.Errorf("a team's manager setting the workspace's day → %d, want 403", status)
	}
	var kept crmcontracts.SalesGoalYear
	mustCall(t, manager, "GET", path, nil, http.StatusOK, &kept)
	if got := kept.CountsFrom.Format(time.DateOnly); got != fmt.Sprintf("%d-01-01", year) {
		t.Errorf("after the refusal the year counts from %s, want 1 January", got)
	}

	mustCall(t, e, "GET", fmt.Sprintf("/v1/analytics/sales-goals/%s/%d", admin, year), nil, http.StatusOK, &plan)
	if !plan.Capabilities.SetCountsFrom {
		t.Error("a member who reaches every team is not offered the day")
	}
	mustCall(t, e, "PUT", path, day, http.StatusOK, nil)
}
