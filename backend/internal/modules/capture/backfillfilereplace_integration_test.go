// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

// A replace of the member's stored file runs only while no run is live.
// A start that finds the file gone refuses before it opens a run.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAReplaceRunsItsClearOnlyWhileNoRunIsLive(t *testing.T) {
	t.Parallel()
	ctx, reg, _, _ := newCaptureRegistryFixture(t)
	connectFixtureConnection(ctx, t, reg)
	actor, _ := principal.Actor(ctx)
	user, mailbox := ids.From[ids.UserKind](actor.UserID), capture.ProviderMailbox("gmail")

	cleared := 0
	wipe := func(context.Context) error { cleared++; return nil }
	if err := reg.ReplaceFile(ctx, mailbox, user, wipe); err != nil {
		t.Fatalf("ReplaceFile with no run: %v", err)
	}
	if cleared != 1 {
		t.Fatalf("wipe ran %d times, want 1", cleared)
	}

	startFixtureBackfill(ctx, t, reg)
	if err := reg.ReplaceFile(ctx, mailbox, user, wipe); !errors.Is(err, capture.ErrBackfillRunning) {
		t.Fatalf("ReplaceFile with a live run = %v, want ErrBackfillRunning", err)
	}
	if cleared != 1 {
		t.Errorf("wipe ran while a run was live")
	}

	failing := errors.New("store down")
	if err := reg.ReplaceFile(ctx, mailbox, user, func(context.Context) error { return failing }); err == nil {
		t.Error("a failed wipe must fail the replace")
	}
}

func TestAStartRefusesWhenItsFileIsGoneBeforeOpeningARun(t *testing.T) {
	t.Parallel()
	ctx, reg, _, _ := newCaptureRegistryFixture(t)
	connectFixtureConnection(ctx, t, reg)
	actor, _ := principal.Actor(ctx)
	gone := errors.New("file gone")
	_, err := reg.StartFileBackfill(ctx, capture.ProviderMailbox("gmail"), ids.From[ids.UserKind](actor.UserID),
		[]byte(`{"file":"k.pst"}`), connector.BackfillEstimate{Messages: 1},
		func(context.Context) error { return gone },
		func(context.Context, pgx.Tx, ids.UUID) error { return nil })
	if !errors.Is(err, gone) {
		t.Fatalf("a start without its file = %v, want the file check's refusal", err)
	}
}

func TestAFileRunStatusNamesItsStoredFileAndFolders(t *testing.T) {
	t.Parallel()
	ctx, reg, _, _ := newCaptureRegistryFixture(t)
	connectFixtureConnection(ctx, t, reg)
	actor, _ := principal.Actor(ctx)
	user, mailbox := ids.From[ids.UserKind](actor.UserID), capture.ProviderMailbox("gmail")
	_, err := reg.StartFileBackfill(ctx, mailbox, user,
		[]byte(`{"file":"ws/u/ref-9.pst","name":"a.pst","folders":[11,12]}`), connector.BackfillEstimate{Messages: 1},
		func(context.Context) error { return nil },
		func(context.Context, pgx.Tx, ids.UUID) error { return nil })
	if err != nil {
		t.Fatalf("StartFileBackfill: %v", err)
	}
	run, err := reg.BackfillStatus(ctx, mailbox, user)
	if err != nil || run == nil {
		t.Fatalf("BackfillStatus = %v, %v", run, err)
	}
	if run.FileRef == nil || *run.FileRef != "ref-9" {
		t.Errorf("file ref = %v, want ref-9", run.FileRef)
	}
	if got := run.FolderIDs; len(got) != 2 || got[0] != "11" || got[1] != "12" {
		t.Errorf("folder ids = %v, want [11 12]", got)
	}
}
