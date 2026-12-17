// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A deal is customer identity: every seat of the workspace reads every deal.
// The records it POINTS AT are not — a company can be capture-private to
// the colleague who captured it, and a project keeps its own own/team scope. So
// the deal's references are withheld from a reader who could not open them, and
// named in masked_fields, exactly as the write path already refuses to SET a
// reference the caller cannot see (auth.EnsureLinkTarget).

import (
	"errors"
	"maps"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// dealReferenceFixture is one deal pointing at a hidden company pair and
// one pointing at an out-of-scope project, both linked through the real writer.
type dealReferenceFixture struct {
	hiddenRefs     ids.DealID
	hiddenProj     ids.DealID
	openCompany    ids.UUID
	privateCompany ids.UUID
	wonStage       ids.StageID
}

func seedDealReferenceFixture(t *testing.T, e *Env) dealReferenceFixture {
	t.Helper()
	pipeline, open, won := DealFixture(t, e)
	admin := e.Admin()

	// Seeded workspace-visible so the admin's link write passes its own
	// EnsureLinkTarget gate; capture privacy lands afterwards, which is the
	// order a connector-captured contact reaches this state in anyway.
	privateCompany := e.SeedCompany(t, "Meridian Labs", &e.Rep3)
	partnerCompany := e.SeedPartnerCompany(t, "Northgate Partners", nil, &e.Rep3)
	openCompany := e.SeedCompany(t, "Kestrel Foods", nil)

	hiddenRefs := ids.From[ids.DealKind](e.SeedDeal(t, "Meridian renewal", pipeline, open, &e.Rep1))
	privateCompanyID, partnerCompanyID := companyIDOf(privateCompany), companyIDOf(partnerCompany)
	if _, err := e.Deals.UpdateDeal(admin, hiddenRefs, deals.UpdateDealInput{
		CompanyID:        &privateCompanyID,
		PartnerCompanyID: &partnerCompanyID,
	}); err != nil {
		t.Fatalf("linking the deal to its companies: %v", err)
	}
	e.MakeCapturePrivate(t, "company", privateCompany, e.Rep3)
	e.MakeCapturePrivate(t, "company", partnerCompany, e.Rep3)

	// The project is Team2's; a deal and its project must name the same
	// company, so the anchor company stays workspace-visible and only the project
	// is out of Rep1's reach.
	project := seedProject(admin, t, e, "Kestrel rollout", openCompany, &e.Rep3)
	hiddenProj := ids.From[ids.DealKind](e.SeedDeal(t, "Kestrel expansion", pipeline, open, &e.Rep1))
	openCompanyID := companyIDOf(openCompany)
	if _, err := e.Deals.UpdateDeal(admin, hiddenProj, deals.UpdateDealInput{
		CompanyID: &openCompanyID,
		ProjectID: &project.ID,
	}); err != nil {
		t.Fatalf("linking the deal to its project: %v", err)
	}
	return dealReferenceFixture{
		hiddenRefs: hiddenRefs, hiddenProj: hiddenProj,
		openCompany: openCompany, privateCompany: privateCompany, wonStage: won,
	}
}

func TestADealDoesNotNameRecordsItsReaderCannotRead(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedDealReferenceFixture(t, e)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, AccountRepPerms)

	// The reader can open neither company, so neither id is handed back.
	got, err := e.Deals.GetDeal(rep, fx.hiddenRefs, 0)
	if err != nil {
		t.Fatalf("a rep reading a deal whose companies are private: %v", err)
	}
	if got.CompanyId != nil {
		t.Errorf("company_id = %v, want withheld: it names a capture-private company the reader cannot open", got.CompanyId)
	}
	if got.PartnerCompanyId != nil {
		t.Errorf("partner_company_id = %v, want withheld", got.PartnerCompanyId)
	}
	// What the partner DID travels with the partner: "sourced" beside a null
	// partner says some partner brought the deal, and a null nothing names says
	// none did.
	if got.PartnerAttribution != nil {
		t.Errorf("partner_attribution = %v, want withheld with the partner it describes", got.PartnerAttribution)
	}
	assertMaskNames(t, got, "company_id", "partner_company_id", "partner_attribution")

	// A project is read by every seat HOLDING THE OBJECT GRANT, and this rep
	// holds no project grant at all (AccountRepPerms). Row scope is not the
	// only gate on a reference: object RBAC answers whether the caller may
	// read that KIND of record, and a deal must not become the door to an id
	// from a table its reader may not open.
	proj, err := e.Deals.GetDeal(rep, fx.hiddenProj, 0)
	if err != nil {
		t.Fatalf("a rep reading a deal whose project is another team's: %v", err)
	}
	if proj.ProjectId != nil {
		t.Errorf("project_id = %v, want withheld: this rep holds no project.read grant",
			proj.ProjectId)
	}
	if proj.CompanyId == nil || ids.UUID(*proj.CompanyId) != fx.openCompany {
		t.Errorf("company_id = %v, want the workspace-visible company the reader CAN open", proj.CompanyId)
	}
	assertMaskNames(t, proj, "project_id")

	// Add the project grant and the SAME deal names its project, though the
	// project belongs to another team: no own/team arm narrows a project read,
	// and it cannot be capture-private (migration 1787320003). Without this
	// half the assertion above would pass against a mask that withheld every
	// project from everybody.
	withProject := AccountRepPerms
	withProject.Objects = make(map[string]principal.ObjectGrant, len(AccountRepPerms.Objects)+1)
	maps.Copy(withProject.Objects, AccountRepPerms.Objects)
	withProject.Objects["project"] = principal.ObjectGrant{Read: true}
	granted, err := e.Deals.GetDeal(e.As(e.Rep1, []ids.UUID{e.Team1}, withProject), fx.hiddenProj, 0)
	if err != nil {
		t.Fatalf("a rep holding project.read reading the same deal: %v", err)
	}
	if granted.ProjectId == nil {
		t.Error("project_id is withheld from a rep who holds project.read; a project " +
			"carries no owner scope and no capture privacy")
	}

	// A reader who can see all three still receives all three.
	full, err := e.Deals.GetDeal(e.Admin(), fx.hiddenProj, 0)
	if err != nil || full.ProjectId == nil || full.CompanyId == nil || full.MaskedFields != nil {
		t.Errorf("the admin's read = company %v project %v masked %v (%v), want every reference", full.CompanyId, full.ProjectId, full.MaskedFields, err)
	}
}

