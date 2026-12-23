// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A lead fact quotes the subject of the lead's next open task. When the message
// that task was filed from is erased, the review that quoted it must go too.
func TestHomeReviewQuotingALeadsTaskGoesWithTheMessageTheTaskCameFrom(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	owner := re.sessionUser(t)
	setReviewHours(t, re)
	const teammate = "teammate@example.test"
	colleague := re.colleague(t, teammate)
	apptest.AssignRoleTo(t, re.AppEnv, teammate, "rep")
	now := time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC)
	call := func(method, path string, body, out any, want int) {
		t.Helper()
		if status := re.Call(t, method, "/v1/"+path, body, nil, out); status != want {
			t.Fatalf("%s %s returned %d", method, path, status)
		}
	}
	var lead struct{ ID string }
	call(http.MethodPost, "leads", integration.AnyMap{"owner_id": owner.String(), "source": "manual", "email": "buyer@acre.test", "full_name": "Casey Lane"}, &lead, http.StatusCreated)
	links := []integration.AnyMap{{"entity_type": "lead", "entity_id": lead.ID}}
	note := func(subject string, at time.Time) string {
		t.Helper()
		var saved struct{ ID string }
		call(http.MethodPost, "activities", integration.AnyMap{"kind": "note", "subject": subject, "body": subject, "occurred_at": at.Format(time.RFC3339), "source": "manual", "links": links}, &saved, http.StatusCreated)
		if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET created_at=occurred_at WHERE id=$1`, saved.ID); err != nil {
			t.Fatal(err)
		}
		return saved.ID
	}
	message := note("Casey wants a quote for 40 level sensors.", now.Add(-48*time.Hour))
	const taskSubject = "Quote Casey forty level sensors"
	var task struct{ ID string }
	call(http.MethodPost, "activities", integration.AnyMap{
		"kind": "task", "source": "manual", "subject": taskSubject, "assignee_id": colleague.String(),
		"source_activity_id": message, "links": links,
	}, &task, http.StatusCreated)
	// Later touches take the lead's citation slots, as a busy lead's do.
	for i, subject := range []string{"Casey called back.", "Casey shared the floor plan.", "Casey confirmed the site visit."} {
		note(subject, now.Add(time.Duration(i-3)*time.Hour))
	}
	call(http.MethodPut, "me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, http.StatusOK)
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Send Casey the sensor quote.","review":"","lead_intent":"prospect"}]}}`)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	calls := re.brain.Calls()
	if len(calls) != 1 || !strings.Contains(string(calls[0].Payload), taskSubject) {
		t.Fatalf("the review did not quote the lead's task: %d calls", len(calls))
	}
	var dependsOnTask bool
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT result->'activity_sources' ? $2 FROM home_review WHERE user_id=$1`,
		owner, task.ID).Scan(&dependsOnTask); err != nil {
		t.Fatalf("no review published: %v", err)
	}
	if !dependsOnTask {
		t.Errorf("the review quotes task %s but its sources omit the task", task.ID)
	}
	reviewWriter(t, re)(`UPDATE activity SET archived_at=now() WHERE id=@id`, pgx.NamedArgs{"id": message})
	checkAdvice(t, re, now, hiddenAdvice, 1)
	purgeActivity(t, re, ids.MustParse(message), privacy.PurgeMailboxDeletion)
	assertReviewRemoved(t, re)
}
