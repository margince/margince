// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

// The missing-next-step rung: the card this page opens on when a live deal has
// nothing agreed with the contact who sits on it.
//
// It lives apart from the other rungs because its condition is shared. The deal
// card asks the same question of the same kernel predicate, and the two pages
// said opposite things about one deal until they did — so the cases that pin
// what counts as an agreed step belong together and under their own heading.

import (
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestASystemMintedTaskDoesNotCountAsTheNextStep(t *testing.T) {
	// A check-in reminder is the product nudging the reader, not a step anybody
	// agreed. Counting one silenced the rung on exactly the contact who most
	// needed it: a deal going quiet is what mints the reminder in the first
	// place, so the symptom was suppressing the finding.
	page := func(capturedBy string) *contactsapi.Contact360 {
		task := commonapi.Activity{
			Id: openapi_types.UUID(ids.NewV7()), Kind: commonapi.ActivityKindTask,
			OccurredAt: at(1), CapturedBy: &capturedBy,
		}
		return &contactsapi.Contact360{
			Commercial: &contactsapi.Contact360Commercial{
				Deal: &contactsapi.Contact360CommercialDeal{Title: "Expansion"},
				Role: new("champion"),
			},
			NextSteps: &struct {
				Data []commonapi.Activity `json:"data"`
				Page commonapi.PageInfo   `json:"page"`
			}{Data: []commonapi.Activity{task}},
		}
	}

	if got := momentCopyFor("en").deriveMoment(readerCtx(), now, page("system:time-scan")); got.Rule != commonapi.ContactMomentRuleMissingNextStep {
		t.Errorf("rule = %q: a system reminder was read as an agreed next step", got.Rule)
	}
	if got := momentCopyFor("en").deriveMoment(readerCtx(), now, page("human:"+ids.NewV7().String())); got.Rule == commonapi.ContactMomentRuleMissingNextStep {
		t.Error("a task a colleague filed was not counted as the next step")
	}
}

func TestTheNextStepRungNamesTheRecordedSeat(t *testing.T) {
	for _, tc := range []struct {
		name string
		role *string
		want string
	}{
		{"an influencer", new("influencer"), "The deal is open and no meeting with them is recorded. Their role is the recorded influencer."},
		{"an economic buyer", new("economic_buyer"), "The deal is open and no meeting with them is recorded. Their role is the recorded economic buyer."},
		// A stakeholder edge may carry no role at all, and a sentence naming
		// one anyway would invent the fact the rung exists to report.
		{"a seat with no role recorded", nil, "The deal is open and no meeting with them is recorded. Their role is a stakeholder."},
		{"a seat whose role is blank", new("  "), "The deal is open and no meeting with them is recorded. Their role is a stakeholder."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := &contactsapi.Contact360{
				Commercial: &contactsapi.Contact360Commercial{
					Deal: &contactsapi.Contact360CommercialDeal{Title: "Expansion"},
					Role: tc.role,
				},
			}
			got := momentCopyFor("en").deriveMoment(readerCtx(), now, page)
			if got.Rule != commonapi.ContactMomentRuleMissingNextStep {
				t.Fatalf("rule = %q, want missing_next_step", got.Rule)
			}
			if got.WhyNow != tc.want {
				t.Errorf("why now = %q, want %q", got.WhyNow, tc.want)
			}
			if strings.Contains(got.WhyNow, "decides it") {
				t.Error("the sentence still claims this seat decides the deal, which the role vocabulary does not say")
			}
		})
	}
}
