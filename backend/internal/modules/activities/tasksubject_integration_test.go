// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func loggedTask(ctx context.Context, t *testing.T, e *sendEnv, subject string) commonapi.Activity {
	t.Helper()
	in, err := TaskInputFrom(commonapi.CreateTaskRequest{Subject: subject, Source: "manual"})
	if err != nil {
		t.Fatalf("TaskInputFrom: %v", err)
	}
	activity, _, err := e.store(nil).LogActivity(ctx, in)
	if err != nil {
		t.Fatalf("LogActivity: %v", err)
	}
	return activity
}

func TestATaskSubjectIsStoredTrimmed(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	activity := loggedTask(e.as(principal.RowScopeAll), t, e, "  Call the buyer \n")
	if activity.Subject == nil || *activity.Subject != "Call the buyer" {
		t.Errorf("subject = %v, want the trimmed text", optional.OrEmpty(activity.Subject))
	}
}

func TestABlankSubjectPatchOnATaskIsRefusedAndAPaddedOneIsTrimmed(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	task := loggedTask(ctx, t, e, "Call the buyer")
	id := ids.From[ids.ActivityKind](ids.UUID(task.Id))

	blank := "   "
	_, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{Subject: &blank})
	var required *RequiredFieldError
	if !errors.As(err, &required) || required.Field != "subject" {
		t.Fatalf("err = %v, want a required-field refusal naming subject", err)
	}

	padded := "  Call the buyer back  "
	updated, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{Subject: &padded})
	if err != nil {
		t.Fatalf("UpdateActivity: %v", err)
	}
	if updated.Subject == nil || *updated.Subject != "Call the buyer back" {
		t.Errorf("subject = %v, want the trimmed text", optional.OrEmpty(updated.Subject))
	}
}

func TestABlankSubjectPatchOnANoteKeepsItsBehaviour(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	note := loggedNote(ctx, t, e)

	blank := "   "
	if _, err := e.store(nil).UpdateActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(note.Id)),
		UpdateActivityInput{Subject: &blank}); err != nil {
		t.Fatalf("a note's subject stays editable to blank: %v", err)
	}
}

func TestAPatchThatEmptiesANotesLastContentIsRefused(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	note := loggedNote(ctx, t, e)
	id := ids.From[ids.ActivityKind](ids.UUID(note.Id))

	blank := "  "
	var empty *EmptyEntryError
	_, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{Subject: &blank, Body: &blank})
	if !errors.As(err, &empty) {
		t.Fatalf("blanking both fields: err = %v, want an empty-entry refusal", err)
	}

	if _, err := e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{Subject: &blank}); err != nil {
		t.Fatalf("blanking the subject of a note that keeps its body: %v", err)
	}
	_, err = e.store(nil).UpdateActivity(ctx, id, UpdateActivityInput{Body: &blank})
	if !errors.As(err, &empty) {
		t.Fatalf("blanking the body of a note whose subject is already blank: err = %v, want an empty-entry refusal", err)
	}
}

func TestTheStoreRefusesAnEmptyNoteWhicheverDoorBuiltIt(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	for _, kind := range []string{"note", "call"} {
		_, _, err := e.store(nil).LogActivity(ctx, LogActivityInput{Kind: kind, Source: "manual"})
		if _, ok := errors.AsType[*EmptyEntryError](err); !ok {
			t.Errorf("%s logged straight to the store: err = %v, want an empty-entry refusal", kind, err)
		}
	}
}
