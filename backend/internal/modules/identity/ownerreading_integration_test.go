// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Every deal of one owner computes its standing as that owner. Two recomputes
// in flight must both read the seat, or a mailbox's mail waits in one line.
func TestTwoStandingReadsOfOneOwnerRunSideBySide(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "owner-reading")
	ctx := e.wsCtx(e.admin)
	owner := e.member.UserID.UUID

	first := e.begin(t)
	if _, _, err := e.svc.OwnerReadingAuthorityTx(ctx, first, owner); err != nil {
		t.Fatalf("first reading: %v", err)
	}
	second := e.begin(t)
	// A row lock held by the first reading would fail this at once, not hang.
	if _, err := second.Exec(ctx, `SET LOCAL lock_timeout = '1ms'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.OwnerReadingAuthorityTx(ctx, second, owner); err != nil {
		t.Fatalf("second reading while the first is open: %v", err)
	}
}

// A role change still waits for a reading in flight: the authorization lock,
// not the seat row, is what holds the owner's authority steady.
func TestARoleChangeWaitsForAStandingReadInFlight(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "owner-reading-hold")
	ctx := e.wsCtx(e.admin)
	reading := e.begin(t)
	if _, _, err := e.svc.OwnerReadingAuthorityTx(ctx, reading, e.member.UserID.UUID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- e.svc.ChangeUserRole(ctx, e.admin, e.member.UserID, "manager") }()
	waitForAnAuthorizationWaiter(t, reading)
	if err := reading.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("role change once the reading ended: %v", err)
	}
}

func (e *revocationEnv) begin(t *testing.T) pgx.Tx {
	t.Helper()
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Error(err)
		}
	})
	return tx
}
