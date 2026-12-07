// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The propose-refresh endpoints over the real wire: an admin POST enqueues the
// async job and returns 202 {status:"enqueued"}; the handler never crawls
// in-request. (Non-admin denial is covered by the store-level auth suite.)

import (
	"context"
	"net/http"
	"testing"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

type fakeRateEnqueue struct {
	calls []river.JobArgs
	opts  []*river.InsertOpts
}

func (f *fakeRateEnqueue) Enqueue(_ context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	f.calls = append(f.calls, args)
	f.opts = append(f.opts, opts)
	return nil
}

func TestProposeRefreshEndpointsEnqueue(t *testing.T) {
	t.Parallel()
	fake := &fakeRateEnqueue{}
	e := apptest.SetupAppWithOptions(t, compose.WithRateRefresh(fake))
	e.BootstrapWorkspace(t)

	var out struct {
		Status string `json:"status"`
	}
	if status := e.Call(t, "POST", "/v1/fx-rates/propose-refresh", nil, nil, &out); status != http.StatusAccepted {
		t.Fatalf("POST /fx-rates/propose-refresh → %d, want 202", status)
	}
	if out.Status != "enqueued" {
		t.Fatalf("status = %q, want enqueued", out.Status)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("enqueued %d jobs, want 1", len(fake.calls))
	}
	if _, ok := fake.calls[0].(compose.FxRateRefreshArgs); !ok {
		t.Fatalf("first job = %T, want FxRateRefreshArgs", fake.calls[0])
	}
	// The retired model-price route answers 501 and enqueues nothing: model
	// prices come from POST /ai-model-rates/refresh.
	if status := e.Call(t, "POST", "/v1/ai-model-rates/propose-refresh", nil, nil, nil); status != http.StatusNotImplemented {
		t.Fatalf("POST /ai-model-rates/propose-refresh → %d, want 501", status)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("the retired route enqueued a job: %d calls", len(fake.calls))
	}
	// The enqueue must request uniqueness by kind over the in-flight states, on
	// the bounded refresh queue. That is how two admins refreshing at once
	// collapse to one in-flight refresh, and how long jobs stay off the default
	// queue. The fake cannot exercise River's real dedup, so this asserts the
	// handler asks for it correctly.
	for i, opts := range fake.opts {
		if opts == nil || opts.UniqueOpts.ByArgs || len(opts.UniqueOpts.ByState) == 0 {
			t.Fatalf("job %d InsertOpts = %+v, want unique by kind (ByArgs off) over the in-flight states", i, opts)
		}
		if opts.Queue != "rate_refresh" {
			t.Fatalf("job %d queue = %q, want rate_refresh", i, opts.Queue)
		}
	}
}
