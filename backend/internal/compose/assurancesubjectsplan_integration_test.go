// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Every deal read asks for the deal's win chance, and the chance reads the
// deal's evidence in one statement that takes longer to plan than to run for
// one deal. It keeps its generic plan from the first read, and binds no column
// a partial index's predicate compares, which a generic plan could not use.
func TestADealsEvidenceReadKeepsItsGenericPlan(t *testing.T) {
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	deal := integration.SeedIDRow(t, integration.OwnerConn(t), `
		INSERT INTO deal (id, pipeline_id, stage_id, name, owner_id, status, source, captured_by)
		VALUES ($1, $2, $3, 'Evidence Deal', $4, 'open', 'manual', 'test')`, pipeline, open, e.Rep1)
	sent := &sentStatements{}
	config := e.Pool.Config()
	config.ConnConfig.Tracer = sent
	config.MaxConns = 1
	pool, err := testdb.OwnPoolFromConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for range 2 {
		if err := database.WithTx(e.Admin(), pool, func(tx pgx.Tx) error {
			_, err := assuranceEvidenceSubjects(e.Admin(), tx, time.Now(), nil, []ids.UUID{deal})
			return err
		}); err != nil {
			t.Fatalf("reading the deal's evidence: %v", err)
		}
	}
	var prepared, generic int64
	if err := pool.QueryRow(t.Context(), `SELECT count(*), COALESCE(sum(generic_plans), 0) FROM pg_prepared_statements
		WHERE strpos(statement, 'AS last_customer_progress_at') > 0`).Scan(&prepared, &generic); err != nil {
		t.Fatalf("reading the kept plans: %v", err)
	}
	if prepared == 0 || generic == 0 {
		t.Fatalf("the evidence statement kept no generic plan: prepared=%d generic executions=%d", prepared, generic)
	}
	boundIndexedColumn := boundIndexedColumns(t, e.Pool)
	for _, sql := range sent.sql {
		if !strings.Contains(sql, "AS last_customer_progress_at") {
			continue
		}
		if found := boundIndexedColumn.FindString(sql); found != "" {
			t.Errorf("the evidence statement binds %q under a generic plan; spell it as a literal:\n%s", found, sql)
		}
	}
}
