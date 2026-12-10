// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

// The optional folder pick of a history import, on a real database. The unit
// tests cover each step alone. Only a database shows the pick the run row
// keeps, the page walk reading it back, and which failed run a start continues.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// folderPickHistory offers two folders and records the pick each page walk
// finds on its context, which is where a real connector reads it.
type folderPickHistory struct {
	fixtureConnector
	walked [][]connector.BackfillFolder
}

// The registry finds both seams by type assertion. A signature that drifts
// from the port must fail to compile, not be silently skipped.
var (
	_ connector.BackfillFolderLister = (*folderPickHistory)(nil)
	_ connector.Backfiller           = (*folderPickHistory)(nil)
)

func (*folderPickHistory) ListBackfillFolders(context.Context, connector.Auth) ([]connector.BackfillFolder, bool, error) {
	return []connector.BackfillFolder{
		{ID: "f-customers", Path: "Customers", Messages: 40},
		{ID: "f-archive", Path: "Archive/2020", Messages: 9},
	}, false, nil
}

func (*folderPickHistory) EstimateBackfill(context.Context, connector.Auth, time.Time) (connector.BackfillEstimate, error) {
	return connector.BackfillEstimate{Messages: 49}, nil
}

func (p *folderPickHistory) BackfillPage(ctx context.Context, _ connector.Auth, _ time.Time, _ string, _ connector.Sink) (connector.BackfillPageResult, error) {
	p.walked = append(p.walked, connector.BackfillFoldersFrom(ctx))
	return connector.BackfillPageResult{Scanned: 1, Captured: 1}, nil
}

// folderPickFixture connects the fixture mailbox and opens no run, so a test
// starts the first one itself with the pick it wants.
func folderPickFixture(t *testing.T) (context.Context, *capture.Registry, *folderPickHistory, ids.UserID) {
	t.Helper()
	provider := &folderPickHistory{}
	ctx, _, vault, ws := newCaptureRegistryFixture(t)
	_, pool := setupCaptureDB(t)
	reg := capture.NewRegistry(database.BindTo(pool, ws), nil, fixtureAuthority{}, vault)
	reg.Register(provider)
	if _, err := reg.Connect(ctx, "gmail", connector.Auth("fixture-token")); err != nil {
		t.Fatal(err)
	}
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("actor not bound")
	}
	return ctx, reg, provider, ids.From[ids.UserKind](actor.UserID)
}

// startPicked starts a run the way the start handler does: the pick is checked
// against the mailbox's offer, then rides the context into the start.
func startPicked(ctx context.Context, t *testing.T, reg *capture.Registry, userID ids.UserID, pick ...string) (capture.BackfillRun, error) {
	t.Helper()
	mailbox := capture.ProviderMailbox("gmail")
	pickCtx, err := reg.WithPickedBackfillFolders(ctx, mailbox, userID, pick)
	if err != nil {
		return capture.BackfillRun{}, err
	}
	return reg.StartBackfill(pickCtx, mailbox, userID, 3, connector.BackfillEstimate{Messages: 49},
		func(context.Context, pgx.Tx, ids.UUID) error { return nil })
}

func storedPick(ctx context.Context, t *testing.T, runID ids.UUID) []string {
	t.Helper()
	owner, _ := setupCaptureDB(t)
	var picked []string
	if err := owner.QueryRow(ctx, `
		SELECT coalesce(array_agg(e->>'id' ORDER BY e->>'id'), '{}')
		  FROM capture_backfill b, jsonb_array_elements(coalesce(b.folders, '[]'::jsonb)) e
		 WHERE b.id = $1`, runID).Scan(&picked); err != nil {
		t.Fatalf("reading the run's pick: %v", err)
	}
	return picked
}

