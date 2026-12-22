// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type purgeDuringAnswer struct {
	*ai.FakeClient
	purge func()
}

func (c purgeDuringAnswer) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	answer, err := c.FakeClient.Complete(ctx, req)
	c.purge()
	return answer, err
}

func TestHomeReviewRechecksAnErasureDuringTheModelCall(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"dependent", "unrelated", "partial"} {
		t.Run(scenario, func(t *testing.T) {
			linked := scenario == "dependent"
			re := setupRunner(t)
			setReviewHours(t, re)
			if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
				t.Fatalf("permission: %d", status)
			}
			deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
			now := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
			if scenario == "partial" {
				apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
			}
			mail := createPrivateMail(t, re, true)
			if linked {
				if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='workspace', created_at=$2, occurred_at=$2 WHERE id=$1`, mail, now.Add(-time.Hour)); err != nil {
					t.Fatal(err)
				}
				if _, err := re.Owner.Exec(re.wsCtx, `INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES ($1,'deal',$2)`, mail, deal); err != nil {
					t.Fatal(err)
				}
			}
			client := purgeDuringAnswer{re.brain, func() { purgeActivity(t, re, mail, privacy.PurgeMailboxDeletion) }}
			path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithHarnessClient(ai.ProviderFake, client), ai.WithoutResultCache())
			if err != nil {
				t.Fatal(err)
			}
			svc := re.newService(path, compose.WithHomeReviewer(path.HomeReview))
			re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the date.","review":""}]}}`)
			if err := svc.Tick(re.wsCtx, now); err != nil {
				t.Fatal(err)
			}
			var published bool
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT EXISTS (SELECT FROM home_review)`).Scan(&published); err != nil {
				t.Fatal(err)
			}
			if scenario == "partial" {
				var partial bool
				if err := re.Owner.QueryRow(re.wsCtx, `SELECT (result->>'Partial')::boolean FROM home_review`).Scan(&partial); err != nil || !partial {
					t.Fatalf("partial review: %t %v", partial, err)
				}
			}
			if published == linked || len(re.brain.Calls()) != 1 {
				t.Fatalf("published %v, calls %d", published, len(re.brain.Calls()))
			}
		})
	}
}

func TestHomeReviewReplacesASupersededLastSlotOnlyOnce(t *testing.T) {
	t.Parallel()
	for _, again := range []bool{false, true} {
		t.Run(map[bool]string{false: "recovered", true: "second conflict"}[again], func(t *testing.T) {
			re := setupRunner(t)
			deal, first := spendReviewSlots(t, re, true)
			at := first.Add(16 * time.Hour)
			checkAdvice(t, re, at.Add(-time.Hour), currentAdvice, 1)
			write := reviewWriter(t, re)
			change := func(name string) {
				write(`UPDATE deal SET name=@name WHERE id=@id`, pgx.NamedArgs{"name": name, "id": deal})
			}
			change("First edit")
			scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
			seller := re.asRep(re.sessionUser(t))
			if err := scheduler.Refresh(seller, at); err != nil {
				t.Fatal(err)
			}
			edits := []string{"New details", "Changed again"}
			client := purgeDuringAnswer{re.brain, func() {
				change(edits[0])
				edits = edits[1:]
				write("SELECT bump_home_access_version()")
			}}
			path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithHarnessClient(ai.ProviderFake, client), ai.WithoutResultCache())
			if err != nil {
				t.Fatal(err)
			}
			racing := re.newService(path, compose.WithHomeReviewer(path.HomeReview))
			re.brain.Script(reviewAnswer, reviewAnswer)
			tick := func(svc *compose.RunnerService, after time.Duration) {
				t.Helper()
				if err := svc.Tick(re.wsCtx, at.Add(after)); err != nil {
					t.Fatal(err)
				}
			}
			tick(racing, 0)
			checkAdvice(t, re, at, hiddenAdvice, 2)
			if err := database.WithTx(seller, re.pool, func(tx pgx.Tx) error {
				read, err := sellerday.HomeReviewTx(seller, tx, at)
				if err != nil {
					return err
				}
				next, err := read.NextCheck(seller, tx, at)
				if err == nil && (next == nil || !next.Equal(at.Add(10*time.Minute))) {
					t.Errorf("next check %v", next)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if _, limited := errors.AsType[*sellerday.RefreshLimit](scheduler.Refresh(seller, at.Add(9*time.Minute))); !limited {
				t.Fatal("manual refresh borrowed recovery capacity")
			}
			tick(re.svc, 9*time.Minute)
			checkAdvice(t, re, at, hiddenAdvice, 2)
			want := currentAdvice
			if again {
				re.svc = racing
				want = hiddenAdvice
			}
			tick(re.svc, 10*time.Minute)
			checkAdvice(t, re, at.Add(10*time.Minute), want, 3)
			tick(re.svc, 20*time.Minute)
			checkAdvice(t, re, at.Add(20*time.Minute), want, 3)
			var count int
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM runner_job WHERE agent_spec='home_review'`).Scan(&count); err != nil || count != 13 {
				t.Fatalf("jobs=%d err=%v", count, err)
			}
		})
	}
}
