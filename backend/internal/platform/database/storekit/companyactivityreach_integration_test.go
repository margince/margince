// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package storekit_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type reachPlanNode struct {
	NodeType string          `json:"Node Type"`     //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	Relation string          `json:"Relation Name"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	Plans    []reachPlanNode `json:"Plans"`         //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
}

func (n reachPlanNode) seqScans(relation string) int {
	count := 0
	if n.NodeType == "Seq Scan" && n.Relation == relation {
		count++
	}
	for _, child := range n.Plans {
		count += child.seqScans(relation)
	}
	return count
}

// An account's walk counts activity filed under its archived deals too, so the
// deal lookup by company needs an index that holds those deals.
// An index that leaves them out sends the walk through the whole deal table for
// each account on a page. No result test notices that.
func TestTheFiledReachFindsADealByItsCompanyThroughAnIndex(t *testing.T) {
	t.Parallel()
	pool := storePool(t)
	ctx := context.Background()
	var plan []struct {
		Plan reachPlanNode `json:"Plan"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	}
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
			return err
		}
		var raw []byte
		statement := `EXPLAIN (FORMAT JSON) ` + storekit.CompanyFiledActivityReach("$1::uuid")
		if err := tx.QueryRow(ctx, statement, ids.NewV7()).Scan(&raw); err != nil {
			return err
		}
		return json.Unmarshal(raw, &plan)
	})
	if err != nil {
		t.Fatalf("explaining the filed reach: %v", err)
	}
	if len(plan) != 1 {
		t.Fatalf("EXPLAIN answered %d plans, want 1", len(plan))
	}
	if scans := plan[0].Plan.seqScans("deal"); scans != 0 {
		t.Errorf("the filed reach reads the deal table in %d sequential scans, so no index serves a deal by its company", scans)
	}
}
