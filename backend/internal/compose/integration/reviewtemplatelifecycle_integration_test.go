// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// reviewTemplateAdmin may read, add and change review templates, which the
// harness admin is not granted by default.
func reviewTemplateAdmin(e *Env) context.Context {
	perms := AdminPerms
	perms.Objects = maps.Clone(AdminPerms.Objects)
	perms.Objects["custom_field"] = principal.ObjectGrant{Read: true, Create: true, Update: true}
	return e.As(e.AdminUser, nil, perms)
}

// keepReviewTemplates puts the template list back as the test found it. The
// list survives a workspace reset, so a template a test adds or retires would
// otherwise change what the next test is asked.
func keepReviewTemplates(t *testing.T) {
	t.Helper()
	type kept struct {
		id        ids.UUID
		active    bool
		questions []byte
	}
	rows, err := OwnerConn(t).Query(context.Background(), `SELECT id, active, questions FROM activity_review_template`)
	if err != nil {
		t.Fatalf("keeping the review templates: %v", err)
	}
	keep, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (kept, error) {
		var k kept
		return k, row.Scan(&k.id, &k.active, &k.questions)
	})
	if err != nil {
		t.Fatalf("keeping the review templates: %v", err)
	}
	t.Cleanup(func() {
		owner := OwnerConn(t)
		kept := make([]ids.UUID, len(keep))
		for i, k := range keep {
			kept[i] = k.id
		}
		// Every row goes inactive first, so restoring one active template per
		// outcome never meets a second one on the unique index.
		if _, err := owner.Exec(context.Background(), `DELETE FROM activity_review_template WHERE id <> ALL($1)`, kept); err != nil {
			t.Errorf("removing added review templates: %v", err)
		}
		if _, err := owner.Exec(context.Background(), `UPDATE activity_review_template SET active = false`); err != nil {
			t.Errorf("restoring the review templates: %v", err)
		}
		for _, k := range keep {
			if _, err := owner.Exec(context.Background(),
				`UPDATE activity_review_template SET active = $2, questions = $3 WHERE id = $1`, k.id, k.active, k.questions); err != nil {
				t.Errorf("restoring review template %s: %v", k.id, err)
			}
		}
	})
}

func liveTemplate(ctx context.Context, t *testing.T, e *Env, outcome string) activitiesapi.ActivityReviewTemplate {
	t.Helper()
	templates, err := e.Activities.ListReviewTemplates(ctx)
	if err != nil {
		t.Fatalf("listing review templates: %v", err)
	}
	for _, template := range templates {
		if string(template.Outcome) == outcome && template.Active {
			return template
		}
	}
	t.Fatalf("no active %s template", outcome)
	return activitiesapi.ActivityReviewTemplate{}
}

func reviewTemplateByID(ctx context.Context, t *testing.T, e *Env, id openapi_types.UUID) activitiesapi.ActivityReviewTemplate {
	t.Helper()
	templates, err := e.Activities.ListReviewTemplates(ctx)
	if err != nil {
		t.Fatalf("listing review templates: %v", err)
	}
	for _, template := range templates {
		if template.Id == id {
			return template
		}
	}
	t.Fatalf("template %s is no longer listed", id)
	return activitiesapi.ActivityReviewTemplate{}
}

func writeWinReview(ctx context.Context, e *Env, deal ids.DealID, closing ids.UUID, answers map[string]string) (dealsapi.OutcomeReview, error) {
	return compose.NewOutcomeReviews(e.Pool).Write(ctx, deal, dealsapi.CreateOutcomeReviewRequest{
		ClosingOccurrenceId: openapi_types.UUID(closing), SubmissionId: openapi_types.UUID(ids.NewV7()), Answers: answers,
	})
}

func TestAnAddedReviewTemplateIsAskedAndRetiresTheOneBefore(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	keepReviewTemplates(t)
	ctx := reviewTemplateAdmin(e)
	before := liveTemplate(ctx, t, e, "won")
	retiredAudits := reviewTemplateAudits(t, e, before.Id, "update")
	retiredEvents := reviewTemplateEvents(t, e, before.Id)

	added, err := e.Activities.CreateReviewTemplate(ctx, activitiesapi.CreateActivityReviewTemplateRequest{
		Label: "Win review", Outcome: "won",
		Questions: []commonapi.ReviewQuestion{{Key: "champion", Label: "Who championed us?", Type: "text", Required: true}},
	})
	if err != nil {
		t.Fatalf("adding a template: %v", err)
	}
	// The shipped template holds win_review, so the derived key takes a number.
	if added.Key != "win_review_2" || !added.Active || added.System {
		t.Fatalf("added template = key %q active %v system %v", added.Key, added.Active, added.System)
	}
	if reviewTemplateByID(ctx, t, e, before.Id).Active {
		t.Fatal("the template asked before is still active, so an outcome asks two")
	}
	if got := reviewTemplateAudits(t, e, added.Id, "create"); got != 1 {
		t.Fatalf("audit rows for the added template = %d, want 1", got)
	}
	if got := reviewTemplateEvents(t, e, added.Id); got != 1 {
		t.Fatalf("reporting.changed events for the added template = %d, want 1", got)
	}
	// Retiring the template asked before is a write of its own.
	if got := reviewTemplateAudits(t, e, before.Id, "update") - retiredAudits; got != 1 {
		t.Fatalf("update audit rows for the retired template = %d, want 1", got)
	}
	if got := reviewTemplateEvents(t, e, before.Id) - retiredEvents; got != 1 {
		t.Fatalf("reporting.changed events for the retired template = %d, want 1", got)
	}

	deal, closing := closedDeal(t, e, "Asked the added template")
	review, err := writeWinReview(ctx, e, deal, closing, map[string]string{"champion": "The CFO"})
	if err != nil {
		t.Fatalf("writing a review on the added template: %v", err)
	}
	if review.TemplateKey != added.Key || len(review.Questions) != 1 || review.Questions[0].Key != "champion" {
		t.Fatalf("review froze template %q with %v, want the added one", review.TemplateKey, review.Questions)
	}
}

