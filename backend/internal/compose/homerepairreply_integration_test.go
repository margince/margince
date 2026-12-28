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

func TestReviewedReplyVerdictIsNarrowedAndProtected(t *testing.T) {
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
	var mail [2]ids.UUID
	for i := range mail {
		when := now.AddDate(0, -i*4, 0)
		activity, _, err := e.Activities.LogActivity(system, activities.LogActivityInput{Kind: "email", Direction: new("inbound"), Subject: new(fmt.Sprintf("Offer %d", i)), Body: new("Yes, please go ahead with the offer."), Source: "seed", OccurredAt: &when})
		if err != nil {
			t.Fatal(err)
		}
		mail[i] = ids.UUID(activity.Id)
		if wrote, err := store.SetReplyVerdict(system, mail[i], activities.ReplyVerdictNeutral, "old-model"); err != nil || !wrote {
			t.Fatalf("seed verdict: %v %v", wrote, err)
		}
	}
	e.WsExec(t, `INSERT INTO capture_import(activity_id,user_id,posture_at_import) VALUES (@id,@reader,'classified')`, pgx.NamedArgs{"id": mail[1], "reader": e.AdminUser})
	snap, err := store.MailSnapshot(operator, mail[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveMailPrediction(operator, mail[1], activities.MailDecisionKey{Digest: snap.Evidence.Digest}, activities.MailAssessment{Work: "work", Origin: "machine", Reason: "decision", Confidence: 95}); err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `UPDATE capture_import SET mail_due_at=NULL WHERE activity_id=@id`, pgx.NamedArgs{"id": mail[1]})
	brain := replyReviewBrain{text: `{"results":[{"id":"m1","label":"other","confidence":0.95,"reply":"positive"}]}`}
	server := &Server{dataTaskHandlers: dataTaskHandlers{pool: e.Pool, clock: func() time.Time { return now }, replyBrain: brain}, log: slog.Default()}
	preview := func(body string) (int, []identityapi.HomeRepairTask) {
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
	if code, _ := preview(`{"source":"reply","limit":25}`); code != http.StatusBadRequest {
		t.Fatalf("an unnarrowed reply review answered %d, want 400", code)
	}
	code, tasks := preview(fmt.Sprintf(`{"source":"reply","limit":25,"activity_ids":[%q]}`, mail[1]))
	if code != http.StatusOK || len(tasks) != 1 || tasks[0].Action != identityapi.HomeRepairTaskActionReclassifyMessage || ids.UUID(tasks[0].Id) != mail[1] {
		t.Fatalf("by id: status %d tasks %+v", code, tasks)
	}
	if code, tasks := preview(fmt.Sprintf(`{"source":"reply","limit":25,"occurred_from":%q}`, now.AddDate(0, -1, 0).Format(time.RFC3339))); code != http.StatusOK || len(tasks) != 1 || ids.UUID(tasks[0].Id) != mail[0] {
		t.Fatalf("window: status %d tasks %+v", code, tasks)
	}
	review, err := previewHomeRepairReplies(operator, e.Pool, brain, ids.Nil, activities.OwedReviewScope{IDs: []ids.UUID{mail[1]}}, 25, now, func() time.Time { return now })
	if err != nil || review.PreviewToken == "" {
		t.Fatalf("review: %+v %v", review, err)
	}
	engine, err := datatask.New(e.Pool, []datatask.Task{homeRepairDataTask(e.Pool, func() time.Time { return now })}, "test", func() time.Time { return now }, func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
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
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at<=now() AND NOT mail_waiting`, pgx.NamedArgs{"id": mail[1]}) != 1 {
		t.Fatal("repair did not wake the completed assessment")
	}
	if e.WsCount(t, "SELECT count(*) FROM activity WHERE id=@id AND reply_verdict='positive' AND reply_verdict_by=@by", pgx.NamedArgs{"id": mail[1], "by": activities.ReviewedReplyClassifier}) != 1 ||
		e.WsCount(t, "SELECT count(*) FROM activity_reply_verdict_history WHERE activity_id=@id AND verdict='positive' AND NOT is_human", pgx.NamedArgs{"id": mail[1]}) != 1 {
		t.Fatal("the rewrite left no verdict or history row")
	}
	if _, tasks := preview(fmt.Sprintf(`{"source":"reply","limit":25,"activity_ids":[%q]}`, mail[1])); len(tasks) != 1 || tasks[0].Action != identityapi.HomeRepairTaskActionHumanReview || tasks[0].Reason != "human_changed_or_provenance_missing" {
		t.Fatalf("a rewritten verdict is not protected: %+v", tasks)
	}
	e.WsExec(t, "UPDATE activity SET reply_verdict_by='unrecorded' WHERE id=@id", pgx.NamedArgs{"id": mail[0]})
	if _, tasks := preview(fmt.Sprintf(`{"source":"reply","limit":25,"activity_ids":[%q]}`, mail[0])); len(tasks) != 1 || tasks[0].Action != identityapi.HomeRepairTaskActionHumanReview || tasks[0].Reason != "human_changed_or_provenance_missing" {
		t.Fatalf("a verdict without matching machine history is not protected: %+v", tasks)
	}
	e.WsExec(t, "UPDATE activity SET reply_verdict_by='old-model' WHERE id=@id", pgx.NamedArgs{"id": mail[0]})
	e.WsExec(t, "INSERT INTO activity_reply_verdict_history (activity_id, verdict, decided_by, is_human) SELECT id, reply_verdict, reply_verdict_by, false FROM activity WHERE id=@id", pgx.NamedArgs{"id": mail[0]})
	if _, tasks := preview(fmt.Sprintf(`{"source":"reply","limit":25,"activity_ids":[%q]}`, mail[0])); len(tasks) != 1 || tasks[0].Action != identityapi.HomeRepairTaskActionHumanReview || tasks[0].Reason != "human_changed_or_provenance_missing" {
		t.Fatalf("a verdict whose history is not its own latest write is not protected: %+v", tasks)
	}
	if err := store.CorrectReplyVerdict(operator, mail[0], new(activities.ReplyVerdictNegative)); err != nil {
		t.Fatal(err)
	}
	if _, tasks := preview(fmt.Sprintf(`{"source":"reply","limit":25,"activity_ids":[%q]}`, mail[0])); len(tasks) != 1 || tasks[0].Reason != "human_changed_or_provenance_missing" {
		t.Fatalf("a human correction is not protected: %+v", tasks)
	}
	e.WsExec(t, `UPDATE activity SET audience='participants' WHERE id=@id`, pgx.NamedArgs{"id": mail[0]})
	if code, tasks := preview(fmt.Sprintf(`{"source":"reply","limit":25,"activity_ids":[%q]}`, mail[0])); code != http.StatusOK || len(tasks) != 0 {
		t.Fatalf("private mail entered reply repair: %d %+v", code, tasks)
	}
}
