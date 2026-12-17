// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360_test

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The page runs its sections on generic plans. Its timeline takes longer to
// plan than to run, so its connection must keep that plan for the next open.
func TestTheCompanyPageKeepsItsTimelinePlan(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Opened twice", &e.Rep1))
	config := e.Pool.Config()
	config.MaxConns, config.MinConns = 1, 0
	pool, err := testdb.OwnPoolFromConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	page := company360.NewService(pool, e.Contacts, e.Deals, e.Projects, approvals.NewService(e.DB()),
		func() time.Time { return clocktest.Now(t) })
	for range 2 {
		if _, err := page.Assemble(e.Admin(), company); err != nil {
			t.Fatal(err)
		}
	}
	var kept, reused int
	if err := pool.QueryRow(context.Background(), `SELECT count(*), coalesce(sum(generic_plans), 0)
		FROM pg_prepared_statements WHERE statement LIKE 'SELECT a.system_text, a.id%LIMIT%'`).Scan(&kept, &reused); err != nil {
		t.Fatal(err)
	}
	if kept == 0 || reused <= kept {
		t.Errorf("two opens left %d timeline statements run %d times on a generic plan, want each reused", kept, reused)
	}
}
