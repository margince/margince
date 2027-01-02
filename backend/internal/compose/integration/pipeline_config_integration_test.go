// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Pipeline/stage config (events.md §5.3b): renames and probability
// changes emit stage.updated, a reorder emits ONE pipeline.updated with
// the position delta, exactly one default pipeline survives promotion,
// and the deal-scoped stakeholder view rides the relationship table.

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

// configWrite is what one pipeline or stage change leaves. Its event and the
// audit row its trace names are both filed against the row it wrote.
type configWrite struct {
	event, entity, action, auditEntity string
}

// assertConfigWriteReadsBack reads the newest w.event on w.entity and the audit
// row its trace names. The row that audit row names must share their transaction.
func assertConfigWriteReadsBack(t *testing.T, owner *pgx.Conn, w configWrite) {
	t.Helper()
	ctx := context.Background()
	var eventXact, auditXact, action, entityType, entityID string
	if err := owner.QueryRow(ctx, `
		SELECT o.xmin::text, a.xmin::text, a.action, a.entity_type, a.entity_id::text
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		 WHERE o.envelope->>'type' = $1 AND o.envelope #>> '{entity,id}' = $2
		 ORDER BY o.seq DESC LIMIT 1`, w.event, w.entity).Scan(
		&eventXact, &auditXact, &action, &entityType, &entityID); err != nil {
		t.Fatalf("reading back the %s event on %s with its audit row: %v", w.event, w.entity, err)
	}
	if action != w.action || entityType != w.auditEntity || entityID != w.entity {
		t.Fatalf("the %s event names an audit row of %s on %s %s, want %s on %s %s",
			w.event, action, entityType, entityID, w.action, w.auditEntity, w.entity)
	}
	var rowXact string
	if err := owner.QueryRow(ctx, `SELECT xmin::text FROM `+pgx.Identifier{w.auditEntity}.Sanitize()+
		` WHERE id = $1`, entityID).Scan(&rowXact); err != nil {
		t.Fatalf("reading the %s row the %s audit names: %v", w.auditEntity, w.event, err)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("%s: the row, audit and event were written by transactions %s, %s and %s; they must be one",
			w.event, rowXact, auditXact, eventXact)
	}
}

func TestPipelineStageConfigLifecycle(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	apptest.BootstrapWorkspaceSession(t, e, "Cfg E2E", "cfg@fable.test", "Admin")

	var second struct {
		ID        string `json:"id"`
		IsDefault bool   `json:"is_default"`
	}
	if status := e.Call(t, "POST", "/v1/pipelines", AnyMap{
		"name": "Partnerships", "stages": []AnyMap{{"name": "Scout", "position": 1}},
	}, nil, &second); status != http.StatusCreated {
		t.Fatalf("create pipeline → %d", status)
	}
	assertConfigWriteReadsBack(t, e.Owner, configWrite{"pipeline.created", second.ID, "create", "pipeline"})

	// Promoting the new pipeline demotes the seeded default in one tx.
	if status := e.Call(t, "PATCH", "/v1/pipelines/"+second.ID, AnyMap{"is_default": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("promote default → %d", status)
	}
	var defaults int
	if err := e.Owner.QueryRow(t.Context(),
		`SELECT count(*) FROM pipeline WHERE is_default`).Scan(&defaults); err != nil {
		t.Fatal(err)
	}
	if defaults != 1 {
		t.Fatalf("%d default pipelines after promotion, want exactly 1", defaults)
	}
	assertConfigWriteReadsBack(t, e.Owner, configWrite{"pipeline.updated", second.ID, "update", "pipeline"})

	var stage struct {
		ID             string `json:"id"`
		WinProbability int    `json:"win_probability"`
	}
	if status := e.Call(t, "POST", "/v1/stages", AnyMap{
		"pipeline_id": second.ID, "name": "Signed", "position": 2, "semantic": "won",
	}, nil, &stage); status != http.StatusCreated {
		t.Fatalf("create stage → %d", status)
	}
	// A colliding position is a 409, not a 500.
	if status := e.Call(t, "POST", "/v1/stages", AnyMap{
		"pipeline_id": second.ID, "name": "Dup", "position": 2,
	}, nil, nil); status != http.StatusConflict {
		t.Fatalf("position collision → %d, want 409", status)
	}
	if stage.WinProbability != 100 {
		t.Fatalf("won stage minted with probability %d, the terminal rule says 100", stage.WinProbability)
	}
	assertConfigWriteReadsBack(t, e.Owner, configWrite{"stage.created", stage.ID, "create", "stage"})

	// Rename → stage.updated; reorder → ONE pipeline.updated.
	if status := e.Call(t, "PATCH", "/v1/stages/"+stage.ID, AnyMap{"name": "Closed Won"}, nil, nil); status != http.StatusOK {
		t.Fatalf("rename stage → %d", status)
	}
	if status := e.Call(t, "PATCH", "/v1/stages/"+stage.ID, AnyMap{"position": 5}, nil, nil); status != http.StatusOK {
		t.Fatalf("reorder stage → %d", status)
	}
	var stageUpdated, pipelineUpdated int
	if err := e.Owner.QueryRow(t.Context(),
		`SELECT count(*) FILTER (WHERE envelope->>'type' = 'stage.updated' AND strpos(envelope::text, $1) > 0),
		        count(*) FILTER (WHERE envelope->>'type' = 'pipeline.updated')
		 FROM event_outbox`, stage.ID).Scan(&stageUpdated, &pipelineUpdated); err != nil {
		t.Fatal(err)
	}
	if stageUpdated != 1 || pipelineUpdated < 2 { // promotion + reorder
		t.Fatalf("config events: stage.updated=%d pipeline.updated=%d, want 1 and ≥2", stageUpdated, pipelineUpdated)
	}

	// Scout, the born Won and Lost, and the Won created above.
	var stages struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/stages?pipeline_id="+second.ID, nil, nil, &stages); status != http.StatusOK || len(stages.Data) != 4 {
		t.Fatalf("list stages → %d %+v", status, stages)
	}
	if status := e.Call(t, "GET", "/v1/stages/"+stage.ID, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("get stage → %d", status)
	}

	// Removing an empty open stage and retiring a pipeline that is not the
	// default each commit their own row, audit and event.
	var retiring struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/pipelines", AnyMap{
		"name": "Retiring", "stages": []AnyMap{{"name": "Scout", "position": 1}, {"name": "Pitch", "position": 2}},
	}, nil, &retiring); status != http.StatusCreated {
		t.Fatalf("create the pipeline to retire → %d", status)
	}
	pitch := readStages(t, e, retiring.ID)[1]
	if status := e.Call(t, "DELETE", "/v1/stages/"+pitch.ID, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("remove the empty %q stage → %d", pitch.Name, status)
	}
	assertConfigWriteReadsBack(t, e.Owner, configWrite{"stage.archived", pitch.ID, "archive", "stage"})
	if status := e.Call(t, "DELETE", "/v1/pipelines/"+retiring.ID, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("retire pipeline → %d", status)
	}
	assertConfigWriteReadsBack(t, e.Owner, configWrite{"pipeline.archived", retiring.ID, "archive", "pipeline"})
}

