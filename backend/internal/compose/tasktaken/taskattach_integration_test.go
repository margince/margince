// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package tasktaken_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// newPrivateWorld is workWorld with the contact kept private to its owner Rep1.
// Rep3 still holds a write share on it, and Rep2 sees it through a read share
// only.
func newPrivateWorld(t *testing.T) workWorld {
	t.Helper()
	w := newWorkWorld(t)
	w.e.WsExec(t, `UPDATE contact SET visibility = 'owner' WHERE id = $1`, w.contact)
	w.shareRead(t, w.e.Rep2)
	return w
}

func (w workWorld) shareRead(t *testing.T, to ids.UUID) {
	t.Helper()
	w.e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
		VALUES ('contact', $1, 'user', $2, 'read', $3)`, w.contact, to, w.e.Rep1)
}

// attachFlag is the per-row flag the contact page reads before it offers a note.
func (w workWorld) attachFlag(ctx context.Context, t *testing.T) bool {
	t.Helper()
	var attachable map[ids.UUID]bool
	err := w.e.DB().Tx(ctx, func(tx pgx.Tx) error {
		var err error
		attachable, err = auth.AttachableSubset(ctx, tx, "contact", []ids.UUID{w.contact})
		return err
	})
	if err != nil {
		t.Fatalf("asking whether the contact takes a note: %v", err)
	}
	return attachable[w.contact]
}

func TestAnAssigneeWithAReadShareAddsThroughATaskFromAWriter(t *testing.T) {
	w := newPrivateWorld(t)
	e := w.e
	assignee := asSeat(e, e.Rep2)
	if err := w.writeNote(assignee, w.contact); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a note through a read share and no task: %v, want a permission refusal", err)
	}
	if w.attachFlag(assignee, t) {
		t.Error("the contact offers a note to a read share with no task")
	}

	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	if err := w.writeNote(assignee, w.contact); err != nil {
		t.Errorf("the assignee's note through a task from a write share: %v", err)
	}
	if !w.attachFlag(assignee, t) {
		t.Error("the contact offers no note to the assignee, which the server accepts")
	}
	if err := w.writeNote(asSeat(e, e.Rep3), w.contact); err != nil {
		t.Errorf("the giver's own note through their write share: %v", err)
	}
}

// An all-scope member changes every row, but sees the private contact only
// through a read share. So they may edit it and cannot add to it, and a task
// they hand over passes on exactly that.
func TestAGiverWhoSeesAPrivateContactThroughAReadSharePassesOnEditsButNoNotes(t *testing.T) {
	w := newPrivateWorld(t)
	e := w.e
	w.shareRead(t, e.AdminUser)
	e.MoveToRole(t, e.AdminUser, "admin")
	admin := integration.OnSeat(e.As(e.AdminUser, nil, integration.AdminPerms), principal.SeatFull)
	task := w.fileTask(t, e.Rep1, e.Rep1, w.contact)
	if err := w.writeNote(admin, w.contact); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("the giver's own note through a read share: %v, want a permission refusal", err)
	}
	w.requireWritable(admin, t, "the giver's own edit through a read share", true)

	if _, err := e.Activities.UpdateActivity(admin, task, activities.UpdateActivityInput{AssigneeID: new(ids.From[ids.UserKind](e.Rep2))}); err != nil {
		t.Fatalf("handing the task over: %v", err)
	}

	assignee := asSeat(e, e.Rep2)
	w.requireWritable(assignee, t, "the assignee's edit through a task from a giver who may edit", true)
	if err := w.writeNote(assignee, w.contact); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("the assignee's note through a task from a giver who may not add: %v, want a permission refusal", err)
	}
	if w.attachFlag(assignee, t) {
		t.Error("the contact offers a note the server refuses")
	}
}

func TestATaskNeverShowsTheAssigneeAContactTheyCannotSee(t *testing.T) {
	w := newPrivateWorld(t)
	e := w.e
	e.WsExec(t, `DELETE FROM record_grant WHERE record_id = $1 AND subject_id = $2`, w.contact, e.Rep2)
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	assignee := asSeat(e, e.Rep2)
	if err := w.writeNote(assignee, w.contact); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a note on a private contact the assignee cannot see: %v, want not found", err)
	}
	if w.attachFlag(assignee, t) {
		t.Error("the contact offers a note to a member who cannot see it")
	}
}
