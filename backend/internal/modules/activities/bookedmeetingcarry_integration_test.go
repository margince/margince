// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

// Every column that holds an activity id has one policy for a retired calendar
// copy: moved, kept or blocking. A table added later fails here until someone
// decides. A policy for a column that is gone fails too.
func TestEveryCopyReferenceHasOnePolicy(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	var columns []string
	if err := f.store.tx(f.ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(f.ctx, `
			SELECT t.relname || '.' || a.attname
			  FROM pg_constraint c
			  JOIN pg_class t ON t.oid = c.conrelid
			  JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
			  JOIN pg_attribute r ON r.attrelid = c.confrelid AND r.attnum = c.confkey[1]
			 WHERE c.contype = 'f' AND c.confrelid = 'public.activity'::regclass
			   AND cardinality(c.conkey) = 1 AND r.attname = 'id'`)
		if err != nil {
			return err
		}
		columns, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(columns) < 20 {
		t.Fatalf("the catalog lists %d foreign keys to activity, want the whole census", len(columns))
	}
	policies := []map[string]string{copyKeptReferences, copyMovedReferences, copyBlockingReferences}
	known := map[string]bool{}
	for _, column := range columns {
		known[column] = true
		held := 0
		for _, policy := range policies {
			if _, ok := policy[column]; ok {
				held++
			}
		}
		if held != 1 {
			t.Errorf("%s has %d copy policies, want exactly one", column, held)
		}
	}
	for _, policy := range policies {
		for column := range policy {
			if !known[column] {
				t.Errorf("%s has a copy policy but is no foreign key to activity(id)", column)
			}
		}
	}
}
