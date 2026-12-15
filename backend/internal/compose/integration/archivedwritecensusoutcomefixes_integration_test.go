// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The census requests of the Home call outcome. Its write acts on a deal or
// lead the caller owns. It also acts on the task Home shows for that row.
// Each place needs those records around the census record.

import (
	"context"
	"net/http"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// censusRecordArchived is whether the census record of the place is archived.
func censusRecordArchived(b *requestBuilder, table string) bool {
	var archived bool
	query := `SELECT archived_at IS NOT NULL FROM ` + table + ` WHERE id = $1`
	if err := b.e.Pool.QueryRow(context.Background(), query, b.archived).Scan(&archived); err != nil {
		b.t.Fatalf("reading whether the census %s is archived: %v", table, err)
	}
	return archived
}

// outcomeDeal makes an open deal of a company. The caller owns it, or owner does.
func outcomeDeal(b *requestBuilder, owner string) (deal, company string) {
	stages := apptest.DefaultPipeline(b.t, b.e)
	company = b.liveRecord("archiveCompany")
	deal = made(b.t, b.e, "/v1/deals", AnyMap{
		"name": "Census outcome deal", "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "source": "manual",
		"company_id": company, "owner_id": owner,
	}).ID
	return deal, company
}

// outcomeTask makes the open task Home shows for the deal, overdue by half an
// hour, and assigns it to the caller.
func outcomeTask(b *requestBuilder, deal string) string {
	return made(b.t, b.e, "/v1/tasks", AnyMap{
		"assignee_id": b.me, "subject": "Census call", "source": "manual", "due_at": clocktest.Now(b.t).Add(-30 * time.Minute).Format(time.RFC3339), "due_has_time": true,
		"links": []AnyMap{{"entity_type": "deal", "entity_id": deal}},
	}).ID
}

// callOutcomeRequest completes the request of recordCallOutcome. It names a
// deal with the open task Home shows. A lead is made the caller's own.
func callOutcomeRequest(b *requestBuilder, req *censusRequest) {
	body := req.fields()
	switch b.place.at {
	case "item.id":
		if b.kind == "lead" {
			if _, err := b.e.Pool.Exec(context.Background(), `UPDATE lead SET owner_id = $1 WHERE id = $2`, b.me, b.archived); err != nil {
				b.t.Fatalf("giving the census lead to the caller: %v", err)
			}
		}
	case "task_id":
		deal, _ := outcomeDeal(b, b.me)
		task := outcomeTask(b, deal)
		if censusRecordArchived(b, "activity") {
			mustCall(b.t, b.e, "DELETE", "/v1/activities/"+task, nil, http.StatusOK, nil)
		}
		body["item"] = AnyMap{"id": deal, "kind": "deal"}
		body["task_id"], req.subject = task, task
	case "contact_id":
		deal, company := outcomeDeal(b, b.me)
		body["item"] = AnyMap{"id": deal, "kind": "deal"}
		if !censusRecordArchived(b, "contact") {
			mustCall(b.t, b.e, "POST", "/v1/relationships",
				AnyMap{"kind": "employment", "contact_id": b.archived, "company_id": company, "source": "manual"}, http.StatusCreated, nil)
		} else if _, err := b.e.Pool.Exec(context.Background(), `
			INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
			VALUES ('employment', $1, $2, 'manual', 'human:census')`, b.archived, company); err != nil {
			b.t.Fatalf("employing the archived census contact: %v", err)
		}
	}
}

// undoCallOutcomeRequest names a call that an outcome logged. The call is
// archived when the census record is, as an undo archives it.
func undoCallOutcomeRequest(b *requestBuilder, req *censusRequest) {
	deal, _ := outcomeDeal(b, b.me)
	task := outcomeTask(b, deal)
	var result crmcontracts.CallOutcomeResult
	body := AnyMap{"outcome": "no_answer", "item": AnyMap{"id": deal, "kind": "deal"}, "task_id": task}
	if status := b.e.Call(b.t, "POST", "/v1/home/call-outcomes", body, map[string]string{"Idempotency-Key": ids.NewV7().String()}, &result); status != http.StatusOK ||
		result.Receipt == nil {
		b.t.Fatalf("recording the census outcome → %d %+v, want 200 with a receipt", status, result)
	}
	call := result.Receipt.CallId.String()
	if censusRecordArchived(b, "activity") {
		mustCall(b.t, b.e, "DELETE", "/v1/activities/"+call, nil, http.StatusOK, nil)
	}
	req.fields()["call_id"], req.subject = call, call
}
