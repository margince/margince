// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

import (
	"testing"

	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
)

// The draft prompt gets the recipient's buying role only when it is built in.
// So the model cannot write "as our contact" from a typed value.
func TestTheDraftPromptCarriesOnlyABuiltInBuyingRole(t *testing.T) {
	for stored, want := range map[string]string{
		"contact": "", "Key contact": "", " Champion ": "champion", "economic_buyer": "economic_buyer",
	} {
		var in Input
		role := stored
		foldCommercial(&in, contactsapi.Contact360{Commercial: &contactsapi.Contact360Commercial{Role: &role}})
		if in.Recipient.BuyingRole != want {
			t.Errorf("%q: buying role = %q, want %q", stored, in.Recipient.BuyingRole, want)
		}
	}
}
