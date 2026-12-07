// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package finance

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// A company's suggestions find the customers that carry its keys through the
// trigram index on the folded name and domain. The index and the query spell
// that folding apart, so an edit to one leaves the other a scan of the whole
// directory. The directory is padded and analyzed, so the connection index is no
// cheaper path than the match-key index.
func TestACompanysSuggestionsFindTheirCustomersByTheMatchKeyIndex(t *testing.T) {
	t.Parallel()
	e := setupFinance(t)
	e.ownerExec(t, `
		INSERT INTO finance_external_customer (connection_id, external_customer_id, display_name, sync_hash, source, captured_by)
		SELECT $1, 'PAD-' || n, 'Padding Customer ' || n, 'hash', 'test', 'human:test'
		  FROM generate_series(1, 20000) n`, e.connection)
	t.Cleanup(func() {
		e.ownerExec(t, `DELETE FROM finance_external_customer WHERE connection_id = $1 AND external_customer_id LIKE 'PAD-%'`, e.connection)
	})
	e.ownerExec(t, `ANALYZE finance_external_customer`)
	query, args := keyedUnlinkedQuery(e.connection, []string{"northwindtraders", "northwind.example"})
	var plan string
	if err := e.store.tx(e.ctx, func(tx pgx.Tx) error {
		// The question is whether the index can serve the read, not whether this database's costs favour it.
		if _, err := tx.Exec(e.ctx, `SET LOCAL enable_seqscan = off`); err != nil {
			return err
		}
		return tx.QueryRow(e.ctx, `EXPLAIN (FORMAT JSON) `+query, args...).Scan(&plan)
	}); err != nil {
		t.Fatalf("planning the keyed read: %v", err)
	}
	if !strings.Contains(plan, `"idx_finance_external_customer_match_key"`) {
		t.Errorf("the keyed read does not use idx_finance_external_customer_match_key:\n%s", plan)
	}
}
