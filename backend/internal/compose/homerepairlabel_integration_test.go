// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestReviewedLabelRewritesOnlyWhatTheRecordProves(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	now := clocktest.Now(t).UTC().Truncate(time.Second)
	permissions := integration.AdminPerms
	permissions.Objects = maps.Clone(permissions.Objects)
	permissions.Objects["data_task"] = principal.ObjectGrant{Read: true, Update: true}
	operator := e.As(e.AdminUser, nil, permissions)
	e.GrantRole(t, e.AdminUser, "admin")
	e.WsExec(t, `UPDATE role SET permissions=jsonb_set(permissions,'{objects,data_task}','{"read":true,"update":true,"create":false,"delete":false}'::jsonb) WHERE key='admin'`)
	system := principal.SystemActing(operator, "system:review-fixture")
	store := activities.NewStore(e.DB())
	var proven, bare ids.UUID
	var versions [2]int64
	for i, target := range []*ids.UUID{&proven, &bare} {
		when := now.AddDate(0, -i, 0)
		activity, _, err := e.Activities.LogActivity(system, activities.LogActivityInput{Kind: "email", Direction: new("inbound"), Subject: new(fmt.Sprintf("Visit %d", i)), Body: new("Could we meet on Tuesday at two?"), Source: "seed", OccurredAt: &when})
		if err != nil {
			t.Fatal(err)
		}
		*target, versions[i] = ids.UUID(activity.Id), int64(e.WsCount(t, "SELECT version FROM activity WHERE id=@id", pgx.NamedArgs{"id": ids.UUID(activity.Id)}))
	}
	// The pair path writes a label and a reply verdict in one step, which proves it.
	if wrote, err := store.SetCaptureLabelAndReply(system, proven, "other", versions[0], activities.ReplyVerdictNeutral, "old-model"); err != nil || !wrote {
		t.Fatalf("seed proven label: %v %v", wrote, err)
	}
	// A label alone leaves no record, so it is protected.
	if wrote, err := store.SetCaptureLabel(system, bare, "other", versions[1]); err != nil || !wrote {
		t.Fatalf("seed bare label: %v %v", wrote, err)
	}
	brain := replyReviewBrain{text: `{"results":[{"id":"m1","label":"meeting","confidence":0.95,"reply":"neutral"}]}`}
	server := &Server{dataTaskHandlers: dataTaskHandlers{pool: e.Pool, clock: func() time.Time { return now }, replyBrain: brain}, log: slog.Default()}
	preview := func(id ids.UUID) (int, []identityapi.HomeRepairTask) {
		body := fmt.Sprintf(`{"source":"label","limit":25,"activity_ids":[%q]}`, id)
		response := httptest.NewRecorder()
		server.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(body)).WithContext(operator))
		var wire identityapi.HomeRepairReview
		if response.Code == http.StatusOK {
			if err := json.Unmarshal(response.Body.Bytes(), &wire); err != nil {
				t.Fatal(err)
			}
		}
		return response.Code, wire.Tasks
	}
	response := httptest.NewRecorder()
	server.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(`{"source":"label","limit":25}`)).WithContext(operator))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("an unnarrowed label review answered %d, want 400", response.Code)
	}
	if _, tasks := preview(bare); len(tasks) != 1 || tasks[0].Action != identityapi.HomeRepairTaskActionHumanReview || tasks[0].Reason != "human_changed_or_provenance_missing" {
		t.Fatalf("a label with no record is not protected: %+v", tasks)
	}
	code, tasks := preview(proven)
	if code != http.StatusOK || len(tasks) != 1 || tasks[0].Action != identityapi.HomeRepairTaskActionReclassifyMessage || tasks[0].BeforeLabel == nil || *tasks[0].AfterLabel != "meeting" {
		t.Fatalf("proven label: status %d tasks %+v", code, tasks)
	}
	activateReviewedLabel(operator, system, t, e, now, proven, brain)
	if e.WsCount(t, "SELECT count(*) FROM activity WHERE id=@id AND capture_label='meeting'", pgx.NamedArgs{"id": proven}) != 1 ||
		e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type='activity' AND entity_id=@id AND before->>'capture_label'='other' AND after->>'capture_label'='meeting' AND evidence->>'reviewed_label'='true'`, pgx.NamedArgs{"id": proven}) != 1 {
		t.Fatal("the rewrite left no label or audit entry with the before image")
	}
	// The rewrite's own audit entry proves the label for the next review.
	if _, tasks := preview(proven); len(tasks) != 1 || tasks[0].Reason == "human_changed_or_provenance_missing" {
		t.Fatalf("a reviewed label cannot be proven again: %+v", tasks)
	}
	e.WsExec(t, "UPDATE activity SET capture_labeled_at=capture_labeled_at+interval '1 second' WHERE id=@id", pgx.NamedArgs{"id": proven})
	if _, tasks := preview(proven); len(tasks) != 1 || tasks[0].Reason != "human_changed_or_provenance_missing" {
		t.Fatalf("a label touched since its record is not protected: %+v", tasks)
	}
}

func activateReviewedLabel(operator, system context.Context, t *testing.T, e *integration.Env, now time.Time, id ids.UUID, brain completer) {
	t.Helper()
	clock := func() time.Time { return now }
	review, err := previewHomeRepairLabels(operator, e.Pool, brain, ids.Nil, activities.OwedReviewScope{IDs: []ids.UUID{id}}, 25, now, clock)
	if err != nil || review.PreviewToken == "" {
		t.Fatalf("review: %+v %v", review, err)
	}
	engine, err := datatask.New(e.Pool, []datatask.Task{homeRepairDataTask(e.Pool, clock)}, "test", clock, func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(system); err != nil {
		t.Fatal(err)
	}
	if err := engine.Activate(operator, homeRepairTaskID, "reviewed_tasks", 1, review); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Execute(system); err != nil {
		t.Fatal(err)
	}
}
