// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAStatedSourceIsCheckedBeforeTheContactIsWritten(t *testing.T) {
	text := func(s string) *string { return &s }
	source := func(s crmcontracts.ContactStatedSource) *crmcontracts.ContactStatedSource { return &s }
	cases := []struct {
		name    string
		source  *crmcontracts.ContactStatedSource
		note    *string
		want    Acquisition
		refused bool
	}{
		{name: "nothing stated", want: Acquisition{}},
		{name: "a card", source: source(crmcontracts.ContactStatedSourceBusinessCard), want: Acquisition{StatedSource: "business_card"}},
		{name: "other with words", source: source(crmcontracts.ContactStatedSourceOther), note: text(" A podcast "), want: Acquisition{StatedSource: "other", Note: "A podcast"}},
		{name: "other alone", source: source(crmcontracts.ContactStatedSourceOther), refused: true},
		{name: "a word outside the list", source: source("cold_list"), refused: true},
	}
	for _, tc := range cases {
		got, err := statedAcquisition(tc.source, tc.note)
		if tc.refused != (err != nil) || (!tc.refused && got != tc.want) {
			t.Errorf("%s: got %+v, %v", tc.name, got, err)
		}
	}
}

func TestAStatedSourceSetsTheKindNobodyElseSet(t *testing.T) {
	imported := "mirror:hubspot"
	cases := []struct {
		name string
		in   CreateContactInput
		want string
	}{
		{name: "met face to face", in: CreateContactInput{Acquisition: Acquisition{StatedSource: "met_in_person"}}, want: AcquiredInPersonPermission},
		{name: "a card", in: CreateContactInput{Acquisition: Acquisition{StatedSource: "business_card"}}, want: AcquiredInPersonPermission},
		{name: "a referral", in: CreateContactInput{Acquisition: Acquisition{StatedSource: "referral"}}, want: AcquiredReferral},
		{name: "a website", in: CreateContactInput{Acquisition: Acquisition{StatedSource: "website"}}, want: AcquiredPublicOrBusinessSource},
		{name: "other", in: CreateContactInput{Acquisition: Acquisition{StatedSource: "other", Note: "A podcast"}}, want: AcquiredUnknownLegacy},
		{name: "nothing stated", want: AcquiredUnknownLegacy},
		{name: "a declared kind", in: CreateContactInput{Acquisition: Acquisition{Kind: AcquiredEventOrForm, StatedSource: "referral"}}, want: AcquiredEventOrForm},
		{name: "a carried-over contact", in: CreateContactInput{SourceSystem: &imported, Acquisition: Acquisition{StatedSource: "referral"}}, want: AcquiredCRMMigration},
	}
	rep := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, UserID: ids.NewV7()})
	for _, tc := range cases {
		if got := normalizedAcquisition(acquisitionForCreate(rep, tc.in)).Kind; got != tc.want {
			t.Errorf("%s: kind %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Only a person can say they met someone, so an agent's stated source leaves the
// kind unknown and the source review opens.
func TestAnAgentsStatedSourceLeavesTheKindToTheReview(t *testing.T) {
	agent := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalAgent, PassportID: ids.NewV7(), OnBehalfOf: ids.NewV7(),
	})
	for _, stated := range []string{"met_in_person", "business_card", "referral", "website"} {
		in := CreateContactInput{Acquisition: Acquisition{StatedSource: stated}}
		got := normalizedAcquisition(acquisitionForCreate(agent, in))
		if got.Kind != AcquiredUnknownLegacy || got.StatedSource != stated {
			t.Errorf("%s from an agent: %+v, want unknown_legacy with the stated source kept", stated, got)
		}
	}
}
