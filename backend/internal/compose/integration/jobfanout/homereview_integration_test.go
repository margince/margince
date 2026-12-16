// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

func TestHomeReviewFollowsThePersonalGrantDayAndChanges(t *testing.T) {
	re := setupRunner(t)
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
			var err error
			got, _, _, found, err = compose.HomeReviewTx(ctx, tx, now)
			return err
		})
		if err != nil || found != want {
			t.Fatalf("Home available %t, want %t at %s: %v", found, want, now, err)
		}
		return got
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
	const answer = `{"final":{"first":"","decisions":[{"id":"f1","action":"routine","why":"Check on the next call.","review":""}]}}`
	re.brain.Script(answer, answer)
	tick()
	current := read(seller, true)
	if len(current.Decisions) != 1 || current.Decisions[0].ID != "deal:"+deal {
		t.Fatalf("work after create: %+v", current)
	}
	read(re.asRep(re.colleague(t, "other@example.test")), false)
	count := len(re.brain.Calls())
	tick()
	if read(seller, true).Revision != current.Revision || len(re.brain.Calls()) != count {
		t.Fatal("unchanged tick repeated the assessment")
	}
	now = now.AddDate(0, 0, 1)
	read(seller, false)
	tick()
	if read(seller, true).Day == current.Day {
		t.Fatal("next morning kept yesterday's result")
	}
	grant(false)
	read(seller, false)
	tick()
	read(seller, false)
}
