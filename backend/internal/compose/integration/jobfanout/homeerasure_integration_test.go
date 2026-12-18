// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/privacy"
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
	for _, linked := range []bool{false, true} {
		t.Run(map[bool]string{true: "dependent", false: "unrelated"}[linked], func(t *testing.T) {
			re := setupRunner(t)
			setReviewHours(t, re)
			if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
				t.Fatalf("permission: %d", status)
			}
			deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
			now := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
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
			if published == linked || len(re.brain.Calls()) != 1 {
				t.Fatalf("published %v, calls %d", published, len(re.brain.Calls()))
			}
		})
	}
}
