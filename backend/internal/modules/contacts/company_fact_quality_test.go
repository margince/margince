// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
)

// The rules exist because the extractor can pick the right FIELD and still
// carry the wrong KIND of value, and both halves matter: a rule that misses
// the real miscategorisation is useless, and one that fires on a good fact
// teaches the reader to ignore the flag.
func TestFactSuspectReasonNamesTheContradictionAndStaysQuietOtherwise(t *testing.T) {
	cases := []struct {
		name  string
		field companiesapi.CompanyFactField
		value string
		want  string
	}{
		// The one seen in the wild: a contact page offers both fields, so its
		// phone number can land as the company's location.
		{"a phone number filed as a location", companiesapi.CompanyFactFieldLocation, "+49 30 1234567", "phone_shaped_location"},
		{"a real street address", companiesapi.CompanyFactFieldLocation, "Ritterstraße 12, 10969 Berlin", ""},
		{"a bare country", companiesapi.CompanyFactFieldLocation, "Germany", ""},
		// A house number and a postcode together must not reach the digit
		// threshold, or every German address would be flagged.
		{"an address that is mostly digits", companiesapi.CompanyFactFieldLocation, "Hauptstr. 5, 80331", ""},

		{"a phone that is prose", companiesapi.CompanyFactFieldPhone, "call us anytime", "not_a_phone"},
		{"a phone in national format", companiesapi.CompanyFactFieldPhone, "030 / 1234-567", ""},

		{"a founding year that is a register number", companiesapi.CompanyFactFieldFoundedYear, "HRB 123456", "not_a_year"},
		{"a plausible founding year", companiesapi.CompanyFactFieldFoundedYear, "1998", ""},
		{"a year outside any company's life", companiesapi.CompanyFactFieldFoundedYear, "3025", "not_a_year"},

		{"an email with no at sign", companiesapi.CompanyFactFieldContactEmail, "info at scale.example", "not_an_email"},
		{"an ordinary address", companiesapi.CompanyFactFieldContactEmail, "info@scale.example", ""},
		// Punctuation alone satisfies "has an @ and has a dot" and is still
		// not an address by any reading.
		{"punctuation that is not an address", companiesapi.CompanyFactFieldContactEmail, "@.", "not_an_email"},
		{"an address with no local part", companiesapi.CompanyFactFieldContactEmail, "@scale.example", "not_an_email"},
		{"an address with no dot in the domain", companiesapi.CompanyFactFieldContactEmail, "info@localhost", "not_an_email"},
		{"an address with two at signs", companiesapi.CompanyFactFieldContactEmail, "a@b@scale.example", "not_an_email"},
		{"a plus-tagged address", companiesapi.CompanyFactFieldContactEmail, "sales+eu@scale.example", ""},

		// A register number IS digits, so digits alone cannot separate it from
		// a headcount — what does is what the value leads with.
		{"a register number filed as a headcount", companiesapi.CompanyFactFieldEmployeeRange, "HRB 123456 B, Amtsgericht Berlin", "not_a_size"},
		// Short enough to pass a length rule, and still a register number.
		{"a short register number", companiesapi.CompanyFactFieldEmployeeRange, "HRB 123456", "not_a_size"},
		{"a band", companiesapi.CompanyFactFieldEmployeeRange, "11-50", ""},
		{"an open-ended count", companiesapi.CompanyFactFieldEmployeeRange, "500+", ""},
		{"a qualified count", companiesapi.CompanyFactFieldEmployeeRange, "ca. 40", ""},
		// Long enough to fail a length rule, and still an honest headcount.
		{"a spelled-out count phrase", companiesapi.CompanyFactFieldEmployeeRange, "ca. 5.000 Mitarbeiter weltweit", ""},
		{"a headcount with no digits at all", companiesapi.CompanyFactFieldEmployeeRange, "several dozen", "not_a_size"},

		// Fields with no rule stay silent rather than guessing.
		{"a service, which has no shape to check", companiesapi.CompanyFactFieldService, "Managed hosting", ""},
		// Phone punctuation with no digits behind it is not a phone number,
		// and must not drag a location into the flag.
		{"punctuation that is not a number", companiesapi.CompanyFactFieldLocation, "(.....)", ""},
		{"a short internal extension is not enough", companiesapi.CompanyFactFieldLocation, "12-345", ""},
		{"an empty value is nothing to judge", companiesapi.CompanyFactFieldPhone, "   ", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := factSuspectReason(tc.field, tc.value); got != tc.want {
				t.Errorf("factSuspectReason(%s, %q) = %q, want %q", tc.field, tc.value, got, tc.want)
			}
		})
	}
}
