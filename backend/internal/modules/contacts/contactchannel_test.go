// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
)

func TestContactCreationRequiresAChannelOnEveryWireCaller(t *testing.T) {
	for name, convert := range map[string]func(contactsapi.CreateContactRequest) (CreateContactInput, error){
		"human or agent": ContactCreationInput, "declared importer": contactCreateInputFromImporter,
	} {
		t.Run(name, func(t *testing.T) {
			for _, test := range []struct {
				request  contactsapi.CreateContactRequest
				accepted bool
			}{
				{request: contactsapi.CreateContactRequest{FullName: "Buyer", Source: "manual"}},
				{request: contactsapi.CreateContactRequest{FullName: "Buyer", Source: "manual", LinkedinUrl: new(" ")}},
				{request: contactsapi.CreateContactRequest{FullName: "Buyer", Source: "manual", LinkedinUrl: new("https://www.linkedin.com/in/buyer")}, accepted: true},
				{request: contactsapi.CreateContactRequest{FullName: "Buyer", Source: "manual", Emails: &[]contactsapi.ContactEmailInput{{Email: "buyer@example.test"}}}, accepted: true},
				{request: contactsapi.CreateContactRequest{FullName: "Buyer", Source: "manual", Phones: &[]contactsapi.ContactPhoneInput{{Phone: "+491234567890"}}}, accepted: true},
			} {
				_, err := convert(test.request)
				if (err == nil) != test.accepted {
					t.Fatalf("%+v: %v, accepted=%v", test.request, err, test.accepted)
				}
			}
		})
	}
}

func TestAContactChannelPreservesItsStatedAcquisition(t *testing.T) {
	for _, convert := range []func(contactsapi.CreateContactRequest) (CreateContactInput, error){ContactCreationInput, contactCreateInputFromImporter} {
		in, err := convert(contactsapi.CreateContactRequest{
			FullName: "Buyer", Source: "manual", LinkedinUrl: new("https://www.linkedin.com/in/buyer"),
			AcquisitionSource: new(commonapi.ContactStatedSourceOther), AcquisitionNote: new(" A referral "),
		})
		if err != nil || in.Acquisition.StatedSource != "other" || in.Acquisition.Note != "A referral" {
			t.Fatalf("stated acquisition: %+v, %v", in.Acquisition, err)
		}
	}
}
