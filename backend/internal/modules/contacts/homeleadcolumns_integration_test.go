// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestHomeLeadChangesCoverTheCardProjection(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	var body string
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT pg_get_functiondef('home_day_version_lead()'::regprocedure)`).Scan(&body)
	}); err != nil {
		t.Fatal(err)
	}
	compact := strings.Join(strings.Fields(body), "")
	for _, alias := range []string{"o.", "n."} {
		projection := alias + strings.Join(strings.Split(homeLeadColumns, ", "), ","+alias)
		if !strings.Contains(compact, "ROW("+projection+")") {
			t.Errorf("lead version trigger does not compare %s", projection)
		}
	}
}
