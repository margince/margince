// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package meetingbrief

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The buyer's side is the room and the room's colleagues at its own company,
// as they work there now. A referrer elsewhere and a former employee are not.
func TestTheBuyersSideIsTheRoomAndItsColleagues(t *testing.T) {
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, os.Getenv("MARGINCE_TEST_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing the owner connection: %v", err)
		}
	})
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back: %v", err)
		}
	}()
	newgen, elsewhere := ids.NewV7(), ids.NewV7()
	daniel, nabil, stefan, former, stranger := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}
	exec(`INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'newgen AG', 'manual', 'human:seed'), ($2, 'Elsewhere GmbH', 'manual', 'human:seed')`, newgen, elsewhere)
	for _, contact := range []ids.UUID{daniel, nabil, stefan, former, stranger} {
		exec(`INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Someone', 'manual', 'human:seed')`, contact)
	}
	job := func(contact, company ids.UUID, ended bool) {
		t.Helper()
		end := "NULL"
		if ended {
			end = "now() - interval '30 days'"
		}
		exec(`INSERT INTO relationship (id, kind, contact_id, company_id, ended_at, source, captured_by)
			VALUES ($1, 'employment', $2, $3, `+end+`, 'manual', 'human:seed')`, ids.NewV7(), contact, company)
	}
	job(daniel, newgen, false)
	job(nabil, newgen, false)
	job(stefan, elsewhere, false)
	job(former, newgen, true)

	got, err := buyerSide(ctx, tx, []ids.UUID{daniel, nabil, stefan, former, stranger}, []ids.UUID{daniel})
	if err != nil {
		t.Fatal(err)
	}
	for contact, want := range map[ids.UUID]bool{daniel: true, nabil: true, stefan: false, former: false, stranger: false} {
		if got[contact] != want {
			t.Errorf("contact %s speaks for the buyer = %v, want %v", contact, got[contact], want)
		}
	}
}