// A folder the mailbox does not offer is refused before any run exists, so a
// stale or forged id can never reach the provider.
func TestAPickedFolderTheMailboxDoesNotOfferIsRefusedAndOpensNoRun(t *testing.T) {
	t.Parallel()
	ctx, reg, _, userID := folderPickFixture(t)

	_, err := startPicked(ctx, t, reg, userID, "f-customers", "f-elsewhere")
	if !errors.Is(err, capture.ErrBackfillFolderUnknown) {
		t.Fatalf("pick of an unoffered folder = %v, want ErrBackfillFolderUnknown", err)
	}

	owner, _ := setupCaptureDB(t)
	var runs int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM capture_backfill`).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Errorf("a refused pick left %d runs", runs)
	}
}

// The run keeps the pick with the paths the mailbox offered, and the worker's
// page walk finds that same pick on its context.
func TestThePickIsStoredOnTheRunAndReadBackByTheWorkerPage(t *testing.T) {
	t.Parallel()
	ctx, reg, provider, userID := folderPickFixture(t)

	run, err := startPicked(ctx, t, reg, userID, "f-customers")
	if err != nil {
		t.Fatalf("StartBackfill: %v", err)
	}
	if got := storedPick(ctx, t, run.ID); !slices.Equal(got, []string{"f-customers"}) {
		t.Fatalf("stored pick = %v, want [f-customers]", got)
	}

	queue := &recordedBackfillQueue{generations: map[ids.UUID]int64{}}
	if err := reg.DispatchBackfills(ctx, queue.scheduler(), false); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := reg.RunBackfillExecution(ctx, run.ID, queue.generations[run.ID], queue.scheduler()); err != nil {
		t.Fatalf("RunBackfillExecution: %v", err)
	}
	want := []connector.BackfillFolder{{ID: "f-customers", Path: "Customers"}}
	if len(provider.walked) != 1 || !slices.Equal(provider.walked[0], want) {
		t.Errorf("the page walk read %v, want [%v]", provider.walked, want)
	}
}

// A start with no pick reads what an import always read, and no folder is
// stored for the worker to find.
func TestAStartWithNoPickStoresNoFolders(t *testing.T) {
	t.Parallel()
	ctx, reg, _, userID := folderPickFixture(t)

	run, err := startPicked(ctx, t, reg, userID)
	if err != nil {
		t.Fatalf("StartBackfill: %v", err)
	}
	if got := storedPick(ctx, t, run.ID); len(got) != 0 {
		t.Errorf("stored pick = %v, want none", got)
	}
}

// Continuing a failed run keeps its scope. A different pick reads another
// scope, so it opens a new run and leaves the failed one as it was.
func TestAStartWithADifferentPickOpensANewRunInsteadOfResumingAFailedOne(t *testing.T) {
	t.Parallel()
	ctx, reg, _, userID := folderPickFixture(t)
	failed, err := startPicked(ctx, t, reg, userID, "f-customers")
	if err != nil {
		t.Fatalf("first start: %v", err)
	}
	owner, _ := setupCaptureDB(t)
	if _, err := owner.Exec(ctx, `
		UPDATE capture_backfill SET status = 'error', last_error_class = 'auth', completed_at = now(),
		       cursor = '{"page_token":"resume-here"}' WHERE id = $1`, failed.ID); err != nil {
		t.Fatalf("failing the run: %v", err)
	}

	other, err := startPicked(ctx, t, reg, userID, "f-archive")
	if err != nil {
		t.Fatalf("start with another pick: %v", err)
	}
	if other.ID == failed.ID {
		t.Fatal("a start with a different pick resumed the failed run")
	}
	if got := storedPick(ctx, t, other.ID); !slices.Equal(got, []string{"f-archive"}) {
		t.Errorf("the new run stored %v, want [f-archive]", got)
	}
	if status, _, _ := runState(ctx, t, failed.ID); status != "error" {
		t.Errorf("the failed run is %q after the other start, want it left as error", status)
	}
}

// The same pick, or no pick at all, resumes the failed run.
func TestAStartWithTheSamePickOrNoPickResumesTheFailedRun(t *testing.T) {
	t.Parallel()
	for name, pick := range map[string][]string{"same pick": {"f-customers"}, "no pick": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, reg, _, userID := folderPickFixture(t)
			failed, err := startPicked(ctx, t, reg, userID, "f-customers")
			if err != nil {
				t.Fatalf("first start: %v", err)
			}
			owner, _ := setupCaptureDB(t)
			if _, err := owner.Exec(ctx, `
				UPDATE capture_backfill SET status = 'error', last_error_class = 'auth', completed_at = now(),
				       cursor = '{"page_token":"resume-here"}' WHERE id = $1`, failed.ID); err != nil {
				t.Fatalf("failing the run: %v", err)
			}

			resumed, err := startPicked(ctx, t, reg, userID, pick...)
			if err != nil {
				t.Fatalf("second start: %v", err)
			}
			if resumed.ID != failed.ID {
				t.Errorf("the start opened run %v, want the failed run %v resumed", resumed.ID, failed.ID)
			}
		})
	}
}

// A request that names no connection is bound to the one mailbox it resolved,
// so a disconnect between validation and start is refused, not moved elsewhere.
func TestAStartBoundToAMailboxThatDisconnectedIsRefused(t *testing.T) {
	t.Parallel()
	ctx, reg, _, userID := folderPickFixture(t)
	bound, err := reg.ResolveBackfillMailbox(ctx, capture.ProviderMailbox("gmail"), userID)
	if err != nil || bound.ID.IsZero() {
		t.Fatalf("resolve = %+v, %v; want the connection's id", bound, err)
	}
	if err := reg.Disconnect(ctx, bound); err != nil {
		t.Fatal(err)
	}
	_, err = reg.StartBackfill(ctx, bound, userID, 3, connector.BackfillEstimate{},
		func(context.Context, pgx.Tx, ids.UUID) error { return nil })
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("start on a disconnected mailbox = %v, want ErrNotFound", err)
	}
}
