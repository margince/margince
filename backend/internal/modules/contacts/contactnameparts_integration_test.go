// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// A display name that is the plain join of the parts follows a change to them.
// One somebody typed differently, or one the update itself changes, stays.
func TestChangingANamePartUpdatesOnlyAPlainJoinedDisplayName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		storedFull   string
		update       UpdateContactInput
		wantFullName string
	}{
		{
			"a plain join follows the new first name", "Jonh Doe",
			UpdateContactInput{FirstName: new("John")},
			"John Doe",
		},
		{
			"a plain join follows a cleared last name", "Jonh Doe",
			UpdateContactInput{Clear: []string{"last_name"}},
			"Jonh",
		},
		{
			"the edit form's unchanged display name is no choice", "Jonh Doe",
			UpdateContactInput{FullName: new("Jonh Doe"), FirstName: new("John")},
			"John Doe",
		},
		{
			"a hand-typed display name stays", "Dr. Jonh Doe",
			UpdateContactInput{FirstName: new("John")},
			"Dr. Jonh Doe",
		},
		{
			"a display name the update sends stays", "Jonh Doe",
			UpdateContactInput{FullName: new("Johnny D."), FirstName: new("John")},
			"Johnny D.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := setupDedupe(t)
			ctx := e.as()
			created, err := e.store.CreateContact(ctx, CreateContactInput{
				FullName: tc.storedFull, FirstName: new("Jonh"), LastName: new("Doe"), Source: "manual",
			})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			got, err := e.store.UpdateContact(ctx, ids.From[ids.ContactKind](ids.UUID(created.Id)), tc.update)
			if err != nil {
				t.Fatalf("update: %v", err)
			}
			if got.FullName != tc.wantFullName {
				t.Fatalf("full_name %q, want %q", got.FullName, tc.wantFullName)
			}
		})
	}
}

// An imported part that joins to the stored part past the import bound is
// refused on full_name, and the stored name stays.
func TestAnImportedPartJoiningPastTheBoundIsRefused(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	part := ContactNameLimit * 2 / 3
	last := strings.Repeat("b", part)
	created, err := e.store.CreateContact(e.as(), CreateContactInput{
		FullName: "Ada " + last, FirstName: new("Ada"), LastName: &last, Source: "manual",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	id := ids.From[ids.ContactKind](ids.UUID(created.Id))
	imported := storekit.WithImportRun(e.as(), ids.NewV7())
	_, err = e.store.UpdateContact(imported, id, UpdateContactInput{FirstName: new(strings.Repeat("a", part))})
	refusal, ok := errors.AsType[*ContactNameTooLongError](err)
	if !ok || refusal.Field != contactNameColumn || refusal.Runes != 2*part+1 {
		t.Fatalf("err = %v, want full_name refused at %d characters", err, 2*part+1)
	}
	got, err := e.store.GetContact(e.as(), id, storekit.LiveOnly)
	if err != nil || got.FullName != created.FullName {
		t.Fatalf("full_name %q, %v; want %q kept", got.FullName, err, created.FullName)
	}
}

// A rename made through the parts is re-checked for duplicates as a full_name
// edit is.
func TestRenamingThroughTheNamePartsQueuesThePair(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	first := e.plainContact(ctx, t, "Gerhard Sahner", "info@gerhard-sahner.test")
	second, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Max Mustermann", FirstName: new("Max"), LastName: new("Mustermann"), Source: "manual",
		Emails: []ContactEmailInput{{Email: "sahner@innoscripta.test", EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("create the second record: %v", err)
	}
	secondID := ids.UUID(second.Id)
	if pairs := openCandidatePairs(ctx, t, e, "contact", secondID); len(pairs) != 0 {
		t.Fatalf("got %d pairs before the rename, want 0", len(pairs))
	}

	if _, err := e.store.UpdateContact(ctx, ids.From[ids.ContactKind](secondID), UpdateContactInput{
		FirstName: new("Gerhard"), LastName: new("Sahner"),
	}); err != nil {
		t.Fatalf("rename through the parts: %v", err)
	}

	pairs := openCandidatePairs(ctx, t, e, "contact", secondID)
	if len(pairs) != 1 || pairs[0].OtherID != first.String() {
		t.Fatalf("got pairs %+v, want exactly the pair with the first record", pairs)
	}
}

// A colleague types a display name and commits while the parts edit waits on the
// row. The edit decides on that name, so the join never overwrites it.
func TestAPartsEditDecidesOnTheDisplayNameCommittedBeforeIt(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	created, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Jonh Doe", FirstName: new("Jonh"), LastName: new("Doe"), Source: "manual",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	id := ids.UUID(created.Id)

	holder, err := e.store.db.Pool().Begin(ctx)
	if err != nil {
		t.Fatalf("opening the colleague's transaction: %v", err)
	}
	t.Cleanup(func() {
		if err := holder.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("releasing the colleague's transaction: %v", err)
		}
	})
	var pid int
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatalf("reading the colleague's backend pid: %v", err)
	}
	if _, err := holder.Exec(ctx, `UPDATE contact SET full_name = 'Dr. Jonh Doe' WHERE id = $1`, id); err != nil {
		t.Fatalf("typing the display name: %v", err)
	}

	type result struct {
		fullName string
		err      error
	}
	done := make(chan result, 1)
	go func() {
		got, err := e.store.UpdateContact(ctx, ids.From[ids.ContactKind](id), UpdateContactInput{FirstName: new("John")})
		done <- result{got.FullName, err}
	}()
	if _, finished := waitUntilBlocked(t, holder, pid, done); finished {
		t.Fatal("the parts edit finished without waiting on the colleague's row lock")
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatalf("committing the colleague's name: %v", err)
	}
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("the parts edit: %v", got.err)
		}
		if got.fullName != "Dr. Jonh Doe" {
			t.Fatalf("full_name %q, want the colleague's %q", got.fullName, "Dr. Jonh Doe")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the parts edit never finished after the colleague committed")
	}
}

// A rename to another contact's name leaves no old name part behind, and a reload of
// the record reads the parts as cleared. A part the rename states is kept as stated.
func TestRenamingToAnotherNameClearsTheOldNameParts(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	for name, tc := range map[string]struct {
		rename    UpdateContactInput
		wantFirst *string
	}{
		"the name alone":                {UpdateContactInput{FullName: new("Maria Neumann")}, nil},
		"the name and its parts":        {UpdateContactInput{FullName: new("Maria Neumann"), FirstName: new("Stefan"), LastName: new("Altmann")}, nil},
		"the name and a new first name": {UpdateContactInput{FullName: new("Maria Neumann"), FirstName: new("Maria")}, new("Maria")},
	} {
		t.Run(name, func(t *testing.T) {
			created, err := e.store.CreateContact(ctx, CreateContactInput{
				FullName: "Stefan Altmann", FirstName: new("Stefan"), LastName: new("Altmann"), Source: "manual",
			})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			id := ids.From[ids.ContactKind](ids.UUID(created.Id))
			if _, err := e.store.UpdateContact(ctx, id, tc.rename); err != nil {
				t.Fatalf("rename: %v", err)
			}
			got, err := e.store.GetContact(ctx, id, storekit.LiveOnly)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if got.FullName != "Maria Neumann" || optional.OrEmpty(got.FirstName) != optional.OrEmpty(tc.wantFirst) || got.LastName != nil {
				t.Fatalf("got %q / %v / %v, want Maria Neumann / %v / no last name", got.FullName, got.FirstName, got.LastName, tc.wantFirst)
			}
		})
	}
}
