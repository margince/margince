// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// TestTheSearchCheckPassesOnlyOnARecentFullSweepOfTheIndexInUse walks the
// evidence through each state that must not count.
func TestTheSearchCheckPassesOnlyOnARecentFullSweepOfTheIndexInUse(t *testing.T) {
	t.Parallel()
	router := apptest.EmbedReindexRouter(t, "index-check-model")
	e := setupEmbedReindex(t, router)
	store := search.NewStore(e.DB())
	sweep := func(scope search.DriftScope) {
		t.Helper()
		if _, err := store.SweepWorkspaceEmbeddingDrift(t.Context(), ids.WorkspaceID{}, router, scope); err != nil {
			t.Fatalf("sweep: %v", err)
		}
	}
	marker := func(set string) {
		t.Helper()
		if _, err := e.Owner.Exec(t.Context(), `UPDATE embed_store_binding SET `+set); err != nil {
			t.Fatalf("moving the marker: %v", err)
		}
	}
	expect := func(step, code string, condition identityapi.HealthSourceCondition) {
		t.Helper()
		source := searchHealthSource(t, e)
		if source.Code != code || source.Condition != condition {
			t.Fatalf("%s: search source = %+v, want %s/%s", step, source, code, condition)
		}
	}

	sweep(search.DriftRecent)
	expect("after a recent-only sweep", "search_unverified", "unknown")
	sweep(search.DriftFull)
	expect("after a full sweep", "search_checked", identityapi.HealthSourceConditionClear)
	marker(`index_checked_at = now() - interval '49 hours', updated_at = now() - interval '60 hours'`)
	expect("after the check grew old", "search_unverified", "unknown")
	sweep(search.DriftFull)
	expect("after the next full sweep", "search_checked", identityapi.HealthSourceConditionClear)
	marker(`updated_at = clock_timestamp()`)
	expect("after a reindex released the marker", "search_unverified", "unknown")
	sweep(search.DriftFull)
	marker(`populated_identity = 'provider/other@1024'`)
	expect("under another identity", "search_reindex", "waiting_human")
}

func searchHealthSource(t *testing.T, e *apptest.AppEnv) identityapi.HealthSource {
	t.Helper()
	var report identityapi.SystemHealth
	if status := e.Call(t, "GET", "/v1/admin/system-health", nil, nil, &report); status != http.StatusOK {
		t.Fatalf("summary: %d", status)
	}
	for _, source := range report.Sources {
		if source.Id == "search" {
			return source
		}
	}
	t.Fatal("search source missing")
	return identityapi.HealthSource{}
}

// embedderCuttingIn runs cut before its first model call, as something that
// happens while the sweep works.
type embedderCuttingIn struct {
	search.Embedder
	cut func() error
	// strayAt is the identity read, counted from 1, that answers another binding.
	strayAt, reads int
}

func (c *embedderCuttingIn) EmbedIdentity() (string, int) {
	identity, dims := c.Embedder.EmbedIdentity()
	if c.reads++; c.reads == c.strayAt {
		return "provider/other@1024", dims
	}
	return identity, dims
}

func (c *embedderCuttingIn) Embed(ctx context.Context, req model.EmbedRequest) (model.Embeddings, error) {
	if cut := c.cut; cut != nil {
		c.cut = nil
		if err := cut(); err != nil {
			return model.Embeddings{}, err
		}
	}
	return c.Embedder.Embed(ctx, req)
}

// TestASweepThatDidNotCoverTheWholeIndexRecordsNoCheck covers the passes that
// did nothing, failed, or were overtaken by a reindex.
func TestASweepThatDidNotCoverTheWholeIndexRecordsNoCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// before changes the marker ahead of the pass; during runs at its first model call.
		before, during string
		fail           bool
		strayAt        int
	}{
		{name: "another binding is populated", before: `UPDATE embed_store_binding SET populated_identity = 'provider/other@1024'`},
		{name: "a reindex is running", before: `UPDATE embed_store_binding SET status = 'reembedding', reembedding_run = gen_random_uuid(), reembedding_identity = populated_identity`},
		{name: "a reindex came and went", during: `UPDATE embed_store_binding SET updated_at = clock_timestamp()`},
		{name: "the model failed", fail: true},
		{name: "the binding changed and came back", strayAt: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := SetupSearch(t)
			embedder := fakeEmbedderNamed(t, ai.NewFakeClient(), "model-current")
			identity, _ := embedder.EmbedIdentity()
			if err := e.Store.SeedBinding(t.Context(), identity); err != nil {
				t.Fatalf("SeedBinding: %v", err)
			}
			e.SeedID(t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Lost Event Contact', 'manual', 'human:x')`)
			if tc.before != "" {
				if _, err := e.Owner.Exec(t.Context(), tc.before); err != nil {
					t.Fatalf("before: %v", err)
				}
			}
			cutting := &embedderCuttingIn{Embedder: embedder, strayAt: tc.strayAt, cut: func() error {
				if tc.fail {
					return errors.New("model down")
				}
				if tc.during == "" {
					return nil
				}
				_, err := e.Owner.Exec(t.Context(), tc.during)
				return err
			}}
			_, err := e.Store.SweepWorkspaceEmbeddingDrift(t.Context(), ids.From[ids.WorkspaceKind](e.WS), cutting, search.DriftFull)
			if (err != nil) != tc.fail {
				t.Fatalf("sweep error = %v, want failure %v", err, tc.fail)
			}
			var recorded bool
			if err := e.Owner.QueryRow(t.Context(), `SELECT index_checked_at IS NOT NULL FROM embed_store_binding`).Scan(&recorded); err != nil {
				t.Fatal(err)
			}
			if recorded {
				t.Fatal("the sweep recorded a check it did not finish")
			}
		})
	}
}
