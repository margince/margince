// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The writes beside an archive answer an archived record the way its edit
// does: 409 record_archived. A second end of something already ended writes
// nothing and answers as the first did. TestEveryArchivedRecordAnswersTheSameWay
// finds the archive operations by name, so it does not reach these.

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

func archived(t *testing.T, e *apptest.AppEnv, path string) {
	t.Helper()
	if status := e.Call(t, "DELETE", path, nil, nil, nil); status < 200 || status > 299 {
		t.Fatalf("archiving %s → %d, want 2xx", path, status)
	}
}

func assertArchivedAnswer(t *testing.T, e *apptest.AppEnv, what, method, path string, body AnyMap, headers map[string]string) {
	t.Helper()
	// A nil map would go out as a JSON null body.
	var payload any
	if body != nil {
		payload = body
	}
	var problem problemBody
	if status := e.Call(t, method, path, payload, headers, &problem); status != http.StatusConflict || problem.Code != "record_archived" {
		t.Errorf("%s → %d %q, want 409 record_archived", what, status, problem.Code)
	}
}

func TestTakingAnArchivedTaskIsRefusedAsArchived(t *testing.T) {
	e := archivingApp(t)
	task := made(t, e, "/v1/activities", AnyMap{"kind": "task", "subject": "Archived task"})
	archived(t, e, "/v1/activities/"+task.ID)
	var row madeRecord
	mustCall(t, e, "GET", "/v1/activities/"+task.ID, nil, http.StatusOK, &row)

	assertArchivedAnswer(t, e, "taking an archived task", "POST", "/v1/activities/"+task.ID+"/take", nil,
		map[string]string{"If-Match": strconv.FormatInt(row.Version, 10)})
}

func TestAMergeWithAnArchivedEndIsRefusedAsArchived(t *testing.T) {
	e := archivingApp(t)
	for _, kind := range []struct {
		path string
		make func(*testing.T, *apptest.AppEnv) madeRecord
	}{
		{"/v1/deals", madeDeal},
		{"/v1/contacts", madeContact},
		{"/v1/companies", madeCompany},
	} {
		t.Run(kind.path, func(t *testing.T) {
			live, gone := kind.make(t, e), kind.make(t, e)
			archived(t, e, kind.path+"/"+gone.ID)
			before := tracesOf(t, e, live.ID)

			assertArchivedAnswer(t, e, "merging an archived source", "POST", kind.path+"/"+gone.ID+"/merge", AnyMap{"target_id": live.ID}, nil)
			assertArchivedAnswer(t, e, "merging into an archived target", "POST", kind.path+"/"+live.ID+"/merge", AnyMap{"target_id": gone.ID}, nil)
			if after := tracesOf(t, e, live.ID); after != before {
				t.Errorf("a refused merge wrote audit or event rows: %d → %d", before, after)
			}
		})
	}
}

func TestEndingAPartnerProgramTwiceWritesOnce(t *testing.T) {
	e := archivingApp(t)
	company := madeCompany(t, e)
	path := "/v1/companies/" + company.ID + "/partner"
	var partner madeRecord
	mustCall(t, e, "PUT", path, AnyMap{"partner_role": "consulting"}, http.StatusOK, &partner)
	first := map[string]string{"If-Match": strconv.FormatInt(partner.Version, 10)}

	if status := e.Call(t, "DELETE", path, nil, first, nil); status != http.StatusNoContent {
		t.Fatalf("ending the program → %d, want 204", status)
	}
	before := tracesOf(t, e, company.ID)
	if status := e.Call(t, "DELETE", path, nil, first, nil); status != http.StatusNoContent {
		t.Fatalf("ending the ended program with the first If-Match → %d, want 204 as the first", status)
	}
	if after := tracesOf(t, e, company.ID); after != before {
		t.Errorf("the second end wrote audit or event rows: %d → %d", before, after)
	}

	never := madeCompany(t, e)
	if status := e.Call(t, "DELETE", "/v1/companies/"+never.ID+"/partner", nil, nil, nil); status != http.StatusNotFound {
		t.Errorf("ending a program a company never had → %d, want 404", status)
	}
}

func TestEndingThePartnerProgramOfAnArchivedCompanyIsRefusedAsArchived(t *testing.T) {
	e := archivingApp(t)
	company := madeCompany(t, e)
	path := "/v1/companies/" + company.ID + "/partner"
	mustCall(t, e, "PUT", path, AnyMap{"partner_role": "consulting"}, http.StatusOK, nil)
	archived(t, e, "/v1/companies/"+company.ID)

	assertArchivedAnswer(t, e, "ending the program of an archived company", "DELETE", path, nil, nil)
}
