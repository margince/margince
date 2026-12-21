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
	budgetOf := func(run func(context.Context, func(pgx.Tx) error) error) time.Duration {
		var got time.Duration
		if err := run(ctx, func(tx pgx.Tx) error {
			got = timeoutOf(ctx, t, tx)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := budgetOf(s.owedReadTx); got != owedReadBudget {
		t.Fatalf("a read ran under %s, want %s", got, owedReadBudget)
	}
	if got := budgetOf(s.tx); got == owedReadBudget {
		t.Fatalf("the budget leaked past its transaction: %s", got)
	}
}
