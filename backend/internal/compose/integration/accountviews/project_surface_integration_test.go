// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package accountviews

// Projects on the relationship surfaces, and a draft attributed to one at
// composition. The two record pages list the bodies of work a company
// carries and a contact is part of; a draft that names one is grounded in the
// page SCOPED to it, so the other project's correspondence never reaches the
// model; and the context walk an agent catches up from reports the projects
// an account's mail is filed under.

import (
	"errors"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/compose/accountdraft"
	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/contactdraft"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/retrieval"
)

// projectKeys indexes a page's projects section by the key the server minted,
// so a test names a project by its key rather than by an id.
func projectKeys(projects *[]commonapi.Company360Project) map[string]commonapi.Company360Project {
	out := map[string]commonapi.Company360Project{}
	if projects == nil {
		return out
	}
	for _, p := range *projects {
		if p.Key != nil {
			out[*p.Key] = p
		}
	}
	return out
}

// employAtAccount makes the fixture's contact a current employee of the
// fixture's company, which is what puts them on the company page's contacts
// section — the drafter's recipient lookup — and gives the contact page an
// employer whose projects are theirs.
func employAtAccount(t *testing.T, e *integration.Env, f recordfixture.Engagements) {
	t.Helper()
	contactID, companyID := integration.ContactIDOf(f.Contact), ids.From[ids.CompanyKind](f.Company)
	primary := true
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contactID, CompanyID: &companyID, IsCurrentPrimary: &primary,
	}); err != nil {
		t.Fatalf("employing the contact: %v", err)
	}
}

