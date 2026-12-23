// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

func TestContactFirstReadCost(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	contact := createdRecord(t, e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "Sam Buyer"})
	createdRecord(t, e, "/v1/activities", AnyMap{"kind": "email", "direction": "outbound", "subject": "Site visit", "links": []AnyMap{{"entity_type": "contact", "entity_id": contact}}})
	var recorder *testdb.StatementRecorder
	cold := e.RebootWith(t, func(cfg *pgxpool.Config) { recorder = testdb.RecordStatements(cfg) })
	recorder.Start()
	start := clocktest.Now(t)
	mustCall(t, cold, http.MethodGet, "/v1/contacts/"+contact+"/360", nil, http.StatusOK, nil)
	elapsed := clocktest.Now(t).Sub(start)
	sent, _, _ := recorder.Recorded()
	size, large := testdb.DistinctSQL(sent)
	t.Logf("contact first read %s, %d statements, %d distinct bytes, %d over 8 KiB", elapsed, len(sent), size, large)
	if len(sent) > 120 || size > 410<<10 || large > 16 || size == 0 {
		t.Errorf("unexpected contact first read cost %d statements, %d bytes, %d large statements", len(sent), size, large)
	}
}
