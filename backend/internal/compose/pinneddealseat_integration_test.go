// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A draft started from a deal names that deal, and the contact's commercial
// band is read pinned to it: the named deal where the contact holds a seat,
// and no deal where they hold none.

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheCommercialBandReadsThePinnedDealOnlyWhereTheContactSits(t *testing.T) {
	e := integration.Setup(t)
	pipeline, stage, _ := integration.DealFixture(t, e)
	newDeal := func(name string) ids.DealID {
		t.Helper()
		deal, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
			Name: name, PipelineID: pipeline, StageID: stage, Source: "manual",
		})
		if err != nil {
			t.Fatalf("creating %s: %v", name, err)
		}
		return ids.From[ids.DealKind](ids.UUID(deal.Id))
	}
	leading, later, unseated := newDeal("Leading"), newDeal("Later"), newDeal("Unseated")
	contact := ids.From[ids.ContactKind](e.SeedContact(t, "Ana Seated", &e.AdminUser))
	for _, deal := range []ids.DealID{leading, later} {
		if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
			Kind: "deal_stakeholder", ContactID: &contact, DealID: &deal, Source: "manual",
		}); err != nil {
			t.Fatalf("seating the contact: %v", err)
		}
	}
	svc := contact360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		consent.NewStore(InstallationDB(e.Pool)),
		comms.NewStore(InstallationDB(e.Pool), time.Now, activities.NewStore(InstallationDB(e.Pool))),
		ai.NewFeedbackStore(InstallationDB(e.Pool)), time.Now)
	dealOf := func(pinned *ids.DealID) *openapi_types.UUID {
		t.Helper()
		page, err := svc.AssembleScoped(e.Admin(), contact, contact360.AssembleOptions{DealID: pinned})
		if err != nil {
			t.Fatalf("assembling contact360: %v", err)
		}
		if page.Commercial == nil || page.Commercial.Deal == nil {
			return nil
		}
		return &page.Commercial.Deal.DealId
	}
	if got := dealOf(nil); got == nil || ids.UUID(*got) != leading.UUID {
		t.Errorf("unpinned band reads %v, want the leading deal %v", got, leading)
	}
	if got := dealOf(&later); got == nil || ids.UUID(*got) != later.UUID {
		t.Errorf("band pinned to the later deal reads %v, want %v", got, later)
	}
	if got := dealOf(&unseated); got != nil {
		t.Errorf("band pinned to a deal without the contact's seat reads %v, want none", got)
	}
}
