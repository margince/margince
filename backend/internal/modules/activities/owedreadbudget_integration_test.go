// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A pass read is cut at its budget, answers under the real one, and the budget
// does not reach the next ordinary transaction.
func TestOwedReadsRunUnderTheirOwnStatementBudget(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	ctx := asClassifier(e)
	store := storeKnowing(e)
	tight := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)).Bounded(time.Millisecond)).WithOwnDomains(fixedDomains(nil))
	_, _, err := tight.OwedBacklog(ctx, rulesetNew, clocktest.Now(t), 100, 400, 400)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "57014" {
		t.Fatalf("a read under one millisecond was not cut by the timeout: %v", err)
	}
	if got := store.ForOwedReads().db.Budget(); got != OwedReadBudget {
		t.Fatalf("ForOwedReads bounds to %s, want %s", got, OwedReadBudget)
	}
	if _, _, err := store.ForOwedReads().OwedBacklog(ctx, rulesetNew, clocktest.Now(t), 100, 400, 400); err != nil {
		t.Fatalf("a read under the owed budget failed: %v", err)
	}
	var next string
	if err := store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT current_setting('statement_timeout')`).Scan(&next)
	}); err != nil {
		t.Fatal(err)
	}
	if next == "2min" {
		t.Fatalf("the owed budget reached the next transaction: %s", next)
	}
}
