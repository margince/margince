// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestReviewedClassificationCanBeNarrowedToChosenMail(t *testing.T) {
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
		activity, _, err := e.Activities.LogActivity(system, activities.LogActivityInput{Kind: "email", Direction: new("inbound"), Subject: new(fmt.Sprintf("Update %d", i)), Body: new("The monthly report. No response is needed."), Source: "seed", OccurredAt: &when})
		if err != nil {
			t.Fatal(err)
		}
		mail[i] = ids.UUID(activity.Id)
		if wrote, err := store.SetOwedVerdict(system, mail[i], activities.OwedVerdictAsksUs, "old-rules", now); err != nil || !wrote {
			t.Fatalf("seed verdict: %v %v", wrote, err)
		}
	}
	server := &Server{dataTaskHandlers: dataTaskHandlers{pool: e.Pool, clock: func() time.Time { return now }}, log: slog.Default()}
	WithHomeRepairClassifier(&owedBrainStub{verdict: activities.OwedVerdictInformsUs, confidence: 0.95})(server, e.Pool)
	preview := func(body string) (int, []crmcontracts.HomeRepairTask) {
		response := httptest.NewRecorder()
		server.dataTaskHandlers.PreviewHomeRepair(response, httptest.NewRequest(http.MethodPost, "/v1/admin/home-repair/preview", bytes.NewBufferString(body)).WithContext(operator))
		var wire crmcontracts.HomeRepairReview
		if response.Code == http.StatusOK {
			if err := json.Unmarshal(response.Body.Bytes(), &wire); err != nil {
				t.Fatal(err)
			}
		}
		return response.Code, wire.Tasks
	}
	for name, tc := range map[string]struct {
		body string
		want int
		ids  []ids.UUID
	}{
		"everything":    {`{"source":"verdict","limit":25}`, 2, nil},
		"by id":         {fmt.Sprintf(`{"source":"verdict","limit":25,"activity_ids":[%q]}`, mail[1]), 1, []ids.UUID{mail[1]}},
		"recent window": {fmt.Sprintf(`{"source":"verdict","limit":25,"occurred_from":%q}`, now.AddDate(0, -1, 0).Format(time.RFC3339)), 1, []ids.UUID{mail[0]}},
		"older window":  {fmt.Sprintf(`{"source":"verdict","limit":25,"occurred_to":%q}`, now.AddDate(0, -1, 0).Format(time.RFC3339)), 1, []ids.UUID{mail[1]}},
		"empty window":  {fmt.Sprintf(`{"source":"verdict","limit":25,"occurred_from":%q}`, now.AddDate(1, 0, 0).Format(time.RFC3339)), 0, nil},
	} {
		code, tasks := preview(tc.body)
		if code != http.StatusOK || len(tasks) != tc.want {
			t.Fatalf("%s: status %d with %d tasks, want %d", name, code, len(tasks), tc.want)
		}
		for i, id := range tc.ids {
			if ids.UUID(tasks[i].Id) != id || tasks[i].Action != crmcontracts.HomeRepairTaskActionReclassifyMessage {
				t.Fatalf("%s: task %d is %+v", name, i, tasks[i])
			}
		}
	}
	if code, _ := preview(fmt.Sprintf(`{"source":"task","limit":25,"activity_ids":[%q]}`, mail[0])); code != http.StatusBadRequest {
		t.Fatalf("a narrowed scope on another source answered %d, want 400", code)
	}
}
