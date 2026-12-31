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
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seedOpenTasks files tasks of a colleague's on the company, and returns them.
func seedOpenTasks(t *testing.T, e *recordfixture.Env, company ids.UUID, count int) []ids.ActivityID {
	t.Helper()
	filed := make([]ids.ActivityID, 0, count)
	for n := range count {
		task, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "task", Subject: new(fmt.Sprintf("Task %d", n)), Source: "manual",
			Links: []activities.ActivityLinkInput{{EntityType: "company", EntityID: company}},
		})
		if err != nil {
			t.Fatalf("logging task %d: %v", n, err)
		}
		filed = append(filed, ids.From[ids.ActivityKind](ids.UUID(task.Id)))
	}
	return filed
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
	seedOpenTasks(t, e, company.UUID, 28)
	for _, hidden := range seedOpenTasks(t, e, company.UUID, 4) {
		if _, err := e.Activities.SetAudience(e.Admin(), hidden, activities.SetAudienceInput{Audience: "participants"}); err != nil {
			t.Fatalf("hiding a task from the reader: %v", err)
		}
	}
	if some := servedCompanyPage(t, e, company).NextSteps; *some.Page.Total != 28 || some.Page.HasMore || len(some.Data) != 28 {
		t.Errorf("%d rows of %d, has_more %v; want all 28 readable tasks and no hidden one counted",
			len(some.Data), *some.Page.Total, some.Page.HasMore)
	}
	seedOpenTasks(t, e, company.UUID, 75)
	if many := servedCompanyPage(t, e, company).NextSteps; *many.Page.Total != 103 || !many.Page.HasMore || len(many.Data) != 100 {
		t.Errorf("%d rows of %d, has_more %v; want 100 of 103", len(many.Data), *many.Page.Total, many.Page.HasMore)
	}
}

// A model prompt is written from this read, so it keeps the short page.
func TestAComposedReadKeepsTheShortTaskPage(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Busy Account", &e.Rep1))
	seedOpenTasks(t, e, company.UUID, 28)

	page, err := company360Service(e).Assemble(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms), company)
	if err != nil {
		t.Fatalf("assembling the page: %v", err)
	}
	if len(page.NextSteps.Data) != 25 || !page.NextSteps.Page.HasMore {
		t.Errorf("%d rows, has_more %v; want 25 and more", len(page.NextSteps.Data), page.NextSteps.Page.HasMore)
	}
}
