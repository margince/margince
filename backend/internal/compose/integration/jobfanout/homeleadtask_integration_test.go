// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/clocktest"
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
	assertReviewProseScrubbed(t, re)
}

func TestHomeReviewKeepsAdviceBeyondTheQuietCardWindow(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	owner := re.sessionUser(t).String()
	now := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	create := func(name, email string) string {
		t.Helper()
		return re.created(t, "/v1/leads", integration.AnyMap{"owner_id": owner, "source": "manual", "email": email, "full_name": name})
	}
	target := create("Casey Lane", "casey@example.test")
	linked := func(id string) []integration.AnyMap {
		return []integration.AnyMap{{"entity_type": "lead", "entity_id": id}}
	}
	note := re.created(t, "/v1/activities", integration.AnyMap{"kind": "note", "source": "manual", "subject": "Budget review", "body": "Casey will revisit the purchase after the next budget meeting.", "occurred_at": now.Add(-time.Hour).Format(time.RFC3339), "links": linked(target)})
	reviewWriter(t, re)("UPDATE activity SET created_at=occurred_at WHERE id=@id", pgx.NamedArgs{"id": note})
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatal(status)
	}
	const why = "Casey is waiting for the next budget meeting."
	re.brain.Script(`{"final":{"first":"","decisions":[{"id":"f1","action":"routine","why":"` + why + `","lead_intent":"prospect"}]}}`)
	service := re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	if err := service.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	check := func(want bool, count int) {
		t.Helper()
		var lead commonapi.Lead
		if status := re.Call(t, http.MethodGet, "/v1/leads/"+target, nil, nil, &lead); status != http.StatusOK || lead.AssessmentReason == nil || *lead.AssessmentReason != why {
			t.Fatalf("Leads status %d, reason %v", status, lead.AssessmentReason)
		}
		var page commonapi.LeadListResponse
		if status := re.Call(t, http.MethodGet, "/v1/leads?owner_id="+owner+"&limit=100", nil, nil, &page); status != http.StatusOK || !slices.ContainsFunc(page.Data, func(l commonapi.Lead) bool {
			return l.Id.String() == target && l.AssessmentReason != nil && *l.AssessmentReason == why
		}) {
			t.Fatalf("personal queue lost the assessment, HTTP %d, %d rows", status, len(page.Data))
		}
		var home briefapi.HomeDeals
		if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &home); status != http.StatusOK || home.Leads.Folded == nil || home.Leads.Folded.Entries == nil || home.Leads.Folded.Count != count {
			t.Fatalf("Home status %d, rows %d, folded %+v", status, len(home.Leads.Rows), home.Leads.Folded)
		}
		found := false
		for _, entry := range *home.Leads.Folded.Entries {
			if entry.Id.String() == target {
				found = true
				if entry.AssessmentReason == nil || *entry.AssessmentReason != why || entry.LeadIntent == nil || *entry.LeadIntent != commonapi.LeadIntentProspect {
					t.Fatal("Home lost the saved assessment")
				}
			}
		}
		if found != want || len(re.brain.Calls()) != 1 {
			t.Fatalf("shown %t want %t, calls %d", found, want, len(re.brain.Calls()))
		}
	}
	check(true, 1)
	var other string
	today := clocktest.Now(t)
	for i := range contacts.QuietCardLimit {
		other = create(fmt.Sprintf("Buyer %d", i), fmt.Sprintf("buyer%d@example.test", i))
		re.created(t, "/v1/activities", integration.AnyMap{"kind": "task", "source": "manual", "subject": "Send proposal", "assignee_id": owner, "due_at": today.AddDate(0, 0, 7).Format(time.RFC3339), "links": linked(other)})
	}
	check(false, contacts.QuietCardLimit+1)
	re.created(t, "/v1/activities", integration.AnyMap{"kind": "task", "source": "manual", "subject": "Answer buyer", "assignee_id": owner, "due_at": today.Add(-time.Hour).Format(time.RFC3339), "links": linked(other)})
	check(true, contacts.QuietCardLimit)
}
