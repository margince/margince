// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"reflect"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/migration"
)

func TestAnAddressCountryCellIsHeldToTheStoresRule(t *testing.T) {
	for _, object := range []string{migration.ObjectContact, migration.ObjectCompany} {
		for _, bad := range []string{"Vietnam", "zz", "DEU", "12"} {
			fields := map[string]string{fieldDisplayName: "Acme", fieldFullName: "Ada", fieldAddressCountry: bad}
			_, problem := firstOf(checkRow(object, fields, importCatalog{}))
			if problem == nil || problem.Target != fieldAddressCountry || problem.Value != bad || !strings.Contains(problem.Message, "ISO 3166-1") {
				t.Errorf("%s country %q → %+v, want a problem on the country cell naming the rule", object, bad, problem)
			}
		}
		for _, ok := range []string{"DE", "de", "", "  "} {
			fields := map[string]string{fieldDisplayName: "Acme", fieldFullName: "Ada", fieldAddressCountry: ok}
			if _, problem := firstOf(checkRow(object, fields, importCatalog{})); problem != nil {
				t.Errorf("%s country %q refused: %+v", object, ok, problem)
			}
		}
	}
}

func TestACheckedPhoneComparesUnchangedAgainstTheStoredPrimary(t *testing.T) {
	stored := []byte(`{"phones":[{"phone":"+84281234","phone_type":"mobile","is_primary":true},` +
		`{"phone":"+49301234567","phone_type":"work","is_primary":true}],` +
		`"social":{"linkedin":"https://www.linkedin.com/in/ada"}}`)
	fields := map[string]string{fieldPhone: "+49 30 1234567", fieldLinkedIn: "http://www.linkedin.com/in/ada/?trk=x"}
	typed, problem := firstOf(checkRow(migration.ObjectContact, fields, importCatalog{}))
	if problem != nil {
		t.Fatal(problem)
	}
	changed, err := changedFields(stored, fields, typed)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 0 {
		t.Fatalf("changed = %v, want none: the stored primary work number and profile are these", changed)
	}
}

func TestAFilePhoneBecomesTheContactsOnePrimaryAndKeepsTheOthers(t *testing.T) {
	stored := []byte(`{"phones":[{"phone":"+49301234567","phone_type":"work","is_primary":true},` +
		`{"phone":"+842812345678","phone_type":"mobile","is_primary":true}]}`)
	merged, given, err := phonesMergedOnto(stored, contactPhonesFrom(map[string]string{fieldPhone: "+49307654321"}, nil))
	if err != nil || !given {
		t.Fatalf("given %v err %v", given, err)
	}
	want := []contacts.ContactPhoneInput{
		{Phone: "+49307654321", PhoneType: contactPhoneTypeWork, IsPrimary: true, Position: 1},
		{Phone: "+49301234567", PhoneType: contactPhoneTypeWork, IsPrimary: false, Position: 2},
		{Phone: "+842812345678", PhoneType: "mobile", IsPrimary: false, Position: 3},
	}
	if !reflect.DeepEqual(merged, want) {
		t.Fatalf("merged = %+v\nwant %+v", merged, want)
	}
	if _, given, _ := phonesMergedOnto(stored, nil); given {
		t.Fatal("a file with no phone column rewrote the stored numbers")
	}
}

// An update row that names only a city carries the stored country forward,
// whatever it is. The store then sees it unchanged and does not hold a row
// written before the rule to it.
func TestACsvUpdateCarriesAStoredLegacyCountryForward(t *testing.T) {
	city := "Berlin"
	merged, changed, err := addressMergedOnto([]byte(`{"address":{"city":"Bonn","country":"Germany"}}`), &commonapi.Address{City: &city}, map[string]string{"address.city": city})
	if err != nil || !changed || merged.Country == nil || *merged.Country != "Germany" || *merged.City != "Berlin" {
		t.Fatalf("merged = %+v (changed %v, err %v), want Berlin with the stored country kept", merged, changed, err)
	}
}

// An address is the name a row with no name falls back to, so a re-import that
// states the parts names the contact. A typed name stays with the store's rule.
func TestAReimportNamesAContactStillNamedByItsAddress(t *testing.T) {
	fields := map[string]string{"first_name": "Jane", "last_name": "Doe"}
	stored := func(fullName string) []byte {
		return []byte(`{"full_name":"` + fullName + `",` +
			`"emails":[{"email":"jane@acme.test","email_type":"work","is_primary":true}]}`)
	}
	changed, err := changedFields(stored("jane@acme.test"), fields, nil)
	if err != nil {
		t.Fatal(err)
	}
	if changed[fieldFullName] != "Jane Doe" {
		t.Fatalf("changed = %v, want the full name the parts spell", changed)
	}
	changed, err = changedFields(stored("Dr. Jane"), fields, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, sent := changed[fieldFullName]; sent {
		t.Fatalf("changed = %v, want a typed name left to the store", changed)
	}
}
