// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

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

type recordingTx struct {
	pgx.Tx
	query string
}

func (r *recordingTx) Exec(_ context.Context, query string, _ ...any) (pgconn.CommandTag, error) {
	r.query = query
	return pgconn.CommandTag{}, nil
}

func seatContext() context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, UserID: ids.NewV7(),
	})
}

// A restore that cannot clear the archived copies fails whole, so no stale
// hidden state is left to hide a later reply.
func TestARestoreThatCannotClearArchivedMailFails(t *testing.T) {
	if err := clearArchivedHidden(seatContext(), failingTx{}, []string{"t"}); !errors.Is(err, errInherit) {
		t.Fatalf("clearArchivedHidden = %v, want the failure returned", err)
	}
}

// A colleague who is neither the hider nor the mailbox owner cannot clear the
// state of archived mail they could not restore.
func TestClearingArchivedMailIsScopedToWhatTheSeatMayRestore(t *testing.T) {
	rec := &recordingTx{}
	if err := clearArchivedHidden(seatContext(), rec, []string{"t"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.hidden_by = $", "capture_import", "a.archived_at IS NOT NULL"} {
		if !strings.Contains(rec.query, want) {
			t.Errorf("query lacks %q:\n%s", want, rec.query)
		}
	}
}
