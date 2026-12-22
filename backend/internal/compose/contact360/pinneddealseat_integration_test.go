// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contact360_test

// A draft started from a deal reads the contact's commercial band pinned to
// that deal. The band names the deal where the contact holds a seat, and no
// deal where they hold none.

import (
	"context"
	"errors"
	"maps"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/contactdraft"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheCommercialBandReadsThePinnedDealOnlyWhereTheContactSits(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)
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
	svc := contactPageAsOf(e, clocktest.Now(t))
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

// A draft pinned to a deal it cannot ground on answers 404. A deal the caller
// may not see reads the same as one that does not exist.
func TestADraftPinnedToADealItCannotGroundOnAnswersNotFound(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)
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
	seated, won, unseated := newDeal("Seated"), newDeal("Won"), newDeal("Unseated")
	contact := ids.From[ids.ContactKind](e.SeedContact(t, "Ana Seated", &e.AdminUser))
	for _, deal := range []ids.DealID{seated, won} {
		if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
			Kind: "deal_stakeholder", ContactID: &contact, DealID: &deal, Source: "manual",
		}); err != nil {
			t.Fatalf("seating the contact: %v", err)
		}
	}
	e.WsExec(t, `UPDATE deal SET status = 'won', closed_at = now() WHERE id = $1`, won.UUID)
	drafts := contactdraft.NewService(contactPageAsOf(e, clocktest.Now(t)), nil)
	draftOn := func(as context.Context, deal ids.DealID) error {
		_, _, err := drafts.Draft(as, contact, contactdraft.Request{Intent: "Reminder about the documents", DealID: &deal})
		return err
	}

	if err := draftOn(e.Admin(), seated); err != nil {
		t.Fatalf("drafting on the contact's own deal: %v", err)
	}
	noDealGrant := testworkspace.AdminPerms
	noDealGrant.Objects = maps.Clone(noDealGrant.Objects)
	delete(noDealGrant.Objects, "deal")
	for name, attempt := range map[string]struct {
		as   context.Context
		deal ids.DealID
	}{
		"a deal without the contact's seat":     {e.Admin(), unseated},
		"a deal that does not exist":            {e.Admin(), ids.From[ids.DealKind](ids.NewV7())},
		"a seated deal the caller may not read": {e.As(e.AdminUser, nil, noDealGrant), seated},
		"a seated deal that is won":             {e.Admin(), won},
	} {
		if err := draftOn(attempt.as, attempt.deal); !errors.Is(err, apperrors.ErrNotFound) {
			t.Errorf("%s: answered %v, want ErrNotFound", name, err)
		}
	}
}