func TestARetiredReviewTemplateIsNotAskedAndItsReviewsStillRead(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	keepReviewTemplates(t)
	ctx := reviewTemplateAdmin(e)
	template := liveTemplate(ctx, t, e, "won")
	pipeline, open, won := DealFixture(t, e)
	deal, closing := closedDealIn(t, e, "Reviewed before retirement", pipeline, open, won)
	if _, err := writeWinReview(ctx, e, deal, closing, map[string]string{"why_we_won": "Fit"}); err != nil {
		t.Fatalf("writing the review before retirement: %v", err)
	}

	off := false
	retired, err := e.Activities.UpdateReviewTemplate(ctx, ids.UUID(template.Id),
		activitiesapi.UpdateActivityReviewTemplateRequest{Version: *template.Version, Active: &off})
	if err != nil {
		t.Fatalf("retiring the template: %v", err)
	}
	if retired.Active || len(retired.Questions) != len(template.Questions) {
		t.Fatalf("retiring changed more than active: %+v", retired)
	}
	if _, err := e.Activities.UpdateReviewTemplate(ctx, ids.UUID(template.Id),
		activitiesapi.UpdateActivityReviewTemplateRequest{Version: *template.Version, Active: &off}); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a retirement on a stale version = %v, want a conflict", err)
	}

	// The last won template is retired, so a won closing asks no review.
	next, nextClosing := closedDealIn(t, e, "Closed after retirement", pipeline, open, won)
	if _, err := writeWinReview(ctx, e, next, nextClosing, map[string]string{"why_we_won": "Fit"}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a review on a retired template = %v, want not found", err)
	}
	old, err := compose.NewOutcomeReviews(e.Pool).List(ctx, deal)
	if err != nil || len(old) != 1 || old[0].TemplateKey != template.Key || len(old[0].Questions) != len(template.Questions) {
		t.Fatalf("the review written before retirement no longer reads: %v %v", old, err)
	}

	// Turning a retired template back on retires the one added meanwhile.
	added, err := e.Activities.CreateReviewTemplate(ctx, activitiesapi.CreateActivityReviewTemplateRequest{
		Label: "Short win review", Outcome: "won",
		Questions: []commonapi.ReviewQuestion{{Key: "why", Label: "Why?", Type: "text", Required: true}},
	})
	if err != nil {
		t.Fatalf("adding a template: %v", err)
	}
	on := true
	if _, err := e.Activities.UpdateReviewTemplate(ctx, ids.UUID(template.Id),
		activitiesapi.UpdateActivityReviewTemplateRequest{Version: *retired.Version, Active: &on}); err != nil {
		t.Fatalf("restoring the template: %v", err)
	}
	if reviewTemplateByID(ctx, t, e, added.Id).Active {
		t.Fatal("restoring a template left the one added meanwhile active")
	}
}

func TestOnlyAGrantedSeatAddsOrRetiresAReviewTemplate(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	keepReviewTemplates(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, RepPerms)
	template := liveTemplate(reviewTemplateAdmin(e), t, e, "lost")

	_, err := e.Activities.CreateReviewTemplate(rep, activitiesapi.CreateActivityReviewTemplateRequest{
		Label: "Rep loss review", Outcome: "lost",
		Questions: []commonapi.ReviewQuestion{{Key: "why", Label: "Why?", Type: "text", Required: true}},
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a rep adding a template = %v, want permission denied", err)
	}
	off := false
	_, err = e.Activities.UpdateReviewTemplate(rep, ids.UUID(template.Id),
		activitiesapi.UpdateActivityReviewTemplateRequest{Version: *template.Version, Active: &off})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a rep retiring a template = %v, want permission denied", err)
	}
	if !liveTemplate(reviewTemplateAdmin(e), t, e, "lost").Active {
		t.Fatal("a refused retirement retired the template")
	}

	retired, err := e.Activities.UpdateReviewTemplate(reviewTemplateAdmin(e), ids.UUID(template.Id),
		activitiesapi.UpdateActivityReviewTemplateRequest{Version: *template.Version, Active: &off})
	if err != nil {
		t.Fatalf("an admin retiring the template: %v", err)
	}
	on := true
	_, err = e.Activities.UpdateReviewTemplate(rep, ids.UUID(template.Id),
		activitiesapi.UpdateActivityReviewTemplateRequest{Version: *retired.Version, Active: &on})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a rep restoring a template = %v, want permission denied", err)
	}
	if reviewTemplateByID(reviewTemplateAdmin(e), t, e, template.Id).Active {
		t.Fatal("a refused restore turned the template back on")
	}
}

