// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// The Progress work list names a deal's next task as History does: a task
// Margince wrote reads in the language the screen asks for.
func TestTheProgressWorkListNamesATaskMarginceWroteInTheReadersLanguage(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	stages := apptest.DiscoverSeededPipeline(t, e)
	deal := createdID(t, e, "/v1/deals", AnyMap{
		"name": "Open with a written task", "pipeline_id": stages.PipelineID, "stage_id": stages.Open,
		"source": "manual", "amount_minor": 50_000, "currency": "EUR",
	})
	ctx := e.DealWriterContext(t)
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("missing actor")
	}
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true, Create: true}
	actor.UserID = ids.MustParse(signedInUser(t, e))
	actor.ID = "human:" + actor.UserID.String()
	subject := systemtext.Literal("automation.new_lead")
	if _, _, err := activities.NewStore(e.DB()).LogActivity(principal.WithActor(ctx, actor), activities.LogActivityInput{
		Kind: "task", Subject: &subject, Source: "manual", AssigneeID: new(ids.From[ids.UserKind](actor.UserID)),
		SystemText: &systemtext.Message{Subject: systemtext.Sentence("automation.new_lead")},
		Links:      []activities.ActivityLinkInput{{EntityType: "deal", EntityID: ids.MustParse(deal)}},
	}); err != nil {
		t.Fatal(err)
	}

	var work reportsapi.SalesProgressDealPage
	if status := e.Call(t, "GET", "/v1/analytics/progress/deals?limit=10", nil,
		map[string]string{"X-Margince-Display-Locale": "de"}, &work); status != http.StatusOK {
		t.Fatalf("reading the work list → %d", status)
	}
	open := dealWorkOf(work, deal)
	if open == nil || open.NextTask == nil || open.NextTask.Subject != germanNewLeadTask {
		t.Errorf("the deal's next task = %+v, want %q", open, germanNewLeadTask)
	}
}

// The work list is one every reader of the deal gets, so it names no task that
// quotes a hidden mail.
func TestTheProgressWorkListNamesNoTaskThatQuotesAHiddenMail(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	stages := apptest.DiscoverSeededPipeline(t, e)
	deal := createdID(t, e, "/v1/deals", AnyMap{
		"name": "Open with a quoted mail", "pipeline_id": stages.PipelineID, "stage_id": stages.Open,
		"source": "manual", "amount_minor": 50_000, "currency": "EUR",
	})
	links := []AnyMap{{"entity_type": "deal", "entity_id": deal}}
	mail := createdID(t, e, "/v1/activities", AnyMap{"kind": "email", "subject": "Budget", "direction": "outbound", "source": "manual", "links": links})
	createdID(t, e, "/v1/activities", AnyMap{"kind": "task", "subject": "Offer for 40000", "source": "manual", "source_activity_id": mail, "links": links})

	next := func() *reportsapi.SalesProgressNextTask {
		t.Helper()
		var work reportsapi.SalesProgressDealPage
		if status := e.Call(t, "GET", "/v1/analytics/progress/deals?limit=10", nil, nil, &work); status != http.StatusOK {
			t.Fatalf("reading the work list → %d", status)
		}
		open := dealWorkOf(work, deal)
		if open == nil {
			t.Fatal("the deal left the work list")
		}
		return open.NextTask
	}
	if task := next(); task == nil || task.Subject != "Offer for 40000" {
		t.Fatalf("next task = %+v, want the one made from the mail", task)
	}
	if _, err := e.Owner.Exec(t.Context(), `UPDATE activity SET hidden_at = now() WHERE id = $1`, mail); err != nil {
		t.Fatal(err)
	}
	if task := next(); task != nil {
		t.Errorf("next task = %+v, want none while its mail is hidden", task)
	}
}
