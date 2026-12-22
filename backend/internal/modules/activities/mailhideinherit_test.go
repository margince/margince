// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type failingTx struct{ pgx.Tx }

var errInherit = errors.New("inherit failed")

func (failingTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errInherit
}

// A reply on a hidden thread is never left visible: when the statement that
// hides it fails, the error reaches the log, which rolls back.
func TestAFailedInheritanceFailsTheLogInsteadOfLeavingTheReplyVisible(t *testing.T) {
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, UserID: ids.NewV7(),
	})
	err := inheritHiddenThread(ctx, failingTx{}, ids.ActivityID{UUID: ids.NewV7()},
		LogActivityInput{Kind: "email", ThreadKey: "t"})
	if !errors.Is(err, errInherit) {
		t.Fatalf("inheritHiddenThread = %v, want the failure returned", err)
	}
}

// A restore that cannot clear the archived copies fails whole, so no stale
// hidden state is left to hide a later reply.
func TestARestoreThatCannotClearArchivedMailFails(t *testing.T) {
	if err := clearArchivedHidden(context.Background(), failingTx{}, []string{"t"}); !errors.Is(err, errInherit) {
		t.Fatalf("clearArchivedHidden = %v, want the failure returned", err)
	}
}
