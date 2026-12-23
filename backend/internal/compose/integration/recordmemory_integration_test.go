// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

func TestRecordPagesBoundRetainedPostgresMemory(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	contact := createdRecord(t, e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "Sam Buyer"})
	company := createdRecord(t, e, "/v1/companies", AnyMap{"display_name": "Northwind", "source": "manual"})
	createdRecord(t, e, "/v1/activities", AnyMap{"kind": "email", "direction": "inbound", "subject": "Site visit", "links": []AnyMap{{"entity_type": "contact", "entity_id": contact}, {"entity_type": "company", "entity_id": company}}})

	// Keep every plan on one fresh backend, including the second visit.
	records := e.RebootWith(t, func(cfg *pgxpool.Config) {
		cfg.MaxConns = 1
		cfg.MinConns = 0
		cfg.MaxConnLifetime = 0
		cfg.MaxConnLifetimeJitter = 0
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement
	})
	for visit := range 2 {
		for _, read := range []struct {
			path     string
			limitMiB int64
		}{
			{"/v1/contacts/" + contact + "/360", 70},
			{"/v1/companies/" + company + "/360", 160},
			{"/v1/activities/latest-inbound?entity_type=contact&entity_id=" + contact, 200},
			{"/v1/activities/latest-inbound?entity_type=company&entity_id=" + company, 220},
		} {
			mustCall(t, records, "GET", read.path, nil, 200, nil)
			held, top, ok := growthConnectionMemory(t, e, records, false)
			if !ok || held.Contexts <= 0 || records.Pool.Stat().NewConnsCount() != 1 {
				t.Fatal("expected one persistent PostgreSQL backend")
			}
			limit := read.limitMiB
			if visit > 0 {
				limit = 220
			}
			t.Logf("visit %d after %s retained %d MiB (%s)", visit+1, read.path, held.Contexts>>20, top)
			if held.Contexts > limit<<20 {
				t.Errorf("retained PostgreSQL memory exceeded %d MiB", limit)
			}
		}
	}
}

// The definer reads only its caller's backend in the throwaway bench database.
// RssAnon includes memory the allocator retains after planning.
const growthMemoryReader = `CREATE OR REPLACE FUNCTION public.bench_growth_backend_memory()
      RETURNS TABLE (total bigint, private bigint, largest text)
      LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog
      AS $$ SELECT sum(total_bytes)::bigint,
                   CASE WHEN pg_has_role(current_user,'pg_read_server_files','USAGE') THEN (substring(pg_read_file('/proc/self/status', true) FROM 'RssAnon:\s*(\d+) kB'))::bigint * 1024 END,
                   (SELECT string_agg(name || '=' || (bytes >> 20) || 'MB', ' ' ORDER BY bytes DESC)
                      FROM (SELECT name, sum(total_bytes)::bigint AS bytes FROM pg_backend_memory_contexts
                             GROUP BY name ORDER BY bytes DESC LIMIT 3) top)
              FROM pg_backend_memory_contexts $$`

// Memory peaks are independent across connections; the largest context kinds
// belong to the connection with the highest context total.
func growthConnectionMemory(t *testing.T, e, env *apptest.AppEnv, requirePrivate bool) (growthMemory, string, bool) {
	t.Helper()
	ctx := t.Context()
	if _, err := e.Owner.Exec(ctx, growthMemoryReader); err != nil {
		t.Fatalf("installing the bench's memory reader: %v", err)
	}
	idle := env.Pool.AcquireAllIdle(ctx)
	defer func() {
		for _, conn := range idle {
			conn.Release()
		}
	}()
	var most growthMemory
	var largest string
	for _, conn := range idle {
		var held int64
		var private *int64
		var kinds string
		if err := conn.QueryRow(ctx, `SELECT total, private, largest FROM public.bench_growth_backend_memory()`,
			pgx.QueryExecModeSimpleProtocol).Scan(&held, &private, &kinds); err != nil {
			t.Fatalf("reading backend memory (owner needs pg_read_server_files or superuser rights): %v", err)
		}
		if held > most.Contexts {
			most.Contexts, largest = held, kinds
		}
		if requirePrivate && (private == nil || *private <= 0) {
			t.Fatal("reading backend RssAnon requires Postgres on Linux and an owner with pg_read_server_files or superuser rights")
		}
		if private != nil {
			most.Private = max(most.Private, *private)
		}
	}
	return most, largest, len(idle) > 0
}
