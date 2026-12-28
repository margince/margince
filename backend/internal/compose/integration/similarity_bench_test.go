// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Capture the exact ranked statement, including the reader's visibility gates.
type similarityTrace struct{ query pgx.TraceQueryStartData }

func (tr *similarityTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, "SELECT rtype, id, title, sim, whole") {
		tr.query = q
	}
	return ctx
}
func (*similarityTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func benchSimilarity(t *testing.T, owner *pgx.Conn, dsn string, ws ids.UUID, spec benchTierSpec) []search.QueryStats {
	t.Helper()
	const width = 1536
	const model = "bench:1536"
	benchExec(t, owner, spec.tier, `INSERT INTO embedding(entity_type,entity_id,chunk_hash,model,embedding_half)
 SELECT kind,id,id::text,@model,array_fill(0.5::real,ARRAY[@width::int-1]) || ARRAY[(hashtext(id::text)%1000)::real/1000] FROM (
 SELECT 'activity' AS kind,id FROM activity WHERE kind='email'
 UNION ALL SELECT 'contact',id FROM contact
 UNION ALL SELECT 'company',id FROM company) records`, pgx.StrictNamedArgs{"width": width, "model": model})
	benchExec(t, owner, spec.tier, "ANALYZE embedding")
	ctx := benchSearchCtx(ws)
	var trace similarityTrace
	pool, err := testdb.OwnPoolWith(ctx, dsn, func(cfg *pgxpool.Config) { cfg.ConnConfig.Tracer = &trace })
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := search.NewStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](ws)))
	query := make([]float32, width)
	query[width-1] = 1
	var out []search.QueryStats
	for _, study := range []struct {
		name  string
		kinds []string
	}{{"similar_mail", []string{"activity"}}, {"similar_records", []string{"contact", "company"}}} {
		trace.query = pgx.TraceQueryStartData{}
		stats, err := benchRuns(study.name, Perf10Budget, spec, func() error {
			hits, err := store.SimilarEntities(ctx, query, model, 20, study.kinds...)
			if err != nil {
				return err
			}
			if len(hits) != 20 {
				return fmt.Errorf("%s: got %d matches, want 20", study.name, len(hits))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if trace.query.SQL == "" {
			t.Fatal("missing ranked query")
		}
		rows, err := pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+trace.query.SQL, trace.query.Args...)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s (%d dimensions)\n%s", study.name, width, strings.Join(plan, "\n"))
		out = append(out, stats)
	}
	return out
}
