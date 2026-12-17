// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package searchreads

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A repeated search is planned with its words every time. After five runs of
// one named statement Postgres may switch to a generic plan, which keeps the
// query text a parameter and rebuilds every tsquery for each row it touches.
//
// The harness pool never names a statement, so this test opens the product's
// own pool config on ONE connection (OwnPoolFromConfig keeps its exec mode):
// any ranking statement cmd/api would cache, this connection caches too.
func TestARepeatedSearchIsNeverGenericallyPlanned(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	ctx := context.Background()
	admin := e.Admin()
	if _, err := e.Contacts.CreateContact(admin, contacts.CreateContactInput{
		FullName: "Henrike Vossberg", OwnerID: contactenv.UserIDPtr(&e.Rep1), Source: "manual",
	}); err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}

	cfg, err := database.PoolConfig(testdb.For(t).AppDSN)
	if err != nil {
		t.Fatalf("configuring the product pool: %v", err)
	}
	cfg.MinConns = 1
	cfg.MaxConns = 1
	pool, err := testdb.OwnPoolFromConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("opening the product pool: %v", err)
	}
	t.Cleanup(pool.Close)

	store := search.NewStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](e.WS)))
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.RepPerms)
	page, err := store.Search(reader, search.Input{Query: "vossberg", Types: []string{"contact"}})
	if err != nil || len(page.Hits) != 1 {
		t.Fatalf("search for a representative's own contact returned %d hits: %v", len(page.Hits), err)
	}
	const runs = 8
	for range runs {
		page, err := store.Search(admin, search.Input{Query: "vossberg", Types: []string{"contact"}})
		if err != nil {
			t.Fatalf("search: %v", err)
		}
		if len(page.Hits) != 1 {
			t.Fatalf("search found %d hits, want the one seeded contact", len(page.Hits))
		}
	}

	// This probe is itself a prepared statement carrying the marker, so it
	// excludes itself. An unnamed statement is never cached, so none remains.
	rows, err := pool.Query(ctx, `
		SELECT generic_plans, custom_plans FROM pg_prepared_statements
		 WHERE statement LIKE '%AS rtype%' AND statement NOT LIKE '%pg_prepared_statements%'`)
	if err != nil {
		t.Fatalf("reading the cached ranking statements: %v", err)
	}
	cached, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Generic, Custom int64 }])
	if err != nil {
		t.Fatalf("reading the cached ranking statements: %v", err)
	}
	if len(cached) != 0 {
		t.Fatalf("the connection caches %d ranking statements (generic/custom plans %v) after %d searches, "+
			"want none: a cached statement turns generic, and then each row rebuilds the tsquery", len(cached), cached, runs)
	}
}
