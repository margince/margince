// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contact360_test

// The contact page's Related deals card lists the open deals tied to the
// contact. A seat ties one, and so does a meeting or task filed to both. A deal on
// the employer alone is not tied to the contact. An activity this reader may
// not see ties nothing, and a deal keeps the field masks the deal list has.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type relatedDealsFixture struct {
	e        *recordfixture.Env
	contact  ids.ContactID
	pipeline ids.PipelineID
	stage    ids.StageID
	now      time.Time
}

func newRelatedDealsFixture(t *testing.T) *relatedDealsFixture {
	t.Helper()
	e := recordfixture.Setup(t)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)
	return &relatedDealsFixture{
		e: e, pipeline: pipeline, stage: stage, now: clocktest.Now(t).UTC(),
		contact: ids.From[ids.ContactKind](e.SeedContact(t, "Dana Buyer", &e.Rep1)),
	}
}

func (f *relatedDealsFixture) deal(t *testing.T, name string, owner ids.UUID) ids.DealID {
	t.Helper()
	return ids.From[ids.DealKind](f.e.SeedDeal(t, name, f.pipeline, f.stage, &owner))
}

// filedToBoth logs one activity of kind filed to the contact and the deal.
func (f *relatedDealsFixture) filedToBoth(t *testing.T, kind string, deal ids.DealID, meetingStatus string) ids.UUID {
	t.Helper()
	subject := kind + " about the offer"
	in := activities.LogActivityInput{
		Kind: kind, Subject: &subject, Source: "manual",
		Links: []activities.ActivityLinkInput{
			{EntityType: "contact", EntityID: f.contact.UUID}, {EntityType: "deal", EntityID: deal.UUID},
		},
	}
	if kind == "meeting" {
		at := f.now.Add(-48 * time.Hour)
		in.OccurredAt, in.MeetingStatus = &at, &meetingStatus
	} else {
		due := f.now.Add(5 * 24 * time.Hour)
		in.DueAt = &due
	}
	row, _, err := f.e.Activities.LogActivity(f.e.Admin(), in)
	if err != nil {
		t.Fatalf("filing a %s to the contact and the deal: %v", kind, err)
	}
	return ids.UUID(row.Id)
}

func (f *relatedDealsFixture) seat(t *testing.T, deal ids.DealID, role string) {
	t.Helper()
	if _, err := f.e.Contacts.CreateRelationship(f.e.Admin(), contacts.CreateRelationshipInput{
		Kind: "deal_stakeholder", ContactID: &f.contact, DealID: &deal, Role: &role, Source: "manual",
	}); err != nil {
		t.Fatalf("seating the contact on the deal: %v", err)
	}
}

// related reads the card as reader sees it, by deal.
func (f *relatedDealsFixture) related(reader context.Context, t *testing.T) (*contactsapi.Contact360Commercial, map[ids.UUID]contactsapi.Contact360RelatedDeal) {
	t.Helper()
	page, err := contactPageAsOf(f.e, f.now).Assemble(reader, f.contact)
	if err != nil {
		t.Fatalf("assembling the contact page: %v", err)
	}
	if page.Commercial == nil {
		t.Fatalf("the commercial section is absent (omitted %v), want it read", page.SectionsOmitted)
	}
	byDeal := map[ids.UUID]contactsapi.Contact360RelatedDeal{}
	for _, entry := range page.Commercial.RelatedDeals {
		byDeal[ids.UUID(entry.Deal.DealId)] = entry
	}
	return page.Commercial, byDeal
}

func (f *relatedDealsFixture) rep() context.Context {
	return f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, testworkspace.AccountRepPerms)
}

func TestASharedMeetingAndTaskRelateADealWithoutAnAssertedRole(t *testing.T) {
	t.Parallel()
	f := newRelatedDealsFixture(t)
	offer := f.deal(t, "Fleet offer", f.e.Rep1)
	f.filedToBoth(t, "task", offer, "")
	f.filedToBoth(t, "meeting", offer, "held")
	colleague := ids.From[ids.ContactKind](f.e.SeedContact(t, "Mika Voss", &f.e.Rep1))
	buyer := "economic_buyer"
	if _, err := f.e.Contacts.CreateRelationship(f.e.Admin(), contacts.CreateRelationshipInput{
		Kind: "deal_stakeholder", ContactID: &colleague, DealID: &offer, Role: &buyer, Source: "manual",
	}); err != nil {
		t.Fatalf("seating a colleague: %v", err)
	}

	commercial, byDeal := f.related(f.rep(), t)
	entry, ok := byDeal[offer.UUID]
	if !ok || len(byDeal) != 1 {
		t.Fatalf("related deals = %+v, want the one deal the meeting and task tie", commercial.RelatedDeals)
	}
	if entry.Basis != contactsapi.Contact360RelatedDealBasisMeeting {
		t.Errorf("basis = %q, want meeting: a meeting outranks a task", entry.Basis)
	}
	if entry.Role != nil {
		t.Errorf("role = %q, want none: a shared meeting records no authority", *entry.Role)
	}
	if commercial.Deal != nil || commercial.Role != nil {
		t.Errorf("the seated deal = %+v role %v, want none: the contact holds no seat", commercial.Deal, commercial.Role)
	}
	if len(commercial.Committee) != 0 {
		t.Errorf("committee = %+v, want none: the contact holds no seat in that room", commercial.Committee)
	}
}

