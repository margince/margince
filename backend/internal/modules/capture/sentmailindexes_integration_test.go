// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Postgres uses a partial index only when the query's own words prove the index
// predicate. A query that asks for status 'sent' alone must be served too.
func TestTheSentMailIndexesServeEveryFormOfTheSentTest(t *testing.T) {
	t.Parallel()
	owner := ownerConn(t)
	ctx := context.Background()
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back: %v", err)
		}
	}()
	// A test-sized table would be scanned whole whatever the indexes are.
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	for form, sent := range map[string]string{
		"taken by the provider": sentUserMailSQL("m"),
		"status alone":          `m.sender_kind = 'user' AND m.status = 'sent' AND m.user_id IS NOT NULL AND m.channel_user_id IS NULL`,
	} {
		for index, query := range map[string]string{
			"comms_outbound_party_admission": `SELECT m.activity_id, m.user_id FROM comms_outbound m WHERE m.party_admission_pending AND ` + sent + ` ORDER BY m.activity_id, m.user_id LIMIT 10`,
			"idx_comms_outbound_addressed":   `SELECT m.activity_id FROM comms_outbound m WHERE ` + sent + ` AND comms_outbound_addressed(m.recipients, m.cc) @> ARRAY['buyer@example.test']`,
		} {
			rows, err := tx.Query(ctx, `EXPLAIN (COSTS OFF) `+query)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			// BitmapOr pairs the index with another one, which reads the rows this index lacks.
			if text := strings.Join(plan, "\n"); !strings.Contains(text, index) || strings.Contains(text, "BitmapOr") {
				t.Errorf("%s: %s does not serve the read alone:\n%s", form, index, text)
			}
		}
	}
}
