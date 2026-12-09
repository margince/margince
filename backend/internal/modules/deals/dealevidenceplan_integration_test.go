// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// evidencePlanNode is the part of an EXPLAIN node this test reads.
type evidencePlanNode struct {
	Alias           string             `json:"Alias"`                  //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	IndexName       string             `json:"Index Name"`             //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	RemovedByFilter int64              `json:"Rows Removed by Filter"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	ActualLoops     int64              `json:"Actual Loops"`           //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	Plans           []evidencePlanNode `json:"Plans"`                  //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
}

// judgedRowsRead counts the links the judged-link probe read and threw away,
// over every loop; EXPLAIN reports the count per loop.
func (n evidencePlanNode) judgedRowsRead() (int64, []string) {
	var total int64
	var where []string
	if n.Alias == "judged" && n.RemovedByFilter > 0 {
		total = n.RemovedByFilter * max(n.ActualLoops, 1)
		where = append(where, fmt.Sprintf("%s threw away %d links over %d loops", n.IndexName, total, n.ActualLoops))
	}
	for _, child := range n.Plans {
		read, at := child.judgedRowsRead()
		total += read
		where = append(where, at...)
	}
	return total, where
}

// The deal evidence clause asks of each activity on a deal whether its link
// was judged unrelated or uncertain. The planner may drive that probe from the
// deal's side, once per activity. It must then find the deal's judged links
// without reading every link the deal has.
func TestADealsJudgedLinksAreFoundWithoutReadingItsHistory(t *testing.T) {
	t.Parallel()
	const history = 2000
	e := setupConfigEnv(t)
	busy, _, _ := twoStagePipeline(t, e)
	ctx := context.Background()
	if _, err := e.owner.Exec(ctx, `
		WITH made AS (
		  INSERT INTO activity (id, kind, direction, subject, occurred_at, created_at, source, captured_by)
		  SELECT public.uuidv7(), 'email', 'inbound', 'mail ' || n, now() - n * interval '1 hour',
		         now() - n * interval '1 hour', 'manual', 'human:x'
		    FROM generate_series(1, $2) AS n
		  RETURNING id)
		INSERT INTO activity_link (activity_id, entity_type, deal_id) SELECT id, 'deal', $1 FROM made`,
		busy.UUID, history); err != nil {
		t.Fatalf("seeding the long history: %v", err)
	}
	if _, err := e.owner.Exec(ctx, `ANALYZE activity_link`); err != nil {
		t.Fatalf("analyzing: %v", err)
	}

	var raw []byte
	if err := e.owner.QueryRow(ctx, `EXPLAIN (ANALYZE, FORMAT JSON)
		SELECT 1 FROM activity_link judged
		 WHERE judged.deal_id = $1 AND judged.deal_relevance IN ('`+relstrength.DealUnrelated+`', '`+relstrength.DealUncertain+`')`,
		busy.UUID).Scan(&raw); err != nil {
		t.Fatalf("explaining the judged-link probe: %v", err)
	}
	var plan []struct {
		Plan evidencePlanNode `json:"Plan"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	}
	if err := json.Unmarshal(raw, &plan); err != nil || len(plan) != 1 {
		t.Fatalf("EXPLAIN answered %d plans (%v), want 1", len(plan), err)
	}
	if read, where := plan[0].Plan.judgedRowsRead(); read > 0 {
		t.Errorf("finding a deal's judged links read %d of its %d unjudged links:\n%s",
			read, history, strings.Join(where, "\n"))
	}
}
