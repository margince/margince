// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// A shared mailbox has no seat behind it, so the file import's admin check
// runs before any database work.
func TestOnlyASignedInAdminImportsAFileIntoASharedMailbox(t *testing.T) {
	callers := map[string]context.Context{
		"no caller": context.Background(),
		"agent":     callerOf(principal.Principal{Type: principal.PrincipalAgent, ID: "agent:importer", UserID: ids.NewV7()}),
		"connector": callerOf(principal.Principal{Type: principal.PrincipalConnector, ID: "connector:graph", UserID: ids.NewV7()}),
	}
	r := NewRegistry(nil, nil, nil, nil)
	for name, ctx := range callers {
		t.Run(name, func(t *testing.T) {
			if _, err := r.SeatForSharedFileImport(ctx, ids.NewV7(), ids.From[ids.UserKind](ids.NewV7())); !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Errorf("the seat answered %v, want a permission refusal", err)
			}
			if err := r.ReplaceSharedFile(ctx, ids.NewV7(), ids.UserID{}, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Errorf("the replace answered %v, want a permission refusal", err)
			}
			if _, err := r.StartSharedFileBackfill(ctx, ids.NewV7(), ids.UserID{}, nil, connector.BackfillEstimate{}, nil, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Errorf("the start answered %v, want a permission refusal", err)
			}
		})
	}
}

// An admin passes the check, so the start, the seat and the replace reach the
// database, which this registry lacks. Each must refuse there, not before.
func TestAnAdminsFileImportReachesTheDatabaseAfterItsChecks(t *testing.T) {
	admin := callerOf(principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:admin", UserID: ids.NewV7(),
		Permissions: principal.Permissions{RoleKeys: []string{"admin"}},
	})
	r := NewRegistry(nil, nil, nil, nil)
	owner := ids.From[ids.UserKind](ids.NewV7())
	enqueue := func(context.Context, pgx.Tx, ids.UUID) error { return nil }
	stored := func(context.Context) error { return nil }
	if _, err := r.StartSharedFileBackfill(admin, ids.NewV7(), owner, nil, connector.BackfillEstimate{}, stored, nil); err == nil || errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a start without a scheduler answered %v", err)
	}
	if _, err := r.StartSharedFileBackfill(admin, ids.NewV7(), owner, nil, connector.BackfillEstimate{}, stored, enqueue); !errors.Is(err, database.ErrNoWorkspace) {
		t.Errorf("the start answered %v, want the missing database", err)
	}
	if err := r.ReplaceSharedFile(admin, ids.NewV7(), owner, stored); !errors.Is(err, database.ErrNoWorkspace) {
		t.Errorf("the replace answered %v, want the missing database", err)
	}
	if _, err := r.SeatForSharedFileImport(admin, ids.NewV7(), owner); !errors.Is(err, database.ErrNoWorkspace) {
		t.Errorf("the seat answered %v, want the missing database", err)
	}
	for name, err := range map[string]error{
		"member start": func() error {
			_, e := r.StartFileBackfill(admin, ProviderMailbox("graph"), owner, nil, connector.BackfillEstimate{}, stored, enqueue)
			return e
		}(),
		"member replace": r.ReplaceFile(admin, ProviderMailbox("graph"), owner, stored),
	} {
		if err == nil {
			t.Errorf("%s: a registry with no authority resolver must refuse", name)
		}
	}
}
