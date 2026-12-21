// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// timeoutOf is the statement timeout this transaction runs under.
func timeoutOf(ctx context.Context, t *testing.T, tx pgx.Tx) time.Duration {
	t.Helper()
	var seconds float64
	if err := tx.QueryRow(ctx, `SELECT extract(epoch FROM current_setting('statement_timeout')::interval)::float8`).Scan(&seconds); err != nil {
		t.Fatal(err)
	}
	return time.Duration(seconds * float64(time.Second))
}

// The pass's reads run under their own budget, above the pool's ceiling, and
// the budget does not outlive the transaction that asked for it.
func TestOwedReadsRunUnderTheirOwnStatementBudget(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	s := storeKnowing(e)
	ctx := asClassifier(e)
	var inside, after time.Duration
	if err := s.owedReadTx(ctx, func(tx pgx.Tx) error {
		inside = timeoutOf(ctx, t, tx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if inside != owedReadBudget {
		t.Fatalf("a read ran under %s, want %s", inside, owedReadBudget)
	}
	if err := s.tx(ctx, func(tx pgx.Tx) error {
		after = timeoutOf(ctx, t, tx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if after == owedReadBudget {
		t.Fatalf("the budget leaked past its transaction: %s", after)
	}
}
