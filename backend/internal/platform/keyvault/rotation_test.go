// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package keyvault

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// noQueue is a transaction seam with no database behind it. A discard still
// reaches the vault when it cannot queue the ref.
func noQueue(context.Context, func(pgx.Tx) error) error {
	return errors.New("the unit lane has no database")
}

func TestSettleKeepsWhicheverCredentialTheRowNames(t *testing.T) {
	commitDropped := errors.New("conn closed")
	unreadable := errors.New("read failed")
	for name, tc := range map[string]struct {
		txErr       error
		names       func(created, retired Ref) (Ref, error)
		nothingMade bool
		want        RotationOutcome
		keepCreated bool
		keepRetired bool
	}{
		"committed": {want: RotationLanded, keepCreated: true},
		"the commit landed and reported an error": {txErr: commitDropped, names: func(c, _ Ref) (Ref, error) { return c, nil }, want: RotationLanded, keepCreated: true},
		"the transaction rolled back":             {txErr: commitDropped, names: func(_, r Ref) (Ref, error) { return r, nil }, want: RotationDropped, keepRetired: true},
		"the outcome cannot be read":              {txErr: commitDropped, names: func(Ref, Ref) (Ref, error) { return "", unreadable }, want: RotationUnknown, keepCreated: true, keepRetired: true},
		"nothing was created":                     {txErr: commitDropped, nothingMade: true, want: RotationDropped, keepRetired: true},
		"nothing was created and it committed":    {nothingMade: true, want: RotationDropped, keepRetired: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			vault := NewMemory()
			ws := ids.From[ids.WorkspaceKind](ids.NewV7())
			retired, err := vault.Put(ctx, ws, []byte("old"))
			if err != nil {
				t.Fatal(err)
			}
			var created Ref
			if !tc.nothingMade {
				if created, err = vault.Put(ctx, ws, []byte("new")); err != nil {
					t.Fatal(err)
				}
			}
			names := tc.names
			if names == nil {
				names = func(Ref, Ref) (Ref, error) { return "", errors.New("a committed rotation needs no read") }
			}
			got, err := Settle(ctx, vault, slog.New(slog.NewTextHandler(io.Discard, nil)), ws.UUID,
				Rotation{Created: created, Retired: retired, Lifecycle: "test"}, tc.txErr, noQueue,
				func(context.Context) (Ref, error) { return names(created, retired) })
			if got != tc.want {
				t.Fatalf("outcome %v, want %v (err %v)", got, tc.want, err)
			}
			if (err == nil) != (tc.want == RotationLanded || (tc.txErr == nil && tc.nothingMade)) {
				t.Fatalf("err = %v for outcome %v", err, got)
			}
			if !tc.nothingMade {
				if _, err := vault.Get(ctx, ws, created); (err == nil) != tc.keepCreated {
					t.Errorf("created credential kept = %v, want %v", err == nil, tc.keepCreated)
				}
			}
			if _, err := vault.Get(ctx, ws, retired); (err == nil) != tc.keepRetired {
				t.Errorf("retired credential kept = %v, want %v", err == nil, tc.keepRetired)
			}
		})
	}
}
