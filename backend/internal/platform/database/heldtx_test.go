// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package database

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type heldStub struct{ pgx.Tx }

func TestWithHeldTxJoinsWithoutClaimingAFreshStart(t *testing.T) {
	ctx := WithHeldTx(context.Background(), heldStub{})
	if !InTransaction(ctx) {
		t.Fatal("the held transaction was not joined")
	}
	if at, ok := snapshotStart(ctx); !ok || !at.Equal(time.Unix(0, 0)) {
		t.Fatalf("a held transaction must claim the epoch, got %v", at)
	}
}
