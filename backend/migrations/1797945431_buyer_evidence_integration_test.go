// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

func TestBuyerEvidenceRollbackPreservesSignals(t *testing.T) {
	t.Parallel()
	dsn, _ := dsns(t)
	conn := connect(t, dsn)
	resetSchema(t, conn)
	ctx := context.Background()
	history, err := migrations.CoreHistory()
	if err != nil {
		t.Fatal(err)
	}
	core := namespaceThroughVersion(t, history, "1797945432")
	if _, err := dbmigrate.Up(ctx, conn, core); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `
 WITH seller AS (INSERT INTO app_user(email,display_name) VALUES ('seller@buyer.test','Seller') RETURNING id),
 prospect AS (INSERT INTO lead(full_name,email,status,source,captured_by) VALUES ('Buyer','buyer@buyer.test','new','manual','human:test') RETURNING id)
 INSERT INTO lead_manual_signal(lead_id,factor,band,points,signal_kind,reason,set_by)
 SELECT prospect.id,'buyer_evidence','need',80,'fact','The buyer specified a delivery date.',seller.id FROM prospect,seller`); err != nil {
		t.Fatal(err)
	}
	if _, err := dbmigrate.Down(ctx, conn, core, 2); err == nil || !strings.Contains(err.Error(), "hold buyer evidence") {
		t.Fatalf("expected a refusal to discard evidence, got %v", err)
	}
	result, err := conn.Exec(ctx, `DELETE FROM lead_manual_signal WHERE factor='buyer_evidence'`)
	if err != nil || result.RowsAffected() != 1 {
		t.Fatalf("expected one preserved signal: %v, %v", result, err)
	}
	if _, err := dbmigrate.Down(ctx, conn, core, 2); err != nil {
		t.Fatal(err)
	}
	var validated bool
	var definition string
	if err := conn.QueryRow(ctx, `SELECT convalidated,pg_get_constraintdef(oid) FROM pg_constraint WHERE conname='lead_manual_signal_factor_check'`).Scan(&validated, &definition); err != nil {
		t.Fatal(err)
	}
	if !validated || strings.Contains(definition, "buyer_evidence") {
		t.Fatalf("old constraint not restored: %v, %s", validated, definition)
	}
}
