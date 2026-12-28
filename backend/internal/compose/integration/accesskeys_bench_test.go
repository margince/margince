// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"context"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The tier seed has manual workspace activities linked to unowned records.
// These keys describe that fixture alone. Any change must agree row by row
// with both production gates before a timing is reported.
func benchAccessKeys(t *testing.T, owner *pgx.Conn, ws ids.UUID, spec benchTierSpec) {
	t.Helper()
	ctx := context.Background()
	benchExec(t, owner, spec.tier, "BEGIN")
	defer benchExec(t, owner, spec.tier, "ROLLBACK")
	benchExec(t, owner, spec.tier, "SET LOCAL plan_cache_mode=force_generic_plan")
	author := ids.NewV7()
	benchExec(t, owner, spec.tier, "CREATE TEMP TABLE trial_activity AS SELECT * FROM activity")
	benchExec(t, owner, spec.tier, `UPDATE trial_activity SET captured_by=@actor,audience='participants' WHERE captured_by='human:bench' AND hashtext(id::text)%8=0`, pgx.StrictNamedArgs{"actor": "human:" + author.String()})
	benchExec(t, owner, spec.tier, "ANALYZE trial_activity")
	elapsed := timed(func() {
		benchExec(t, owner, spec.tier, `CREATE TEMP TABLE trial_access AS
 SELECT id,ARRAY[CASE WHEN audience='workspace' THEN 'workspace' ELSE captured_by END] AS keys FROM trial_activity`)
		benchExec(t, owner, spec.tier, "CREATE INDEX ON trial_access USING gin(keys)")
		benchExec(t, owner, spec.tier, "ANALYZE trial_access")
	})
	var count, size int64
	if err := owner.QueryRow(ctx, "SELECT count(*),pg_total_relation_size('trial_access') FROM trial_access").Scan(&count, &size); err != nil {
		t.Fatal(err)
	}
	if count != int64(spec.bulkActivities+spec.anchorTouches) {
		t.Fatalf("unexpected activity count %d", count)
	}
	t.Logf("access trial build=%s rows=%d bytes=%d", elapsed, count, size)
	for index, objects := range [][]string{{"contact", "company"}, {"contact"}, {"company"}, nil} {
		reader := benchReaderCtx(ws, append([]string{"activity"}, objects...)...)
		actor, ok := principal.Actor(reader)
		if !ok {
			t.Fatal("missing benchmark reader")
		}
		if index == 0 {
			actor.UserID = author
		}
		actor.ID = "human:" + actor.UserID.String()
		if index > 1 {
			actor.Permissions.RowScope = principal.RowScopeOwn
		}
		reader = principal.WithActor(reader, actor)
		keys := []string{"workspace", actor.ID}
		for _, gate := range []struct {
			name   string
			render func(context.Context, string, func(any) int) (string, error)
		}{
			{"discover", auth.ActivityDiscoverClause}, {"content", auth.ActivityContentClause},
		} {
			var args []any
			add := func(v any) int { args = append(args, v); return len(args) }
			predicate, err := gate.render(reader, "a", add)
			if err != nil {
				t.Fatal(err)
			}
			query := "SELECT count(*) FROM trial_activity a WHERE " + predicate
			expected := "k.keys"
			if gate.name == "discover" {
				expected = "ARRAY['workspace']"
			}
			check := "SELECT count(*) FROM trial_activity a JOIN trial_access k ON a.id=k.id WHERE (" + predicate + ") IS DISTINCT FROM (" + expected + " && $" + strconv.Itoa(len(args)+1) + "::text[])"
			var different int64
			if err := owner.QueryRow(ctx, check, append(args, keys)...).Scan(&different); err != nil {
				t.Fatal(err)
			}
			if different != 0 {
				t.Fatalf("%s for %v disagrees on %d rows", gate.name, keys, different)
			}
			t.Logf("%s for %v: all %d rows agree", gate.name, keys, count)
			measureAccess(t, owner, "rule", query, args...)
		}
		measureAccess(t, owner, "keys", "SELECT count(*) FROM trial_access WHERE keys && $1::text[]", keys)
	}
}

func measureAccess(t *testing.T, conn *pgx.Conn, name, query string, args ...any) {
	t.Helper()
	ctx := context.Background()
	memory := func() int64 {
		var bytes int64
		if err := conn.QueryRow(ctx, "SELECT coalesce(sum(total_bytes),0)::bigint FROM pg_backend_memory_contexts WHERE name LIKE 'CachedPlan%'").Scan(&bytes); err != nil {
			t.Fatal(err)
		}
		return bytes
	}
	before := memory()
	if _, err := conn.Prepare(ctx, name, query); err != nil {
		t.Fatal(err)
	}
	var count int64
	for i := range 4 {
		elapsed := timed(func() {
			if err := conn.QueryRow(ctx, name, args...).Scan(&count); err != nil {
				t.Fatal(err)
			}
		})
		if i > 0 {
			t.Logf("%s visible=%d elapsed=%s", name, count, elapsed)
		}
	}
	t.Logf("%s cached plan bytes=%d", name, memory()-before)
	if err := conn.Deallocate(ctx, name); err != nil {
		t.Fatal(err)
	}
}
