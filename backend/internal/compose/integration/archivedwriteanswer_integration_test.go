// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The writes beside an archive answer an archived record the way its edit
// does: 409 record_archived. TestEveryArchivedRecordAnswersTheSameWay covers
// the archive operations themselves; these are the other writes on the record.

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
			before := tracesOf(t, e, live.ID) + tracesOf(t, e, gone.ID)

			assertArchivedAnswer(t, e, "merging an archived source", "POST", kind.path+"/"+gone.ID+"/merge", AnyMap{"target_id": live.ID}, nil)
			assertArchivedAnswer(t, e, "merging into an archived target", "POST", kind.path+"/"+live.ID+"/merge", AnyMap{"target_id": gone.ID}, nil)
			if after := tracesOf(t, e, live.ID) + tracesOf(t, e, gone.ID); after != before {
				t.Errorf("a refused merge wrote audit or event rows: %d → %d", before, after)
			}
		})
	}
}

func TestEndingAProgramACompanyNeverHadIsNotFound(t *testing.T) {
	e := archivingApp(t)
	never := madeCompany(t, e)
	if status := e.Call(t, "DELETE", "/v1/companies/"+never.ID+"/partner", nil, nil, nil); status != http.StatusNotFound {
		t.Errorf("ending a program a company never had → %d, want 404", status)
	}
}
