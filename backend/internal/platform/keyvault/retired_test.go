// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package keyvault

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var errQueueRefused = errors.New("the queue table refused the row")

// refusingTx is an open transaction whose every statement fails.
type refusingTx struct{ pgx.Tx }

func (refusingTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errQueueRefused
}

func TestARefusedRetireNamesTheSecretAndKeepsTheCause(t *testing.T) {
	err := Retire(context.Background(), refusingTx{}, Ref("ref-1"), "test")
	if !errors.Is(err, errQueueRefused) || !strings.Contains(err.Error(), "queueing secret") {
		t.Fatalf("Retire = %v, want the queue's refusal, wrapped with what was being queued", err)
	}
	if err := Retire(context.Background(), refusingTx{}, "", "test"); err != nil {
		t.Errorf("an empty ref was sent to the queue: %v", err)
	}
}

// A ref the queue refuses still reaches the vault's delete: only the sweep's
// retry is lost.
func TestADiscardWhoseQueueRefusesStillDeletes(t *testing.T) {
	ctx := context.Background()
	ws := ids.From[ids.WorkspaceKind](ids.NewV7())
	vault := NewMemory()
	ref, err := vault.Put(ctx, ws, []byte("sealed"))
	if err != nil {
		t.Fatal(err)
	}
	inTx := func(ctx context.Context, fn func(pgx.Tx) error) error { return fn(refusingTx{}) }
	Discard(ctx, errors.New("the write was refused"), inTx, vault, slog.New(slog.NewTextHandler(io.Discard, nil)), ws.UUID, "test", ref)
	if _, err := vault.Get(ctx, ws, ref); !errors.Is(err, ErrNotFound) {
		t.Errorf("the discarded secret outlived a refused queue: %v", err)
	}
}

func TestASweepWithNoVaultIsRefused(t *testing.T) {
	destroyed, err := SweepRetired(context.Background(), nil, nil, 10)
	if err == nil || destroyed != 0 {
		t.Fatalf("SweepRetired with no vault = %d, %v; want a refusal", destroyed, err)
	}
}
