// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/costestimate"
	"github.com/margince/margince/backend/internal/compose/integration"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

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
	}
	server := &Server{dataTaskHandlers: dataTaskHandlers{pool: e.Pool, clock: func() time.Time { return now }, owedEstimator: fakeOwedEstimator{cost: costestimate.BackfillCost{Currency: "USD", Quality: costestimate.QualityHeuristic}}}}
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
	for body, want := range map[string]int{
		`{"source":"verdict","limit":25,"estimate_only":true}`:                                           2,
		fmt.Sprintf(`{"source":"verdict","limit":25,"estimate_only":true,"activity_ids":[%q]}`, mail[1]): 1,
		fmt.Sprintf(`{"source":"verdict","limit":25,"estimate_only":true,"reader_id":%q}`, e.AdminUser):  0,
	} {
		got := preview(body)
		if got.Estimate == nil || got.Estimate.Activities != want || len(got.Tasks) != 0 || got.PreviewToken != nil {
			t.Fatalf("%s: %+v, want an estimate of %d and no tasks or token", body, got, want)
		}
	}
	if got := preview(fmt.Sprintf(`{"source":"verdict","limit":25,"reader_id":%q}`, e.AdminUser)); len(got.Tasks) != 0 {
		t.Fatalf("a reader whose mailbox imported nothing reviewed %d tasks, want none", len(got.Tasks))
	}
}