func TestCompany360ListsTheAccountsLiveProjectsWorkInMotionFirst(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	if _, err := e.Projects.AdvanceProjectPhase(e.Admin(), f.ERP, projects.AdvanceProjectPhaseInput{ToPhase: "pursuing"}); err != nil {
		t.Fatalf("advancing the ERP project: %v", err)
	}

	page, err := viewfixture.Company(&e.Env, approvals.NewService(e.DB())).Assemble(e.Admin(), ids.From[ids.CompanyKind](f.Company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if page.Projects == nil {
		t.Fatalf("the projects section was withheld from an unbounded caller; sections_omitted = %v", page.SectionsOmitted)
	}
	if len(*page.Projects) != 2 {
		t.Fatalf("projects = %d, want the account's two", len(*page.Projects))
	}
	// The pursuing project is in motion and leads; the initiative follows.
	if got := *(*page.Projects)[0].Key; got != f.ERPKey {
		t.Errorf("first project = %q, want the pursuing %s ahead of the initiative", got, f.ERPKey)
	}
	byKey := projectKeys(page.Projects)
	if byKey[f.ERPKey].Phase != commonapi.Company360ProjectPhasePursuing {
		t.Errorf("%s phase = %q, want pursuing", f.ERPKey, byKey[f.ERPKey].Phase)
	}
	if byKey[f.OtherKey].Name != "Datacentre migration" {
		t.Errorf("%s name = %q, want the project's name", f.OtherKey, byKey[f.OtherKey].Name)
	}
	if byKey[f.ERPKey].LastActivityAt == nil {
		t.Errorf("%s carries no last_activity_at though mail is filed under it", f.ERPKey)
	}
}

// Without the project grant the section is NAMED, not returned empty: a
// company with no projects and a caller who may not see them are different
// facts, and the page must not render them the same way.
func TestBothPagesNameTheProjectsSectionWhenTheCallerLacksTheGrant(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	employAtAccount(t, e, f)
	noProjectGrant := e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.WithoutGrant(viewfixture.TeamGrants, "project"))

	companyPage, err := viewfixture.Company(&e.Env, approvals.NewService(e.DB())).Assemble(noProjectGrant, ids.From[ids.CompanyKind](f.Company))
	if err != nil {
		t.Fatalf("assemble company page: %v", err)
	}
	if companyPage.Projects != nil {
		t.Error("the company page served projects to a caller with no project grant")
	}
	if !containsCompanySection(companyPage.SectionsOmitted, companiesapi.Company360SectionsOmittedProjects) {
		t.Errorf("company page sections_omitted = %v, want projects named", companyPage.SectionsOmitted)
	}

	contactPage, err := viewfixture.Contact(&e.Env).Assemble(noProjectGrant, integration.ContactIDOf(f.Contact))
	if err != nil {
		t.Fatalf("assemble contact page: %v", err)
	}
	if contactPage.Projects != nil {
		t.Error("the contact page served projects to a caller with no project grant")
	}
	if !containsContactSection(contactPage.SectionsOmitted, contactsapi.Contact360SectionsOmittedContact360SectionsOmittedProjects) {
		t.Errorf("contact page sections_omitted = %v, want projects named", contactPage.SectionsOmitted)
	}
}

func containsCompanySection(names []companiesapi.Company360SectionsOmitted, want companiesapi.Company360SectionsOmitted) bool {
	return slices.Contains(names, want)
}

func containsContactSection(names []contactsapi.Contact360SectionsOmitted, want contactsapi.Contact360SectionsOmitted) bool {
	return slices.Contains(names, want)
}

// A contact is part of a project through a seat on it, or through the company
// they work for today. The two routes are proved separately: a seat alone
// names one project, and employment then brings the employer's other one —
// without a second row for the project both routes reach.
func TestContact360ListsTheProjectsAContactIsPartOf(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	svc := viewfixture.Contact(&e.Env)
	contactID := integration.ContactIDOf(f.Contact)

	before, err := svc.Assemble(e.Admin(), contactID)
	if err != nil {
		t.Fatalf("assemble before any tie: %v", err)
	}
	if before.Projects == nil || len(*before.Projects) != 0 {
		t.Fatalf("a contact with no seat and no employer lists projects = %v, want an empty section", before.Projects)
	}

	if _, err := e.Contacts.SetProjectStakeholder(e.Admin(), contacts.SetProjectStakeholderInput{
		ProjectID: f.ERP, ContactID: contactID, Role: "sponsor",
	}); err != nil {
		t.Fatalf("seating the contact on the ERP project: %v", err)
	}
	seated, err := svc.Assemble(e.Admin(), contactID)
	if err != nil {
		t.Fatalf("assemble with a seat: %v", err)
	}
	if keys := projectKeys(seated.Projects); len(keys) != 1 || keys[f.ERPKey].Name == "" {
		t.Fatalf("a seat on %s lists %v, want exactly that project", f.ERPKey, seated.Projects)
	}

	employAtAccount(t, e, f)
	employed, err := svc.Assemble(e.Admin(), contactID)
	if err != nil {
		t.Fatalf("assemble with an employer: %v", err)
	}
	if len(*employed.Projects) != 2 {
		t.Fatalf("seat + employer lists %d projects, want 2 — one row per project, no duplicate for the one both routes reach", len(*employed.Projects))
	}
	keys := projectKeys(employed.Projects)
	if keys[f.OtherKey].Name == "" {
		t.Error("the employer's other project is missing from the contact page")
	}
}

// The account drafter scoped to one project reads the page scoped to it:
// the project's own facts are folded in, the unfiled mail stays, and the
// other engagement's correspondence is not there to be drawn on. The
// unscoped fold of the same account still carries it, so the narrowing is
// the scope's doing.
func TestAccountDraftScopedToAProjectGroundsOnItAndNotTheOther(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	employAtAccount(t, e, f)
	svc := viewfixture.Company(&e.Env, approvals.NewService(e.DB()))
	req := accountdraft.Request{ContactID: f.Contact.String(), ProjectID: &f.ERP}

	scoped, err := svc.AssembleScoped(e.Admin(), ids.From[ids.CompanyKind](f.Company), company360.AssembleOptions{ProjectID: &f.ERP})
	if err != nil {
		t.Fatalf("assemble scoped: %v", err)
	}
	in, err := accountdraft.FromView(scoped, req)
	if err != nil {
		t.Fatalf("fold the scoped view: %v", err)
	}
	recent := recentAccountIDs(in.Recent)
	if recent[f.OnOther] {
		t.Error("the other engagement's mail reached the draft's grounding — the draft did not read the scoped page")
	}
	if !recent[f.OnERP] || !recent[f.Unfiled] {
		t.Errorf("the scoped project's own mail or the unfiled mail is missing from the grounding: %v", recent)
	}
	if in.Project == nil {
		t.Fatal("the draft carries no project fact though the request named one")
	}
	if in.Project.Key != f.ERPKey || in.Project.Name != "ERP rollout" || in.Project.Phase != "initiative" {
		t.Errorf("project fact = %+v, want %s / ERP rollout / initiative", in.Project, f.ERPKey)
	}
	if in.Project.OpenCommitments != 1 {
		t.Errorf("open commitments = %d, want the ERP task alone — the other engagement's task is out of scope", in.Project.OpenCommitments)
	}

	wide, err := svc.Assemble(e.Admin(), ids.From[ids.CompanyKind](f.Company))
	if err != nil {
		t.Fatalf("assemble unscoped: %v", err)
	}
	unscoped, err := accountdraft.FromView(wide, accountdraft.Request{ContactID: f.Contact.String()})
	if err != nil {
		t.Fatalf("fold the unscoped view: %v", err)
	}
	if !recentAccountIDs(unscoped.Recent)[f.OnOther] {
		t.Error("an unscoped fold lost the other engagement's mail, so the scoped absence proves nothing")
	}

	// Through the service, the same request is answered (deterministic
	// floor, no model lane) and a project of another company is refused as
	// a field error rather than grounding this account's draft in it.
	draft := accountdraft.NewService(svc, nil)
	if _, _, err := draft.Draft(e.Admin(), ids.From[ids.CompanyKind](f.Company), req); err != nil {
		t.Fatalf("draft scoped to the account's own project: %v", err)
	}
	elsewhere := e.SeedCompany(t, "Other GmbH", &e.Rep1)
	foreign, err := e.Projects.CreateProject(e.Admin(), projects.CreateProjectInput{
		Name: "Foreign work", CompanyID: ids.From[ids.CompanyKind](elsewhere), Source: "manual",
	})
	if err != nil {
		t.Fatalf("create the other company's project: %v", err)
	}
	foreignID := ids.From[ids.ProjectKind](ids.UUID(foreign.Id))
	_, _, err = draft.Draft(e.Admin(), ids.From[ids.CompanyKind](f.Company), accountdraft.Request{ContactID: f.Contact.String(), ProjectID: &foreignID})
	var detailed *httperr.DetailedError
	if !errors.As(err, &detailed) || detailed.Status != 422 {
		t.Errorf("draft scoped to another company's project: err = %v, want a 422 naming project_id", err)
	}
}

func recentAccountIDs(recent []accountdraft.ActIn) map[string]bool {
	out := map[string]bool{}
	for _, act := range recent {
		out[act.ID] = true
	}
	return out
}

// The contact drafter's mirror of the account case.
func TestContactDraftScopedToAProjectGroundsOnItAndNotTheOther(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	employAtAccount(t, e, f)
	svc := viewfixture.Contact(&e.Env)
	contactID := integration.ContactIDOf(f.Contact)

	scoped, err := svc.AssembleScoped(e.Admin(), contactID, contact360.AssembleOptions{ProjectID: &f.ERP})
	if err != nil {
		t.Fatalf("assemble scoped: %v", err)
	}
	in := contactdraft.FromView(scoped, contactdraft.Request{ProjectID: &f.ERP})
	recent := map[string]bool{}
	for _, act := range in.Recent {
		recent[act.ID] = true
	}
	if recent[f.OnOther] {
		t.Error("the other engagement's mail reached the draft's grounding — the draft did not read the scoped page")
	}
	if !recent[f.OnERP] || !recent[f.Unfiled] {
		t.Errorf("the scoped project's own mail or the unfiled mail is missing from the grounding: %v", recent)
	}
	if in.Project == nil || in.Project.Key != f.ERPKey {
		t.Fatalf("project fact = %+v, want %s folded in", in.Project, f.ERPKey)
	}

	wide, err := svc.Assemble(e.Admin(), contactID)
	if err != nil {
		t.Fatalf("assemble unscoped: %v", err)
	}
	unscopedRecent := map[string]bool{}
	for _, act := range contactdraft.FromView(wide, contactdraft.Request{}).Recent {
		unscopedRecent[act.ID] = true
	}
	if !unscopedRecent[f.OnOther] {
		t.Error("an unscoped fold lost the other engagement's mail, so the scoped absence proves nothing")
	}

	if _, _, err := contactdraft.NewService(svc, nil).Draft(e.Admin(), contactID, contactdraft.Request{ProjectID: &f.ERP}); err != nil {
		t.Fatalf("draft scoped to a project the contact is part of: %v", err)
	}
}

// The context walk around the account reports the projects its mail is filed
// under, so an agent catching up on the company learns which bodies of work
// the correspondence belongs to.
func TestAssembledContextOnTheAccountReportsRelatedProjects(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	retriever := search.NewRetriever(search.NewStore(e.DB()), nil)
	anchor := datasource.EntityRef{Type: datasource.EntityCompany, ID: f.Company}

	got, err := retriever.AssembleContext(e.Admin(), anchor, retrieval.AssembleOptions{MaxItems: 25})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	var related []retrieval.Item
	for _, section := range got.Sections {
		if section.Name == "related_projects" {
			related = section.Items
		}
	}
	if len(related) != 2 {
		t.Fatalf("related_projects = %+v, want the two projects the account's mail is filed under", related)
	}
	seen := map[string]bool{}
	for _, item := range related {
		seen[item.Ref.ID.String()] = true
	}
	if !seen[f.ERP.String()] {
		t.Error("the ERP project is missing from related_projects")
	}
}

// The employment route is an EDGE read, bounded like the seat route: a rep
// whose relationship scope excludes the employer's company may not learn that
// company's projects through the contact who works there. The admit case runs
// first, so the refusal below cannot pass against a read that admits nobody.
func TestContact360WithholdsTheEmployersProjectWhenTheEmploymentEdgeIsOutOfScope(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	employAtAccount(t, e, f)
	svc := viewfixture.Contact(&e.Env)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.TeamGrants)

	admitted, err := svc.Assemble(rep, integration.ContactIDOf(f.Contact))
	if err != nil {
		t.Fatalf("assemble with the employer in scope: %v", err)
	}
	if admitted.Projects == nil || len(*admitted.Projects) != 2 {
		t.Fatalf("a rep with the employer in scope lists %v, want both projects — the refusal below would prove nothing", admitted.Projects)
	}

	e.MakeCapturePrivate(t, "company", f.Company, e.Rep3)
	withheld, err := svc.Assemble(rep, integration.ContactIDOf(f.Contact))
	if err != nil {
		t.Fatalf("assemble with the employer out of scope: %v", err)
	}
	if withheld.Projects == nil {
		t.Fatalf("the projects section was withheld outright; sections_omitted = %v", withheld.SectionsOmitted)
	}
	if len(*withheld.Projects) != 0 {
		t.Errorf("the employer's projects reached a rep whose relationship scope excludes the employment edge: %v", *withheld.Projects)
	}
}
