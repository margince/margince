// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/companytypes"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// Every filter this module declares narrows something.
//
// A binding that parses its operand and writes nowhere is the one defect this
// table's shape cannot rule out by construction, and it is invisible at the
// call site: the list runs, rows come back, and they are the rows of a WIDER
// question than the caller asked. The check is per-filter and derived from the
// table itself, so a filter added tomorrow is covered without anyone
// remembering to cover it.
func TestEveryDeclaredContactsFilterNarrowsSomething(t *testing.T) {
	owner := ids.NewV7().String()
	assertEveryFilterNarrows(t, "contact", contactListFilters, withListControls(map[string]string{
		"salutation": "mr", "owner_id": owner, "tag_id": ids.NewV7().String(), "tag_mode": "all", "company_id": ids.NewV7().String(),
		"related_to": ids.NewV7().String(), "relationship_mark": "vendor_marketing", "shared_with_me": "true", "with_employees": "true",
	}))
	assertEveryFilterNarrows(t, "company", companyListFilters, withListControls(map[string]string{
		"domain": "kaercher-technik.example", "status": "customer", "owner_id": owner,
		"relationship_type": "partner", "extension_relationship_type": "ext:acme:reseller",
		"tag_id": ids.NewV7().String(), "tag_mode": "none",
		"industry": "payments", "size_band": "51-200", "include_anchor": "true",
		"source_system": "acme-erp", "source_id": "C-1",
		"partner_kind": "referral", "partner_stage": "contract_signed", "partner_stage_meaning": "active",
		"dormancy": "dormant",
	}))
	assertEveryFilterNarrows(t, "partner", partnerListFilters, map[string]string{
		"partner_kind": "referral", "partner_role": "hosting", "relationship_stage": "ready",
		"stage_meaning": "signed", "cert_status": "certified", "sort": "-created_at",
	})
	assertEveryFilterNarrows(t, "lead", leadListFilters, withListControls(map[string]string{
		"salutation": "mr", "min_score": "70", "owner_id": owner, "status": "working",
		"tag_id": ids.NewV7().String(), "tag_mode": "all", "from_contact_id": ids.NewV7().String(),
		"source": "webinar", "origin": "referral", "lead_flow": "inbound", "sla_state": "breached",
		"industry": "logistics_transport", "country": "de", "size_band": "51-200",
		"partner_company_id": ids.NewV7().String(), "partner_accepted": "false", "colleague_test": "false", "company_id": ids.NewV7().String(),
	}))
}

// Each entity type is offered ITS OWN vocabulary.
//
// The mapping is the part that can be wrong without anything else noticing: a
// switch arm pointing at a sibling's table hands out a vocabulary the store
// then refuses, and comparing what ListFilters returns against the same table
// it returns would never see it. So the expectations are written out — a
// contact is listed by owner and by tag, a lead by owner, status, a score
// floor, tag and the contact it was worked from.
func TestEachEntityIsOfferedItsOwnVocabulary(t *testing.T) {
	p := &Provider{}
	for _, tc := range []struct {
		entity datasource.EntityType
		want   []string
	}{
		{datasource.EntityContact, []string{
			"ai_written", "captured_by_kind", "company_id", "include_archived", "list_id", "owner_id",
			"owner_team_id", "related_to", "relationship_mark", "salutation", "shared_with_me", "sort", "tag_id", "tag_mode", "unassigned", "with_employees",
		}},
		{datasource.EntityCompany, []string{
			"ai_written", "captured_by_kind", "domain", "dormancy", "extension_relationship_type", "include_anchor", "include_archived", "industry", "list_id",
			"owner_id", "owner_team_id", "partner_kind", "partner_stage", "partner_stage_meaning", "relationship_type",
			"size_band", "sort", "source_id", "source_system", "status", "tag_id", "tag_mode", "unassigned",
		}},
		{datasource.EntityPartner, []string{
			"cert_status", "partner_kind", "partner_role", "relationship_stage", "sort", "stage_meaning",
		}},
		{datasource.EntityLead, []string{
			"ai_written", "captured_by_kind", "colleague_test", "company_id", "country", "from_contact_id", "include_archived", "industry", "lead_flow", "list_id",
			"min_score", "origin", "owner_id", "owner_team_id", "partner_accepted", "partner_company_id", "salutation", "size_band",
			"sla_state", "sort", "source", "status", "tag_id", "tag_mode", "unassigned",
		}},
	} {
		if tc.entity != datasource.EntityPartner {
			tc.want = append(tc.want, datasource.CustomFieldPrefix)
		}
		if got := p.ListFilters(tc.entity); !slices.Equal(got, tc.want) {
			t.Errorf("%s is offered %v, want %v", tc.entity, got, tc.want)
		}
	}
}