func TestASeatWinsOverASharedTaskAndKeepsItsRecordedRole(t *testing.T) {
	t.Parallel()
	f := newRelatedDealsFixture(t)
	viaTask := f.deal(t, "Depot chargers", f.e.Rep1)
	f.filedToBoth(t, "task", viaTask, "")
	seated := f.deal(t, "Fleet retrofit", f.e.Rep1)
	f.seat(t, seated, "economic_buyer")
	f.filedToBoth(t, "task", seated, "")

	commercial, byDeal := f.related(f.rep(), t)
	if len(commercial.RelatedDeals) != 2 || ids.UUID(commercial.RelatedDeals[0].Deal.DealId) != seated.UUID {
		t.Fatalf("related deals = %+v, want the seated deal first and each deal once", commercial.RelatedDeals)
	}
	if commercial.Deal == nil || ids.UUID(commercial.Deal.DealId) != seated.UUID {
		t.Errorf("the seated deal = %+v, want the deal the contact sits on", commercial.Deal)
	}
	entry := byDeal[seated.UUID]
	if entry.Basis != contactsapi.Contact360RelatedDealBasisStakeholder || entry.Role == nil || *entry.Role != "economic_buyer" {
		t.Errorf("seated deal = %+v, want basis stakeholder with the recorded role", entry)
	}
	if got := byDeal[viaTask.UUID].Basis; got != contactsapi.Contact360RelatedDealBasisTask {
		t.Errorf("task-tied deal basis = %q, want task", got)
	}
}

func TestADealOnTheEmployerAloneIsNotRelated(t *testing.T) {
	t.Parallel()
	f := newRelatedDealsFixture(t)
	company := ids.From[ids.CompanyKind](f.e.SeedCompany(t, "Kunde GmbH", &f.e.Rep1))
	if _, err := f.e.Contacts.CreateRelationship(f.e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &f.contact, CompanyID: &company, IsCurrentPrimary: new(true), Source: "manual",
	}); err != nil {
		t.Fatalf("employing the contact: %v", err)
	}
	if _, err := f.e.Deals.CreateDeal(f.e.Admin(), deals.CreateDealInput{
		Name: "Account-wide renewal", PipelineID: f.pipeline, StageID: f.stage, Source: "manual", CompanyID: &company,
	}); err != nil {
		t.Fatalf("creating the employer's deal: %v", err)
	}

	commercial, _ := f.related(f.rep(), t)
	if len(commercial.RelatedDeals) != 0 || commercial.Deal != nil {
		t.Errorf("related deals = %+v, want none: the employer is the only tie", commercial.RelatedDeals)
	}
}

// Every seat reads every deal, so a deal withholds only its masked fields. A
// figure the deal list hides stays hidden here, whichever tie listed it.
func TestARelatedDealKeepsTheAmountMaskTheDealListApplies(t *testing.T) {
	t.Parallel()
	f := newRelatedDealsFixture(t)
	theirs := f.deal(t, "Other team's deal", f.e.Rep3)
	f.e.WsExec(t, `UPDATE deal SET amount_minor = 4200000, currency = 'EUR' WHERE id = $1`, theirs.UUID)
	f.filedToBoth(t, "meeting", theirs, "held")
	perms := testworkspace.AccountRepPerms
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority}}

	_, byDeal := f.related(f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, perms), t)
	entry, ok := byDeal[theirs.UUID]
	if !ok {
		t.Fatalf("related deals = %v, want the deal the meeting ties", byDeal)
	}
	if entry.Deal.AmountMinor != nil {
		t.Errorf("amount = %d, want it masked: the rep may not change another team's deal", *entry.Deal.AmountMinor)
	}
	_, unmasked := f.related(f.e.Admin(), t)
	if got := unmasked[theirs.UUID].Deal.AmountMinor; got == nil || *got != 4200000 {
		t.Errorf("the admin reads amount %v, want 4200000", got)
	}
}

