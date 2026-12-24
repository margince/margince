// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The custom-field half of the contract→store mapping: a `cf_*` key in a
// request body survives the generated types' AdditionalProperties
// catch-all into the store input on BOTH surfaces (the HTTP handlers and
// the SoR provider decode through these same functions), for contact and
// company alike. Which keys actually land is the store's decision
// (active catalog columns only, drop-on-mismatch) — the mapping must
// stay a faithful carrier, never a filter.

import (
	"encoding/json"
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
)

//craft:ignore naked-any the decode target is whichever generated contract request struct the case exercises — the same seam shape as datasource.StrictDecode
func decodeInto(t *testing.T, raw string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(raw), into); err != nil {
		t.Fatalf("decoding fixture: %v", err)
	}
}

func TestContactCreateInputCarriesCustomFieldKeys(t *testing.T) {
	var req contactsapi.CreateContactRequest
	decodeInto(t, `{"full_name":"Ada","source":"manual","linkedin_url":"https://www.linkedin.com/in/ada","cf_tier":"gold","cf_seats":12}`, &req)

	in, err := ContactCreationInput(req)
	if err != nil {
		t.Fatalf("contactCreateInput: %v", err)
	}
	if got := in.CustomFields["cf_tier"]; got != "gold" {
		t.Errorf(`CustomFields["cf_tier"] = %v, want "gold"`, got)
	}
	if got := in.CustomFields["cf_seats"]; got != float64(12) {
		t.Errorf(`CustomFields["cf_seats"] = %v (%T), want float64(12)`, got, got)
	}
}

func TestContactUpdateInputCarriesCustomFieldKeys(t *testing.T) {
	var req contactsapi.UpdateContactRequest
	decodeInto(t, `{"title":"CTO","cf_tier":"silver"}`, &req)

	in := contactUpdateInput(req, nil)
	if got := in.CustomFields["cf_tier"]; got != "silver" {
		t.Errorf(`CustomFields["cf_tier"] = %v, want "silver"`, got)
	}
}

func TestCompanyCreateInputCarriesCustomFieldKeys(t *testing.T) {
	var req companiesapi.CreateCompanyRequest
	decodeInto(t, `{"display_name":"Acme","source":"manual","cf_region":"emea"}`, &req)

	in, err := CompanyCreationInput(req)
	if err != nil {
		t.Fatalf("companyCreateInput: %v", err)
	}
	if got := in.CustomFields["cf_region"]; got != "emea" {
		t.Errorf(`CustomFields["cf_region"] = %v, want "emea"`, got)
	}
}

func TestCompanyUpdateInputCarriesCustomFieldKeys(t *testing.T) {
	var req companiesapi.UpdateCompanyRequest
	decodeInto(t, `{"industry":"robotics","cf_region":"apac"}`, &req)

	in := companyUpdateInput(req, nil)
	if got := in.CustomFields["cf_region"]; got != "apac" {
		t.Errorf(`CustomFields["cf_region"] = %v, want "apac"`, got)
	}
}

func TestLeadCreateInputCarriesCustomFieldKeys(t *testing.T) {
	var req leadsapi.CreateLeadRequest
	decodeInto(t, `{"source":"manual","cf_iscool":true,"cf_tier":"gold"}`, &req)

	in, err := LeadCreationInput(req)
	if err != nil {
		t.Fatalf("LeadCreationInput: %v", err)
	}
	if got := in.CustomFields["cf_iscool"]; got != true {
		t.Errorf(`CustomFields["cf_iscool"] = %v, want true`, got)
	}
	if got := in.CustomFields["cf_tier"]; got != "gold" {
		t.Errorf(`CustomFields["cf_tier"] = %v, want "gold"`, got)
	}
}

func TestLeadUpdateInputCarriesCustomFieldKeys(t *testing.T) {
	// The lead update decodes through LeadUpdateRequest (the null-vs-absent
	// wrapper), so the cf carry must survive that indirection too.
	var req LeadUpdateRequest
	decodeInto(t, `{"title":"VP Sales","cf_iscool":false}`, &req)

	in := leadUpdateInput(req, nil)
	if got := in.CustomFields["cf_iscool"]; got != false {
		t.Errorf(`CustomFields["cf_iscool"] = %v, want false`, got)
	}
}
