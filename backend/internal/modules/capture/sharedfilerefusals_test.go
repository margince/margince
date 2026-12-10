// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"testing"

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
			if _, err := r.StartSharedFileBackfill(ctx, ids.NewV7(), ids.UserID{}, nil, connector.BackfillEstimate{}, nil, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Errorf("the start answered %v, want a permission refusal", err)
			}
		})
	}
}
