// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type delayedHomeAnswer struct {
	*ai.FakeClient
	once         sync.Once
	beforeReturn func()
}

func (d *delayedHomeAnswer) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	answer, err := d.FakeClient.Complete(ctx, req)
	d.once.Do(d.beforeReturn)
	return answer, err
}

func TestHomeLateAnswerCannotReplaceAFailedNewerAttempt(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	now := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
	const spec = "home_review"
	const newer = "newer-review"
	var passport ids.UUID
	if err := re.Owner.QueryRow(re.wsCtx, "SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review' AND state='granted'").Scan(&passport); err != nil {
		t.Fatal(err)
	}
	pid := ids.From[ids.PassportKind](passport)
	client := &delayedHomeAnswer{FakeClient: re.brain, beforeReturn: func() {
		if err := re.store.EnqueueJob(re.wsCtx, spec, newer, &pid, now.Add(time.Hour)); err != nil {
			t.Error(err)
			return
		}
		var job ids.UUID
		if err := re.Owner.QueryRow(re.wsCtx, "SELECT id FROM runner_job WHERE trigger_ref='newer-review'").Scan(&job); err != nil {
			t.Error(err)
			return
		}
		if err := re.store.FinishJob(re.wsCtx, job, nil, "review unavailable"); err != nil {
			t.Error(err)
		}
	}}
	path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithHarnessClient(ai.ProviderFake, client), ai.WithoutResultCache())
	if err != nil {
		t.Fatal(err)
	}
	svc := re.newService(path, compose.WithHomeReviewer(path.HomeReview))
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the contract.","review":""}]}}`)
	if err := svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	var failed, published bool
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT EXISTS(SELECT FROM runner_job WHERE trigger_ref='newer-review' AND status='failed'), EXISTS(SELECT FROM home_review)`).Scan(&failed, &published); err != nil {
		t.Fatal(err)
	}
	if !failed || published || len(re.brain.Calls()) != 1 {
		t.Fatalf("newer failed=%t, late publication=%t, calls=%d", failed, published, len(re.brain.Calls()))
	}
}