// The currency answers to its own mask and to the amount's. Beside a visible
// amount, a masked currency is the fact the deal read withholds.
func TestARelatedDealKeepsTheCurrencyMaskTheDealReadApplies(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"currency", "amount_minor"} {
		t.Run(field, func(t *testing.T) {
			f := newRelatedDealsFixture(t)
			theirs := f.deal(t, "Other team's deal", f.e.Rep3)
			f.e.WsExec(t, `UPDATE deal SET amount_minor = 4200000, currency = 'EUR' WHERE id = $1`, theirs.UUID)
			f.filedToBoth(t, "meeting", theirs, "held")
			perms := testworkspace.AccountRepPerms
			perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: field, Condition: principal.MaskAlways}}

			_, byDeal := f.related(f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, perms), t)
			entry, ok := byDeal[theirs.UUID]
			if !ok {
				t.Fatalf("related deals = %v, want the deal the meeting ties", byDeal)
			}
			if entry.Deal.Currency != nil {
				t.Errorf("currency = %q, want it masked by the %s mask", *entry.Deal.Currency, field)
			}
			_, unmasked := f.related(f.e.Admin(), t)
			if got := unmasked[theirs.UUID].Deal.Currency; got == nil || *got != "EUR" {
				t.Errorf("the admin reads currency %v, want EUR", got)
			}
		})
	}
}

func TestATieTheReaderMayNotSeeRelatesNothing(t *testing.T) {
	t.Parallel()
	f := newRelatedDealsFixture(t)
	// A deal tied only by a meeting under a retention hold.
	restricted := f.deal(t, "Restricted meeting deal", f.e.Rep1)
	f.e.RestrictActivity(t, f.filedToBoth(t, "meeting", restricted, "held"))
	// And one tied only by a meeting that was called off.
	canceled := f.deal(t, "Canceled meeting deal", f.e.Rep1)
	f.filedToBoth(t, "meeting", canceled, "canceled")

	for name, reader := range map[string]context.Context{"the rep": f.rep(), "the admin": f.e.Admin()} {
		if commercial, _ := f.related(reader, t); len(commercial.RelatedDeals) != 0 {
			t.Errorf("%s sees related deals %+v, want none", name, commercial.RelatedDeals)
		}
	}
}

func TestAReaderWhoMayNotReadActivitiesSeesNoActivityTie(t *testing.T) {
	t.Parallel()
	f := newRelatedDealsFixture(t)
	offer := f.deal(t, "Fleet offer", f.e.Rep1)
	f.filedToBoth(t, "meeting", offer, "held")
	perms := testworkspace.AccountRepPerms
	perms.Objects = maps.Clone(perms.Objects)
	delete(perms.Objects, "activity")

	commercial, _ := f.related(f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, perms), t)
	if len(commercial.RelatedDeals) != 0 {
		t.Errorf("related deals = %+v, want none: the tie is an activity this reader may not read", commercial.RelatedDeals)
	}
}

// The deal grant gates every tie. A reader without it is told the section is
// withheld, whether a seat, a meeting or a task ties the deal.
func TestAReaderWhoMayNotReadDealsGetsNoRelatedDealOnAnyPath(t *testing.T) {
	t.Parallel()
	f := newRelatedDealsFixture(t)
	f.seat(t, f.deal(t, "Seated deal", f.e.Rep1), "economic_buyer")
	f.filedToBoth(t, "meeting", f.deal(t, "Meeting deal", f.e.Rep1), "held")
	f.filedToBoth(t, "task", f.deal(t, "Task deal", f.e.Rep1), "")
	perms := testworkspace.AccountRepPerms
	perms.Objects = maps.Clone(perms.Objects)
	delete(perms.Objects, "deal")

	page, err := contactPageAsOf(f.e, f.now).Assemble(f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, perms), f.contact)
	if err != nil {
		t.Fatalf("assembling the contact page: %v", err)
	}
	if page.Commercial != nil {
		t.Errorf("related deals = %+v, want the section withheld: the reader may not read deals", page.Commercial.RelatedDeals)
	}
	if !slices.Contains(page.SectionsOmitted, contactsapi.Contact360SectionsOmittedContact360SectionsOmittedCommercial) {
		t.Errorf("omitted sections = %v, want commercial named", page.SectionsOmitted)
	}
	if _, byDeal := f.related(f.rep(), t); len(byDeal) != 3 {
		t.Errorf("the rep with the deal grant sees %d related deals, want all 3 ties", len(byDeal))
	}
}