// TestTheDealListWithholdsTheSameReferencesAsTheGet proves the page path, not
// only the single-row one: a list is where an existence oracle is cheapest.
func TestTheDealListWithholdsTheSameReferencesAsTheGet(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedDealReferenceFixture(t, e)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, AccountRepPerms)

	page, _, err := e.Deals.ListDeals(rep, deals.ListDealsInput{})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[ids.UUID]bool{}
	for i := range page {
		d := page[i]
		seen[ids.UUID(d.Id)] = true
		switch ids.UUID(d.Id) {
		case fx.hiddenRefs.UUID:
			if d.CompanyId != nil || d.PartnerCompanyId != nil || d.PartnerAttribution != nil {
				t.Errorf("the list handed out a private company: company %v partner %v attribution %v",
					d.CompanyId, d.PartnerCompanyId, d.PartnerAttribution)
			}
			assertMaskNames(t, d, "company_id", "partner_company_id", "partner_attribution")
		case fx.hiddenProj.UUID:
			// This rep holds no project.read grant, so the page withholds the
			// id for the same reason the single-row read does — the list is
			// where an existence oracle is cheapest, so it must not be the
			// looser door.
			if d.ProjectId != nil {
				t.Errorf("the list handed out a project id to a rep holding no project grant: %v",
					d.ProjectId)
			}
			assertMaskNames(t, d, "project_id")
		}
	}
	if !seen[fx.hiddenRefs.UUID] || !seen[fx.hiddenProj.UUID] {
		t.Errorf("the list shows %v, want both deals — withholding a reference must not drop the row", seen)
	}
}

// assertMaskNames checks masked_fields carries exactly the given names: a null
// a reader cannot distinguish from an empty field is the half-fix this whole
// seam exists to avoid.
func assertMaskNames(t *testing.T, d crmcontracts.Deal, want ...string) {
	t.Helper()
	if d.MaskedFields == nil {
		if len(want) > 0 {
			t.Errorf("masked_fields is absent, want %v named — a withheld null must say it was withheld", want)
		}
		return
	}
	got := map[string]bool{}
	for _, f := range *d.MaskedFields {
		got[f] = true
	}
	for _, f := range want {
		if !got[f] {
			t.Errorf("masked_fields = %v, want it to name %s", *d.MaskedFields, f)
		}
	}
	if len(got) != len(want) {
		t.Errorf("masked_fields = %v, want exactly %v", *d.MaskedFields, want)
	}
}

