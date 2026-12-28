// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/costestimate"
	"github.com/margince/margince/backend/internal/compose/integration"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// unaskedBrain fails the test when anything reaches the model.
type unaskedBrain struct{ t *testing.T }

func (b unaskedBrain) Complete(context.Context, model.Request) (model.Response, error) {
	b.t.Error("an estimate asked the model")
	return model.Response{}, nil
}

func TestReviewedClassificationEstimatesAndNarrowsByReader(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	now := clocktest.Now(t).UTC().Truncate(time.Second)
	permissions := integration.AdminPerms
	permissions.Objects = maps.Clone(permissions.Objects)
	permissions.Objects["data_task"] = principal.ObjectGrant{Read: true, Update: true}
	operator := e.As(e.AdminUser, nil, permissions)
	system := principal.SystemActing(operator, "system:review-fixture")
	store := activities.NewStore(e.DB())
	var mail [2]ids.UUID
	for i := range mail {
		when := now.AddDate(0, -i*4, 0)
		activity, _, err := e.Activities.LogActivity(system, activities.LogActivityInput{Kind: "email", Direction: new("inbound"), Subject: new(fmt.Sprintf("Update %d", i)), Body: new("The monthly report."), Source: "seed", OccurredAt: &when})
		if err != nil {
			t.Fatal(err)
		}
		mail[i] = ids.UUID(activity.Id)
		if wrote, err := store.SetOwedVerdict(system, mail[i], activities.OwedVerdictAsksUs, "old-rules", now); err != nil || !wrote {
			t.Fatalf("seed verdict: %v %v", wrote, err)
		}
		if wrote, err := store.SetReplyVerdict(system, mail[i], activities.ReplyVerdictNeutral, "old-model"); err != nil || !wrote {
			t.Fatalf("seed reply verdict: %v %v", wrote, err)
		}
	}
	e.WsExec(t, `INSERT INTO capture_import(activity_id,user_id,posture_at_import) VALUES (@id,@reader,'classified')`, pgx.NamedArgs{"id": mail[1], "reader": e.Rep1})
	var asked costestimate.ReviewCall
	server := &Server{dataTaskHandlers: dataTaskHandlers{pool: e.Pool, clock: func() time.Time { return now }, replyBrain: unaskedBrain{t}, owedEstimator: fakeOwedEstimator{asked: &asked, cost: costestimate.BackfillCost{Currency: "USD", Quality: costestimate.QualityHeuristic}}}}
	preview := func(body string) identityapi.HomeRepairReview {
		response := httptest.NewRecorder()
		server.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(body)).WithContext(operator))
		var wire identityapi.HomeRepairReview
		if response.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", body, response.Code, response.Body.String())
		}
		if err := json.Unmarshal(response.Body.Bytes(), &wire); err != nil {
			t.Fatal(err)
		}
		return wire
	}
	month := now.AddDate(0, -1, 0).Format(time.RFC3339)
	for source, task := range map[string]ai.Task{repairSourceVerdict: ai.TaskOwedVerdict, repairSourceReply: ai.TaskCaptureClassify} {
		for bound, want := range map[string]int{
			fmt.Sprintf(`"activity_ids":[%q,%q]`, mail[0], mail[1]): 2,
			fmt.Sprintf(`"activity_ids":[%q]`, mail[1]):             1,
			fmt.Sprintf(`"occurred_from":%q`, month):                1,
			fmt.Sprintf(`"occurred_to":%q`, month):                  1,
			fmt.Sprintf(`"reader_id":%q`, e.Rep1):                   1,
			fmt.Sprintf(`"reader_id":%q`, e.AdminUser):              0,
		} {
			asked = costestimate.ReviewCall{}
			body := fmt.Sprintf(`{"source":%q,"limit":25,"estimate_only":true,%s}`, source, bound)
			got := preview(body)
			if got.Estimate == nil || got.Estimate.Activities != want || len(got.Tasks) != 0 || got.PreviewToken != nil {
				t.Fatalf("%s: %+v, want an estimate of %d and no tasks or token", body, got, want)
			}
			if asked.Task != task {
				t.Fatalf("%s: priced %q calls, want %q", body, asked.Task, task)
			}
		}
	}
	if got := preview(`{"source":"verdict","limit":25,"estimate_only":true}`); got.Estimate == nil || got.Estimate.Activities != 2 {
		t.Fatalf("an unbounded verdict estimate: %+v, want 2", got)
	}
	if got := preview(fmt.Sprintf(`{"source":"verdict","limit":25,"reader_id":%q}`, e.AdminUser)); len(got.Tasks) != 0 {
		t.Fatalf("a reader whose mailbox imported nothing reviewed %d tasks, want none", len(got.Tasks))
	}

	// Mail the review leaves out is left out of the count.
	e.WsExec(t, `UPDATE activity SET audience='participants' WHERE id=@id`, pgx.NamedArgs{"id": mail[0]})
	both := fmt.Sprintf(`"activity_ids":[%q,%q]`, mail[0], mail[1])
	if got := preview(`{"source":"reply","limit":25,"estimate_only":true,` + both + `}`); got.Estimate.Activities != 1 {
		t.Fatalf("private mail entered the reply estimate: %+v", got.Estimate)
	}
}
