// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type failingHideTx struct{ pgx.Tx }

var errHide = errors.New("hide failed")

func (failingHideTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errHide
}

func TestASharedMailboxReplyCopiesWhatTheMailboxImportedWhoeverHidIt(t *testing.T) {
	t.Parallel()
	shared, seat := hiddenSiblingSQL(true), hiddenSiblingSQL(false)
	if !strings.Contains(shared, "ci.connection_id = $2") || strings.Contains(shared, "s.hidden_by = $2") {
		t.Errorf("shared mailbox predicate = %q", shared)
	}
	if !strings.Contains(seat, "s.hidden_by = $2") || !strings.Contains(seat, "ci.user_id = $2") {
		t.Errorf("seat predicate = %q", seat)
	}
}

func TestAFailedInheritanceFailsTheCaptureForASeatAndForASharedMailbox(t *testing.T) {
	t.Parallel()
	id := ids.ActivityID{UUID: ids.NewV7()}
	seat := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, UserID: ids.NewV7(),
	})
	shared := withSharedMailbox(principal.WithActor(context.Background(), sharedMailboxPrincipal("gmail")), ids.NewV7())
	for name, ctx := range map[string]context.Context{"seat": seat, "shared": shared} {
		if err := inheritHiddenThread(ctx, failingHideTx{}, id, true); !errors.Is(err, errHide) {
			t.Errorf("%s: inheritHiddenThread = %v, want the failure returned", name, err)
		}
	}
	if err := inheritHiddenThread(context.Background(), failingHideTx{}, id, true); err != nil {
		t.Errorf("no importer: %v", err)
	}
}
