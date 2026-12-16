// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestHomeReviewFollowsThePersonalGrantDayAndChanges(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	withoutProvider := re.svc
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	seller := re.asRep(re.sessionUser(t))
	now := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	tick := func() {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
	}
	grant := func(allow bool) {
		t.Helper()
		if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": allow}, nil, nil); status != http.StatusOK {
			t.Fatalf("Home review permission returned %d", status)
		}
	}
	read := func(ctx context.Context, want bool) homereview.Result {
		t.Helper()
		var got homereview.Result
		var found bool
		err := database.WithTx(ctx, re.pool, func(tx pgx.Tx) error {
			review, err := sellerday.HomeReviewTx(ctx, tx, now)
			if err != nil {
				return err
			}
			got, found, err = review.Result()
			return err
		})
		if err != nil || found != want {
			t.Fatalf("Home available %t, want %t at %s: %v", found, want, now, err)
		}
		return got
	}
	reader, err := compose.IdentityService(re.pool).AuthenticateAgentByID(re.wsCtx, re.passportID)
	if err != nil {
		t.Fatal(err)
	}
	service := compose.NewAttentionService(re.pool, approvals.NewService(compose.InstallationDB(re.pool)), func() time.Time { return now })
	home := func(want bool, last string) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(principal.WithActor(re.wsCtx, reader.Principal()), http.MethodGet, "/v1/home/deals", nil)
		if last != "" {
			req.Header.Set("If-None-Match", last)
		}
		attention.NewHandlers(service).GetHomeDeals(w, req)
		var result crmcontracts.HomeDeals
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Review == nil || w.Header().Get("ETag") == "" {
			t.Fatalf("expected versioned Home with review, got %d: %.200s", w.Code, w.Body.String())
		}
		if (result.Review.AsOf != nil) != want || (result.Review.First != nil) != want {
			t.Fatalf("Home review %+v, want first %t", result.Review, want)
		}
		return w.Header().Get("ETag")
	}
	tick()
	read(seller, false)
	grant(true)
	tick()
	initial := read(seller, true)
	if len(initial.Decisions) != 0 {
		t.Fatal("empty portfolio produced work")
	}
	deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	read(seller, false)
	const answer = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check on the next call.","review":""}]}}`
	if err := withoutProvider.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	tick()
	read(seller, false)
	now = now.Add(15 * time.Minute)
	re.brain.Script(answer, answer)
	tick()
	current := read(seller, true)
	if len(current.Decisions) != 1 || current.Decisions[0].ID != "deal:"+deal {
		t.Fatalf("work after create: %+v", current)
	}
	read(re.asRep(re.colleague(t, "other@example.test")), false)
	home(true, "")
	count := len(re.brain.Calls())
	tick()
	if read(seller, true).Revision != current.Revision || len(re.brain.Calls()) != count {
		t.Fatal("unchanged tick repeated the assessment")
	}
	if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_day_version_all()`); err != nil {
		t.Fatal(err)
	}
	stale := home(false, "")
	tick()
	home(true, stale)
	if len(re.brain.Calls()) != count || read(seller, true).Revision != current.Revision {
		t.Fatal("unrelated change repeated inference")
	}
	now = now.AddDate(0, 0, 1)
	read(seller, false)
	tick()
	if read(seller, true).Day == current.Day {
		t.Fatal("next morning kept yesterday's result")
	}
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE passport SET created_at=now()-interval '2 days',expires_at=now()-interval '1 day'
  WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review')`); err != nil {
		t.Fatal(err)
	}
	read(seller, false)
	home(false, "")
	var retained bool
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT EXISTS (SELECT FROM home_review)`).Scan(&retained); err != nil || retained {
		t.Fatalf("expired review retained: %t, %v", retained, err)
	}
	grant(false)
	read(seller, false)
	tick()
	read(seller, false)
}