// An entity type this module does not enumerate offers no filters rather than
// pretending to one type's vocabulary.
func TestAnEntityThisModuleDoesNotListOffersNoFilters(t *testing.T) {
	if got := (&Provider{}).ListFilters(datasource.EntityDeal); len(got) != 0 {
		t.Errorf("deal is not this module's to list, yet it offers %v", got)
	}
}

// withListControls adds an operand for each list control every record list
// shares, so a case names only its own type's filters.
func withListControls(operands map[string]string) map[string]string {
	operands["owner_team_id"] = ids.NewV7().String()
	operands["unassigned"] = "true"
	operands["include_archived"] = "true"
	operands["sort"] = "-created_at"
	operands["captured_by_kind"] = "agent"
	operands["ai_written"] = "true"
	operands["list_id"] = ids.NewV7().String()
	return operands
}

// assertEveryFilterNarrows applies each of a set's filters on its own and
// requires the input to have moved off its zero value.
func assertEveryFilterNarrows[I any](t *testing.T, entity string, set storekit.FilterSet[I], operands map[string]string) {
	t.Helper()
	for _, name := range set.Names() {
		operand, ok := operands[name]
		if !ok {
			t.Fatalf("%s declares the %q filter and this test has no operand for it, "+
				"so nothing here proves it narrows anything", entity, name)
		}
		var in, untouched I
		if err := set.Apply(&in, map[string]string{name: operand}); err != nil {
			t.Fatalf("%s: applying %s=%s: %v", entity, name, operand, err)
		}
		if reflect.DeepEqual(in, untouched) {
			t.Errorf("%s: the %q filter applied cleanly and narrowed nothing — "+
				"the list runs wider than the caller asked", entity, name)
		}
	}
}

// `status` and `status_any` together ask for the union of the stages they name,
// and a wrong value is reported under the parameter that sent it.
func TestTheStageFiltersAskForTheUnionOfWhatTheyName(t *testing.T) {
	for _, tc := range []struct {
		name        string
		one, others []string
		want        []string
	}{
		{"neither filters nothing", nil, nil, nil},
		{"status alone", []string{"prospect"}, nil, []string{"prospect"}},
		{"status_any alone", nil, []string{"live", "customer"}, []string{"live", "customer"}},
		{"both are one union", []string{"prospect"}, []string{"live"}, []string{"prospect", "live"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var args []any
			where, err := appendCompanyEnumClauses(nil, ListCompaniesInput{Status: tc.one, StatusAny: tc.others}, companytypes.Registry{},
				func(v any) int { args = append(args, v); return len(args) })
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == nil {
				if len(where) != 0 {
					t.Fatalf("where = %v, want none", where)
				}
				return
			}
			if got, ok := args[0].([]string); len(where) != 1 || !ok || !slices.Equal(got, tc.want) {
				t.Errorf("where = %v with %v, want one clause over %v", where, args, tc.want)
			}
		})
	}
	for param, in := range map[string]ListCompaniesInput{
		"status":     {Status: []string{"nearly"}},
		"status_any": {Status: []string{"live"}, StatusAny: []string{"nearly"}},
	} {
		_, err := appendCompanyEnumClauses(nil, in, companytypes.Registry{}, func(any) int { return 1 })
		var refused *httperr.DetailedError
		if !errors.As(err, &refused) || len(refused.Fields) != 1 || refused.Fields[0].Field != param {
			t.Errorf("a wrong stage in %s = %v, want a 422 naming %s", param, err, param)
		}
	}
	// Repeated because a map-ordered check would name either parameter at random.
	both := ListCompaniesInput{Status: []string{"nearly"}, StatusAny: []string{"almost"}}
	for range 64 {
		_, err := appendCompanyEnumClauses(nil, both, companytypes.Registry{}, func(any) int { return 1 })
		var refused *httperr.DetailedError
		if !errors.As(err, &refused) || len(refused.Fields) != 1 || refused.Fields[0].Field != "status" {
			t.Fatalf("wrong stages in both parameters = %v, want a 422 naming status every time", err)
		}
	}
}
