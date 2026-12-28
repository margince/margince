// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// A company page in a contact's LinkedIn answers 422 on the wire, under the
// field the request carries.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
)

const companyPageBody = `https://www.linkedin.com/company/acme`

func TestQuickCaptureWithACompanyPageIsRefusedOnProfileURL(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	h := Handlers{store: e.store}
	rec := httptest.NewRecorder()
	h.QuickCaptureContact(rec, httptest.NewRequestWithContext(e.as(), http.MethodPost, "/v1/contacts/quick-capture",
		strings.NewReader(`{"full_name":"Acme Page","profile_url":"`+companyPageBody+`"}`)), contactsapi.QuickCaptureContactParams{})
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `"profile_url"`) ||
		!strings.Contains(body, "linkedin_url_not_profile") || strings.Contains(body, `"linkedin_url"`) {
		t.Fatalf("got %d %s, want 422 naming profile_url with linkedin_url_not_profile", rec.Code, body)
	}
}

func TestPatchingAContactToACompanyPageIsRefused(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	id := e.plainContact(ctx, t, "Sam Example", "sam@example.com")
	h := Handlers{store: e.store}
	rec := httptest.NewRecorder()
	h.UpdateContact(rec, httptest.NewRequestWithContext(ctx, http.MethodPatch, "/v1/contacts/"+id.String(),
		strings.NewReader(`{"social":{"linkedin":"`+companyPageBody+`"}}`)),
		commonapi.Id(id), contactsapi.UpdateContactParams{})
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "linkedin_url_not_profile") ||
		!strings.Contains(body, `"linkedin_url"`) {
		t.Fatalf("got %d %s, want 422 linkedin_url_not_profile on linkedin_url", rec.Code, body)
	}
	var stored int
	if err := e.store.db.Pool().QueryRow(ctx, `SELECT count(*) FROM contact_social WHERE contact_id = $1`, id).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("a refused patch left %d social rows (err %v)", stored, err)
	}
}

func TestACompanyCreatedOverTheWireKeepsItsLinkedInPage(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	h := Handlers{store: e.store}
	create := func(linkedin string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.CreateCompany(rec, httptest.NewRequestWithContext(e.as(), http.MethodPost, "/v1/companies",
			strings.NewReader(`{"display_name":"Wire Co","source":"manual","linkedin_url":"`+linkedin+`"}`)),
			companiesapi.CreateCompanyParams{})
		return rec
	}
	rec := create("https://linkedin.com/company/wire-co/")
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"linkedin_url":"https://linkedin.com/company/wire-co"`) {
		t.Fatalf("create with a company page answered %d %s, want 201 with the page stored normalised", rec.Code, rec.Body.String())
	}
	if rec := create("https://www.linkedin.com/in/someone"); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create with a profile link answered %d %s, want 422 as on update", rec.Code, rec.Body.String())
	}
}
