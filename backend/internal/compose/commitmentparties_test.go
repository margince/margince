// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/commitmentparty"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestCommitmentReferencesKeepSameNamedParticipantsDistinct(t *testing.T) {
	seat, contact := openapi_types.UUID(ids.NewV7()), openapi_types.UUID(ids.NewV7())
	name := "Alex"
	parties := verifiedCommitmentParties(activities.MessageParties{
		From: []commonapi.EmailParty{{UserId: &seat, DisplayName: &name}},
		To:   []commonapi.EmailParty{{ContactId: &contact, DisplayName: &name}},
	})
	for _, ref := range []string{"seat:" + seat.String(), "contact:" + contact.String()} {
		got, ok := commitmentparty.Referenced(ref, parties)
		if !ok || got.Ref != ref {
			t.Fatalf("reference %q resolved to %+v, %v", ref, got, ok)
		}
	}
	for _, ref := range []string{"", "Alex", "seat:" + ids.NewV7().String()} {
		if _, ok := commitmentparty.Referenced(ref, parties); ok {
			t.Fatalf("unverified reference %q resolved", ref)
		}
	}
}

func TestCounterpartyIgnoresCopiesAndFoldsAddressAliases(t *testing.T) {
	customer, copied := ids.NewV7(), ids.NewV7()
	parties := []commitmentParty{
		{Role: "to", Contact: &customer, Address: "first@example.test"},
		{Role: "to", Contact: &customer, Address: "alias@example.test"},
		{Role: "cc", Contact: &copied},
	}
	got, ok := soleCommitmentCounterparty(parties)
	if !ok || got != customer {
		t.Fatalf("counterparty = %v, %v", got, ok)
	}
	parties = append(parties, commitmentParty{Role: "to", Contact: &copied})
	if _, ok := soleCommitmentCounterparty(parties); ok {
		t.Fatal("multiple direct contacts resolved to one")
	}
}

func TestParticipantPromptDoesNotAddUnquotedAddresses(t *testing.T) {
	parties := []commitmentParty{
		{Ref: "seat:one", Role: "attendee", Name: "Mira Chen", Address: "mira@example.test"},
		{Ref: "contact:two", Role: "attendee", Name: "Mira Chen", Address: "buyer@example.test"},
	}
	prompt := commitmentPartyPrompt(parties, "Mira Chen: I will send pricing.", commitmentparty.Refs(parties))
	if strings.Contains(prompt, "@") || !strings.Contains(prompt, "Mira Chen") {
		t.Fatalf("unquoted address exported or name omitted: %s", prompt)
	}
	prompt = commitmentPartyPrompt(parties, "MIRA@example.test: I will send pricing.", commitmentparty.Refs(parties))
	if !strings.Contains(prompt, "mira@example.test") || strings.Contains(prompt, "buyer@example.test") {
		t.Fatalf("quoted identity was not minimized: %s", prompt)
	}
}

// The model cites a participant by the short ref the prompt lists. A reply
// reads it back to the participant's record key, which never reaches the prompt.
func TestAParticipantIsListedAndReadBackByItsShortRef(t *testing.T) {
	t.Parallel()
	seat, contact := ids.MustParse("0198f3a1-7c42-7e0b-9d51-2a6f4b8c1e07"), ids.MustParse("0198f3a1-7c42-7e0b-9d51-2a6f4b8c1e08")
	parties := []commitmentParty{
		{Ref: "seat:" + seat.String(), Role: "from", Name: "Mira Chen", Seat: &seat},
		{Role: "to", Name: "Unverified Sender"},
		{Ref: "contact:" + contact.String(), Role: "to", Name: "Pat Buyer", Contact: &contact},
	}
	refs := commitmentparty.Refs(parties)
	prompt := commitmentPartyPrompt(parties, "", refs)
	if strings.Contains(prompt, "seat:") || strings.Contains(prompt, "contact:") {
		t.Fatalf("a record key reached the participant list:\n%s", prompt)
	}
	if !strings.Contains(prompt, `"p1" "colleague" "from"`) || !strings.Contains(prompt, `"p2" "contact" "to" "Pat Buyer"`) {
		t.Fatalf("participants are not listed as p1 and p2:\n%s", prompt)
	}
	// The kind is the only sign of who may receive a promise.
	if !strings.Contains(prompt, `"" "" "to" "Unverified Sender"`) {
		t.Errorf("an unverified sender was listed with a ref or a kind:\n%s", prompt)
	}
}

func TestAQuotedAddressCannotBePartOfAnotherAddress(t *testing.T) {
	for _, source := range []string{"amira@example.test", "mira@example.testing", "mira@example.test.evil", "mira@example.test@other.test"} {
		if quotedCommitmentAddress(source, "mira@example.test") {
			t.Errorf("another address was treated as the participant: %s", source)
		}
	}
	if !quotedCommitmentAddress("<MIRA@example.test>: send pricing", "mira@example.test") {
		t.Fatal("the exact quoted address was lost")
	}
}

func TestSameNamedPromisersRequireDistinctQuotedAddresses(t *testing.T) {
	seat, contact := openapi_types.UUID(ids.NewV7()), openapi_types.UUID(ids.NewV7())
	name, alternate := "Alex Lee", " alex lee "
	for _, linked := range []bool{false, true} {
		other := commonapi.EmailParty{DisplayName: &alternate, Address: "external@example.test"}
		if linked {
			other.ContactId = &contact
		}
		parties := verifiedCommitmentParties(activities.MessageParties{Attendees: []commonapi.EmailParty{
			{UserId: &seat, DisplayName: &name, Address: "seat@example.test"}, other,
		}})
		if len(parties) != 2 {
			t.Fatal("an unlinked namesake disappeared from the evidence")
		}
		for _, party := range parties {
			if party.Ref == "" {
				continue
			}
			c := Commitment{Quote: "Alex Lee agreed to send pricing."}
			_, key := attributeCommitment(&c, party.Ref, parties)
			if c.Seat != nil || c.Theirs != nil || key == party.Ref {
				t.Fatalf("an ambiguous name selected a participant: %+v", c)
			}
			c = Commitment{Quote: party.Address + " agreed to send pricing."}
			_, key = attributeCommitment(&c, party.Ref, parties)
			if key != party.Ref {
				t.Fatal("a distinguishing quoted address was discarded")
			}
		}
	}
}

func TestAddressAliasesDoNotInventDistinctPromisers(t *testing.T) {
	contact := ids.NewV7()
	first := commitmentParty{Ref: "contact:" + contact.String(), Name: "Alex Lee", Contact: &contact, Address: "alex@example.test"}
	alias := first
	alias.Address = "alias@example.test"
	if ambiguousCommitmentPromiser(first, []commitmentParty{first, alias}, "Alex Lee will send pricing") {
		t.Fatal("one contact's addresses were treated as distinct promisers")
	}
}
