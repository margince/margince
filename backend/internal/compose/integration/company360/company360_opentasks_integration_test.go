// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	company360svc "github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seedOpenTasks files many open tasks on the company in one statement.
func seedOpenTasks(t *testing.T, e *recordfixture.Env, company ids.UUID, count int, audience string) {
	t.Helper()
	e.WsExec(t, fmt.Sprintf(`
		WITH filed AS (
		  INSERT INTO activity (kind, subject, occurred_at, source, captured_by, audience)
		  SELECT 'task', 'Task ' || n, now(), 'manual', 'human:x', '%s' FROM generate_series(1, %d) n
		  RETURNING id)
		INSERT INTO activity_link (activity_id, entity_type, company_id)
		SELECT id, 'company', $1 FROM filed`, audience, count), company)
}

func servedCompanyPage(t *testing.T, e *recordfixture.Env, company ids.CompanyID) companiesapi.Company360 {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/companies/"+company.String()+"/360", nil).
		WithContext(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms))
	company360svc.NewHandlers(company360Service(e)).
		GetCompany360(rec, req, commonapi.Id(company.UUID), companiesapi.GetCompany360Params{})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body.String())
	}
	var page companiesapi.Company360
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decoding the page: %v", err)
	}
	if page.NextSteps == nil || page.NextSteps.Page.Total == nil {
		t.Fatalf("the page carries no counted open tasks: %+v", page.NextSteps)
	}
	return page
}

func TestTheCompanyPageCountsEveryOpenTaskTheReaderMaySee(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Busy Account", &e.Rep1))

	if none := servedCompanyPage(t, e, company).NextSteps; *none.Page.Total != 0 || none.Page.HasMore || len(none.Data) != 0 {
		t.Errorf("a company with no task counts %d, has_more %v", *none.Page.Total, none.Page.HasMore)
	}
	seedOpenTasks(t, e, company.UUID, 28, "workspace")
	seedOpenTasks(t, e, company.UUID, 4, "participants")
	if some := servedCompanyPage(t, e, company).NextSteps; *some.Page.Total != 28 || some.Page.HasMore || len(some.Data) != 28 {
		t.Errorf("%d rows of %d, has_more %v; want all 28 readable tasks and no hidden one counted",
			len(some.Data), *some.Page.Total, some.Page.HasMore)
	}
	seedOpenTasks(t, e, company.UUID, 75, "workspace")
	if many := servedCompanyPage(t, e, company).NextSteps; *many.Page.Total != 103 || !many.Page.HasMore || len(many.Data) != 100 {
		t.Errorf("%d rows of %d, has_more %v; want 100 of 103", len(many.Data), *many.Page.Total, many.Page.HasMore)
	}
}

// A model prompt is written from this read, so it keeps the short page.
func TestAComposedReadKeepsTheShortTaskPage(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Busy Account", &e.Rep1))
	seedOpenTasks(t, e, company.UUID, 28, "workspace")

	page, err := company360Service(e).Assemble(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms), company)
	if err != nil {
		t.Fatalf("assembling the page: %v", err)
	}
	if len(page.NextSteps.Data) != 25 || !page.NextSteps.Page.HasMore {
		t.Errorf("%d rows, has_more %v; want 25 and more", len(page.NextSteps.Data), page.NextSteps.Page.HasMore)
	}
}
