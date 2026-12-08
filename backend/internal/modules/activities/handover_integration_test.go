// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A caller without the update grant moves no task and does not abort the
// handover. A dead connection fails the move and the count.
func TestHandingOverTasksNeedsTheUpdateGrantAndASoundConnection(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	from, to := ids.From[ids.UserKind](e.rep), ids.From[ids.UserKind](e.other)

	var moved int
	err := database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)).Tx(e.asReadSeat(), func(tx pgx.Tx) error {
		var err error
		moved, err = store.HandOverOpenTasksTx(noUpdateGrant(e), tx, from, to)
		return err
	})
	if err != nil || moved != 0 {
		t.Fatalf("a caller without the update grant moved %d tasks, err %v; want none moved and no refusal", moved, err)
	}

	err = database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)).Tx(noReadGrant(e), func(tx pgx.Tx) error {
		counted, err := store.OpenTasksAssignedTo(noReadGrant(e), tx, from)
		if err != nil || counted != 0 {
			t.Errorf("a caller who may not read activities counted %d tasks, err %v; want none", counted, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	cancelled, cancel := context.WithCancel(e.asEditor())
	err = database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)).Tx(e.asEditor(), func(tx pgx.Tx) error {
		cancel()
		if _, err := store.HandOverOpenTasksTx(cancelled, tx, from, to); err == nil {
			t.Error("a handover on a cancelled context reported success")
		}
		if _, err := store.OpenTasksAssignedTo(cancelled, tx, from); err == nil {
			t.Error("a count on a cancelled context reported success")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func noUpdateGrant(e *promiseEnv) context.Context {
	ctx := e.asEditor()
	actor, _ := principal.Actor(ctx)
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true}
	return principal.WithActor(ctx, actor)
}

// A caller with workspace-wide read counts every open task the member holds.
func TestAWorkspaceWideReaderCountsAMembersOpenTasks(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	task := ids.NewV7()
	e.exec(t, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, assignee_id, is_done)
		VALUES ($1, 'task', 'Call back', now(), 'seed', 'system', $2, false)`, task, e.other)
	ctx := e.asEditor()
	actor, _ := principal.Actor(ctx)
	actor.Permissions.RowScope = principal.RowScopeAll
	ctx = principal.WithActor(ctx, actor)

	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	var counted int
	err := database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		counted, err = store.OpenTasksAssignedTo(ctx, tx, ids.From[ids.UserKind](e.other))
		return err
	})
	if err != nil || counted != 1 {
		t.Fatalf("open tasks counted = %d, err %v; want 1", counted, err)
	}
}

func noReadGrant(e *promiseEnv) context.Context {
	ctx := e.asEditor()
	actor, _ := principal.Actor(ctx)
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{}
	return principal.WithActor(ctx, actor)
}

// The handover reads its candidates without a lock. A task its holder passed
// to a colleague after that read stays with the colleague.
func TestAHandoverLeavesATaskPassedOnAfterItWasRead(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	colleague := ids.NewV7()
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Colleague')`, colleague, "colleague-"+colleague.String()+"@promises.test")
	task := ids.NewV7()
	e.exec(t, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, assignee_id, is_done)
		VALUES ($1, 'task', 'Call back', now(), 'seed', 'system', $2, false)`, task, e.rep)
	ctx := e.asEditor()
	actor, _ := principal.Actor(ctx)
	actor.Permissions.RowScope = principal.RowScopeAll
	ctx = principal.WithActor(ctx, actor)
	from, to := ids.From[ids.UserKind](e.rep), ids.From[ids.UserKind](e.other)

	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	var moved, kept int
	err := database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)).Tx(ctx, func(tx pgx.Tx) error {
		candidates, err := openTasksAssignedTo(ctx, tx, from)
		if err != nil || len(candidates) != 1 {
			t.Fatalf("candidates = %v, err %v; want the one task", candidates, err)
		}
		e.exec(t, `UPDATE activity SET assignee_id = $2 WHERE id = $1`, task, colleague)
		moved, kept, err = store.handOverTasks(ctx, tx, candidates, from, to)
		return err
	})
	if err != nil || moved != 0 || kept != 1 {
		t.Fatalf("moved %d, kept %d, err %v; want the passed task kept", moved, kept, err)
	}
	var holder ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT assignee_id FROM activity WHERE id = $1`, task).Scan(&holder); err != nil {
		t.Fatal(err)
	}
	if holder != colleague {
		t.Errorf("the task is held by %s, want the colleague it was passed to", holder)
	}
}