func TestDealStakeholdersView(t *testing.T) {
	t.Parallel()
	e := setupRelationships(t)
	var pipelines struct {
		Data []struct {
			ID     string `json:"id"`
			Stages []struct {
				ID string `json:"id"`
			} `json:"stages"`
		} `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/pipelines", nil, nil, &pipelines); status != http.StatusOK {
		t.Fatalf("pipelines → %d", status)
	}
	var deal struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/deals", AnyMap{
		"source": "manual",
		"name":   "Stakeholder Deal", "pipeline_id": pipelines.Data[0].ID,
		"stage_id": pipelines.Data[0].Stages[0].ID,
	}, nil, &deal); status != http.StatusCreated {
		t.Fatalf("create deal → %d", status)
	}
	if status := e.Call(t, "POST", "/v1/relationships", AnyMap{
		"kind": "deal_stakeholder", "deal_id": deal.ID, "contact_id": e.contactID,
		"role": "champion", "source": "manual",
	}, nil, nil); status != http.StatusCreated {
		t.Fatalf("create stakeholder → %d", status)
	}

	var stakeholders struct {
		Data []struct {
			Role string `json:"role"`
		} `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/deals/"+deal.ID+"/stakeholders", nil, nil, &stakeholders); status != http.StatusOK {
		t.Fatalf("stakeholders → %d", status)
	}
	if len(stakeholders.Data) != 1 || stakeholders.Data[0].Role != "champion" {
		t.Fatalf("stakeholder view: %+v", stakeholders)
	}
	// An unknown deal answers absent, not an empty page.
	if status := e.Call(t, "GET", "/v1/deals/00000000-0000-7000-8000-00000000dead/stakeholders", nil, nil, nil); status != http.StatusNotFound {
		t.Fatalf("unknown deal stakeholders → %d, want 404", status)
	}
}

// A pipeline created with its closing pair needs no pipeline_id for them (the
// pipeline does not exist yet) and still accepts one from an older client, and a
// won stage sent without odds takes 100 as createStage fills it, rather than
// tripping the terminal-odds CHECK.
func TestANewPipelinesClosingPairTakesItsPinnedOddsAndToleratesAPipelineID(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	apptest.BootstrapWorkspaceSession(t, e, "Pipeline Close", "pipeline-close@fable.test", "Admin")
	var created struct {
		ID string `json:"id"`
	}
	if status := e.Call(t, "POST", "/v1/pipelines", AnyMap{
		"name": "Partnerships",
		"stages": []AnyMap{
			{"name": "Won", "semantic": "won"},
			{"name": "Lost", "semantic": "lost", "pipeline_id": "00000000-0000-4000-8000-000000000000"},
		},
	}, nil, &created); status != http.StatusCreated {
		t.Fatalf("create a pipeline with its closing pair → %d, want 201", status)
	}
	var listed struct {
		Data []struct {
			Semantic       string `json:"semantic"`
			WinProbability int    `json:"win_probability"`
		} `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/stages?pipeline_id="+created.ID, nil, nil, &listed); status != http.StatusOK {
		t.Fatalf("listing the new pipeline's stages → %d", status)
	}
	stages := listed.Data
	odds := map[string]int{}
	for _, s := range stages {
		odds[s.Semantic] = s.WinProbability
	}
	if len(stages) != 2 || odds["won"] != 100 || odds["lost"] != 0 {
		t.Fatalf("the closing pair reads %+v, want won at 100 and lost at 0", stages)
	}
	// Its opening stages keep the shape every later ladder write keeps.
	var problem struct {
		Details struct {
			Errors []struct {
				Field string `json:"field"`
				Code  string `json:"code"`
			} `json:"errors"`
		} `json:"details"`
	}
	status := e.Call(t, "POST", "/v1/pipelines", AnyMap{
		"name":   "Upside Down",
		"stages": []AnyMap{{"name": "Won", "semantic": "won"}, {"name": "Pitch"}},
	}, nil, &problem)
	if refusals := problem.Details.Errors; status != http.StatusUnprocessableEntity || len(refusals) != 1 ||
		refusals[0].Field != "stages" || refusals[0].Code != "closing_stage_before_open" {
		t.Fatalf("a pipeline opening on its won stage → %d %+v, want 422 closing_stage_before_open on stages", status, problem)
	}
}