// A mutation RESPONSE is a read. Every entry point that hands a deal back must
// withhold the same references the GET does, or a no-op PATCH becomes the
// second door onto the id the GET just refused — and the "it lifts on write
// authority" argument the amount mask makes is not available here: being
// allowed to change the DEAL says nothing about being allowed to read the
// COMPANY it names.
//
// A table over the entry points rather than one case each, so a sixth deal
// mutation is a compile-time addition to this list, not a silent omission.
func TestEveryDealMutationResponseWithholdsTheSameReferences(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedDealReferenceFixture(t, e)

	perms := AccountRepPerms
	perms.Objects = map[string]principal.ObjectGrant{
		"deal":                  {Create: true, Read: true, Update: true, Delete: true},
		"company":               {Read: true},
		"pipeline":              {Read: true},
		"installation_settings": {Read: true},
	}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, perms)

	renamed := "Meridian renewal, retitled"
	// A won deal owes a contract or a reason there is none; this suite is about
	// the response's references, not that rule, so it satisfies it and moves on.
	wonWithout := "imported"
	cases := []struct {
		name string
		call func() (crmcontracts.Deal, error)
	}{
		{"a patch that changes nothing still echoes the row", func() (crmcontracts.Deal, error) {
			return e.Deals.UpdateDeal(rep, fx.hiddenRefs, deals.UpdateDealInput{})
		}},
		{"a patch that changes something", func() (crmcontracts.Deal, error) {
			return e.Deals.UpdateDeal(rep, fx.hiddenRefs, deals.UpdateDealInput{Name: &renamed})
		}},
		{"advancing the deal", func() (crmcontracts.Deal, error) {
			advanced, err := e.Deals.AdvanceDeal(rep, fx.hiddenRefs, deals.AdvanceDealInput{ToStageID: fx.wonStage, WonWithoutContractReason: &wonWithout})
			return advanced.Deal, err
		}},
		{"archiving the deal", func() (crmcontracts.Deal, error) {
			return e.Deals.ArchiveDeal(rep, fx.hiddenRefs, nil)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.call()
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if got.CompanyId != nil || got.PartnerCompanyId != nil || got.PartnerAttribution != nil {
				t.Errorf("%s handed back company %v partner %v attribution %v, want all withheld",
					tc.name, got.CompanyId, got.PartnerCompanyId, got.PartnerAttribution)
			}
			assertMaskNames(t, got, "company_id", "partner_company_id", "partner_attribution")
		})
	}
}

// Filtering by an id is asking whether it is there, so the list must not
// confirm through its filter what its projection withholds. The answer is the
// empty page a company with no deals gives — never a 404, which would itself
// say the company is real.
func TestFilteringByAnUnreadableReferenceAnswersTheEmptyPage(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedDealReferenceFixture(t, e)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, AccountRepPerms)

	hiddenCompany := ids.From[ids.CompanyKind](fx.privateCompany)
	page, _, err := e.Deals.ListDeals(rep, deals.ListDealsInput{CompanyID: &hiddenCompany})
	if err != nil {
		t.Fatalf("filtering by a company the caller cannot read: %v", err)
	}
	if len(page) != 0 {
		t.Errorf("the filter returned %d deal(s), want none — an unnarrowed filter confirms the binding the read withholds", len(page))
	}

	// The same filter for a company the reader CAN open still works, or the
	// fix would have closed the oracle by breaking the feature.
	openCompany := ids.From[ids.CompanyKind](fx.openCompany)
	visible, _, err := e.Deals.ListDeals(rep, deals.ListDealsInput{CompanyID: &openCompany})
	if err != nil {
		t.Fatal(err)
	}
	if len(visible) != 1 || ids.UUID(visible[0].Id) != fx.hiddenProj.UUID {
		t.Errorf("filtering by a readable company returned %d deal(s), want the one deal on it", len(visible))
	}
}

// A role without the company grant has every deal's company masked. So the
// list refuses it the filter by company, which would name the deals a company
// holds. The same seat with the grant is answered above.
func TestFilteringByACompanyWithoutTheCompanyGrantIsRefused(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedDealReferenceFixture(t, e)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.WithoutGrant(AccountRepPerms, "company"))

	all, _, err := e.Deals.ListDeals(rep, deals.ListDealsInput{})
	if err != nil {
		t.Fatalf("listing deals without the company grant: %v", err)
	}
	onOpenCompany := 0
	for _, d := range all {
		if ids.UUID(d.Id) != fx.hiddenProj.UUID {
			continue
		}
		onOpenCompany++
		if d.CompanyId != nil {
			t.Errorf("company_id = %v, want it withheld from a role without the company grant", d.CompanyId)
		}
		// The fixture's project is Team2's, so Rep1 loses it to row scope too.
		assertMaskNames(t, d, "company_id", "project_id")
	}
	if onOpenCompany != 1 {
		t.Fatalf("the list holds %d copies of the deal on the open company, want 1", onOpenCompany)
	}

	openCompany := ids.From[ids.CompanyKind](fx.openCompany)
	_, _, err = e.Deals.ListDeals(rep, deals.ListDealsInput{CompanyID: &openCompany})
	var refusal *values.ParseError
	if !errors.As(err, &refusal) || refusal.Code != auth.CodeFieldMasked || refusal.Field != "company_id" {
		t.Fatalf("filtering by a company without the company grant → %v, want the masked-field refusal", err)
	}
}