func reviewTemplateAudits(t *testing.T, e *Env, id openapi_types.UUID, action string) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = $2`, id, action)
}

func reviewTemplateEvents(t *testing.T, e *Env, id openapi_types.UUID) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM event_outbox
		WHERE envelope->>'type' = 'reporting.changed' AND envelope::text LIKE '%' || $1 || '%'`, id.String())
}

// A review opened on one template and submitted after another took its place
// is refused, even when both stand at the same version.
func TestAReviewOpenedOnOneTemplateIsRefusedOnTheNext(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	keepReviewTemplates(t)
	ctx := reviewTemplateAdmin(e)
	question := []commonapi.ReviewQuestion{{Key: "why", Label: "Why?", Type: "text", Required: true}}
	opened, err := e.Activities.CreateReviewTemplate(ctx, activitiesapi.CreateActivityReviewTemplateRequest{
		Label: "First win review", Outcome: "won", Questions: question,
	})
	if err != nil {
		t.Fatalf("adding the template the form opens on: %v", err)
	}
	next, err := e.Activities.CreateReviewTemplate(ctx, activitiesapi.CreateActivityReviewTemplateRequest{
		Label: "Second win review", Outcome: "won", Questions: question,
	})
	if err != nil {
		t.Fatalf("adding the template that replaces it: %v", err)
	}
	if *next.Version != *opened.Version {
		t.Fatalf("versions %d and %d differ, so the version check alone would catch the swap", *opened.Version, *next.Version)
	}
	deal, closing := closedDeal(t, e, "Reviewed across a swap")
	_, err = compose.NewOutcomeReviews(e.Pool).Write(ctx, deal, dealsapi.CreateOutcomeReviewRequest{
		ClosingOccurrenceId: openapi_types.UUID(closing), SubmissionId: openapi_types.UUID(ids.NewV7()),
		Answers: map[string]string{"why": "Fit"}, TemplateVersion: opened.Version, TemplateKey: &opened.Key,
	})
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a review opened on %s and filed after %s replaced it = %v, want a conflict", opened.Key, next.Key, err)
	}
}

// Two admins add a template for one outcome at once. One wins and the other
// gets a conflict. The outcome still asks one template.
func TestTwoConcurrentAddsForOneOutcomeLeaveOneActiveTemplate(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	keepReviewTemplates(t)
	ctx := reviewTemplateAdmin(e)
	asked := liveTemplate(ctx, t, e, "won")
	release := holdRow(t, `SELECT 1 FROM activity_review_template WHERE id = $1 FOR UPDATE`, ids.UUID(asked.Id))

	results := make(chan error, 2)
	for i, label := range []string{"Racing win review", "Other racing win review"} {
		returned := make(chan struct{})
		go func() {
			defer close(returned)
			_, err := e.Activities.CreateReviewTemplate(ctx, activitiesapi.CreateActivityReviewTemplateRequest{
				Label: label, Outcome: "won",
				Questions: []commonapi.ReviewQuestion{{Key: "why", Label: "Why?", Type: "text", Required: true}},
			})
			results <- err
		}()
		waitForRetireWaiters(t, i+1, returned)
	}
	release()

	var conflicts, added int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			added++
		case errors.Is(err, apperrors.ErrConflict):
			conflicts++
		default:
			t.Fatalf("a concurrent add answered %v, want success or a conflict", err)
		}
	}
	if added != 1 || conflicts != 1 {
		t.Fatalf("concurrent adds: %d added, %d conflicts, want one of each", added, conflicts)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM activity_review_template WHERE outcome = 'won' AND active`); got != 1 {
		t.Fatalf("active won templates = %d, want 1", got)
	}
}

// waitForRetireWaiters waits until n adds are parked on the held template row.
func waitForRetireWaiters(t *testing.T, n int, returned <-chan struct{}) {
	t.Helper()
	conn := freshConnection(t)
	testdb.WaitForContention(t, returned,
		"an add finished while the asked template was held, so it never tried to retire it",
		"an add never queued on the asked template",
		func(ctx context.Context) (bool, error) {
			if _, err := conn.Exec(ctx, `SELECT pg_stat_clear_snapshot()`); err != nil {
				return false, err
			}
			var waiting int
			err := conn.QueryRow(ctx, `
				SELECT count(*) FROM pg_stat_activity
				 WHERE datname = current_database() AND wait_event_type = 'Lock'
				   AND query LIKE '%UPDATE activity_review_template SET active = false%'`).Scan(&waiting)
			return waiting >= n, err
		})
}
