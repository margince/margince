// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// The phone lane reads contact_phone by number, so the plan must reach an index
// on the number instead of the whole table.
//
// The table is seeded with one number per contact and analyzed, so the planner
// prices the lookup from this test's rows. Without that it reads statistics
// left by earlier tests in the package, which often share one number. Then a
// walk of idx_contact_phone_contact in contact_id order looks cheaper.
//
// Mutation: drop idx_contact_phone_live_phone from the migrations.
func TestThePhoneLookupReadsItsIndex(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	e.execAs(ctx, t, `
		WITH seeded AS (
		  INSERT INTO contact (full_name, source, captured_by)
		  SELECT 'Caller ' || g, 'manual', 'human:test' FROM generate_series(1, 2000) g RETURNING id, full_name)
		INSERT INTO contact_phone (contact_id, phone, source, captured_by)
		SELECT id, '+4930100' || lpad(replace(full_name, 'Caller ', ''), 4, '0'), 'manual', 'human:test' FROM seeded`)
	analyzeAsOwner(t, "contact", "contact_phone")

	var plan []string
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "EXPLAIN "+contactByPhoneSQL, []string{"+49301000007"}, nil)
		if err != nil {
			return err
		}
		plan, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		t.Fatalf("explaining the phone lookup: %v", err)
	}
	if text := strings.Join(plan, "\n"); !strings.Contains(text, "idx_contact_phone_live_phone") {
		t.Fatalf("the phone lookup does not use idx_contact_phone_live_phone:\n%s", text)
	}
}
