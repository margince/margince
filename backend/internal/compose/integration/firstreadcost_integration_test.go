// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

// Each read starts on an app with no prepared statements. Its distinct SQL is
// what a new connection has to parse, plan and keep.
func TestFirstRecordReadCost(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	contact := createdRecord(t, e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "Sam Buyer"})
	company := createdRecord(t, e, "/v1/companies", AnyMap{"display_name": "Northwind", "source": "manual"})
	stages := apptest.DiscoverSeededPipeline(t, e)
	deal := createdRecord(t, e, "/v1/deals", AnyMap{
		"name": "Northwind renewal", "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "company_id": company, "source": "manual",
	})
	createdRecord(t, e, "/v1/activities", AnyMap{"kind": "email", "direction": "outbound", "subject": "Site visit", "links": []AnyMap{{"entity_type": "contact", "entity_id": contact}}})
	createdRecord(t, e, "/v1/activities", AnyMap{"kind": "email", "direction": "inbound", "subject": "Site visit answer", "links": []AnyMap{
		{"entity_type": "contact", "entity_id": contact}, {"entity_type": "company", "entity_id": company},
	}})
	// Only the read of what each deal waits for puts this subject in a title.
	const overdue = "Send the renewal quote"
	createdRecord(t, e, "/v1/activities", AnyMap{"kind": "task", "subject": overdue, "due_at": "2026-01-05T09:00:00Z", "links": []AnyMap{{"entity_type": "deal", "entity_id": deal}}})

	for _, read := range []struct {
		name, path, shows              string
		statements, distinctKiB, large int
	}{
		{"contact page", "/v1/contacts/" + contact + "/360", "Site visit", 120, 410, 16},
		{"company page", "/v1/companies/" + company + "/360", `"title":"` + overdue + `"`, 120, 740, 16},
		{"latest inbound of a contact", "/v1/activities/latest-inbound?entity_type=contact&entity_id=" + contact, "Site visit answer", 120, 385, 10},
		{"latest inbound of a company", "/v1/activities/latest-inbound?entity_type=company&entity_id=" + company, "Site visit answer", 120, 405, 10},
	} {
		var recorder *testdb.StatementRecorder
		cold := e.RebootWith(t, func(cfg *pgxpool.Config) { recorder = testdb.RecordStatements(cfg) })
		recorder.Start()
		start := clocktest.Now(t)
		var body json.RawMessage
		mustCall(t, cold, http.MethodGet, read.path, nil, http.StatusOK, &body)
		elapsed := clocktest.Now(t).Sub(start)
		sent, _, _ := recorder.Recorded()
		size, large := testdb.DistinctSQL(sent)
		t.Logf("%s first read %s, %d statements, %d distinct bytes, %d over 8 KiB", read.name, elapsed, len(sent), size, large)
		if !strings.Contains(string(body), read.shows) {
			t.Errorf("the %s does not show %q, so its cost leaves out that read", read.name, read.shows)
		}
		if size == 0 || len(sent) > read.statements || size > read.distinctKiB<<10 || large > read.large {
			t.Errorf("%s first read cost %d statements, %d bytes, %d large statements; the limits are %d, %d KiB, %d",
				read.name, len(sent), size, large, read.statements, read.distinctKiB, read.large)
		}
	}
}
