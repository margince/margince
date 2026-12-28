// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Three companies building one project is the case this edge exists for: a
// delivery has a customer, a partner and a subcontractor on it, and a model
// that admits only one of them forces the other two out of the record they are
// working in.
func TestThreeCompaniesWorkOneProjectAndEachPageFindsIt(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	admin := e.Admin()
	compA := e.SeedCompany(t, "Alpha Werke", nil)
	compB := e.SeedCompany(t, "Beta Systeme", nil)
	compC := e.SeedCompany(t, "Gamma Bau", nil)

	p := seedProject(admin, t, e, "Joint rollout", compA, nil)
	for _, on := range []struct {
		company ids.UUID
		role    string
	}{{compB, "partner"}, {compC, "subcontractor"}} {
		if _, err := e.Contacts.SetProjectCompany(admin, contacts.SetProjectCompanyInput{
			ProjectID: p.ID, CompanyID: companyIDOf(on.company), Role: on.role,
		}); err != nil {
			t.Fatalf("put %s on the project: %v", on.role, err)
		}
	}

	// The project answers with all three, and company_id still names the
	// customer — the one company most readers mean.
	got, err := e.Projects.GetProject(admin, p.ID, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if got.Companies == nil || len(*got.Companies) != 3 {
		t.Fatalf("the project lists %v companies, want all three", got.Companies)
	}
	roles := map[string]string{}
	for _, one := range *got.Companies {
		roles[one.DisplayName] = one.Role
	}
	for name, want := range map[string]string{
		"Alpha Werke": projects.CompanyRoleCustomer, "Beta Systeme": "partner", "Gamma Bau": "subcontractor",
	} {
		if roles[name] != want {
			t.Errorf("%s is on the project as %q, want %q", name, roles[name], want)
		}
	}
	if got.CompanyId == nil || ids.UUID(*got.CompanyId) != compA {
		t.Errorf("company_id = %v, want the customer Alpha Werke", got.CompanyId)
	}

	// And every one of the three finds the project on its OWN company page —
	// which is the whole point: a partner who cannot see the delivery they are
	// on has been told it is not theirs.
	svc := viewfixture.Company(&e.Env, approvals.NewService(e.DB()))
	for _, company := range []ids.UUID{compA, compB, compC} {
		page, err := svc.Assemble(admin, companyIDOf(company))
		if err != nil {
			t.Fatalf("assemble the page for %v: %v", company, err)
		}
		if page.Projects == nil || len(*page.Projects) != 1 {
			t.Errorf("company %v lists %v projects, want the joint one", company, page.Projects)
			continue
		}
		if (*page.Projects)[0].Name != "Joint rollout" {
			t.Errorf("company %v lists %q, want the joint rollout", company, (*page.Projects)[0].Name)
		}
	}
}

// A project keeps at least one company. Taking the last one off would leave
// work nobody is doing, reachable from no company page — so it is refused, and
// the refusal names the field.
func TestTheLastCompanyCannotBeTakenOffAProject(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	admin := e.Admin()
	compA := e.SeedCompany(t, "Alpha Werke", nil)
	compB := e.SeedCompany(t, "Beta Systeme", nil)
	p := seedProject(admin, t, e, "Joint rollout", compA, nil)

	if _, err := e.Contacts.SetProjectCompany(admin, contacts.SetProjectCompanyInput{
		ProjectID: p.ID, CompanyID: companyIDOf(compB), Role: "partner",
	}); err != nil {
		t.Fatal(err)
	}
	// Two on, so one may come off.
	if err := e.Contacts.RemoveProjectCompany(admin, p.ID, companyIDOf(compB)); err != nil {
		t.Fatalf("taking the partner off a project with two companies: %v", err)
	}
	// One left, so it may not.
	err := e.Contacts.RemoveProjectCompany(admin, p.ID, companyIDOf(compA))
	if _, ok := errors.AsType[*contacts.LastProjectCompanyError](err); !ok {
		t.Fatalf("taking the last company off answered %v, want the refusal", err)
	}

	// A company that was never on the project is not-found, not the last-company
	// refusal: the two say different things to a caller.
	compC := e.SeedCompany(t, "Gamma Bau", nil)
	if err := e.Contacts.RemoveProjectCompany(admin, p.ID, companyIDOf(compC)); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("taking off a company that was never on it answered %v, want not-found", err)
	}
}

// The generic relationship surface is not a side door onto a project's
// companies. It takes the project.update OBJECT grant but no write authority
// over the project ROW, and it has no last-company rule at all — so a caller
// reaching project_company through it could attach a company to a project they
// cannot write, or archive the last one.
func TestTheGenericRelationshipSurfaceRefusesAProjectCompany(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	admin := e.Admin()
	company := e.SeedCompany(t, "Alpha Werke", nil)
	p := seedProject(admin, t, e, "Joint rollout", company, nil)
	other := e.SeedCompany(t, "Beta Systeme", nil)

	companyID, projectID := companyIDOf(other), p.ID
	_, err := e.Contacts.CreateRelationship(admin, contacts.CreateRelationshipInput{
		Kind: "project_company", CompanyID: &companyID, ProjectID: &projectID, Source: "manual",
	})
	var kind *contacts.RelationshipKindError
	if !errors.As(err, &kind) {
		t.Fatalf("the generic surface accepted a project_company create: %v", err)
	}

	// And archiving the edge the project's own create wrote is refused the same
	// way — the half a create-time vocabulary check cannot cover, because an
	// archive names an existing row whatever the vocabulary says.
	edge := oneProjectCompanyEdge(t, e, p.ID)
	if _, err := e.Contacts.ArchiveRelationship(admin, edge, nil); !errors.As(err, &kind) {
		t.Fatalf("the generic surface archived a project_company edge: %v", err)
	}
}

// A company still holding deals on the project cannot be taken off it: a deal
// names a company AND a project, and the two must agree.
func TestACompanyWithDealsOnTheProjectCannotBeTakenOff(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	admin := e.Admin()
	compA := e.SeedCompany(t, "Alpha Werke", nil)
	compB := e.SeedCompany(t, "Beta Systeme", nil)
	p := seedProject(admin, t, e, "Joint rollout", compA, nil)
	if _, err := e.Contacts.SetProjectCompany(admin, contacts.SetProjectCompanyInput{
		ProjectID: p.ID, CompanyID: companyIDOf(compB), Role: "partner",
	}); err != nil {
		t.Fatal(err)
	}

	pipeline, open, _ := DealFixture(t, e)
	projectID := p.ID
	companyB := companyIDOf(compB)
	if _, err := e.Deals.CreateDeal(admin, deals.CreateDealInput{
		Name: "Partner scope", PipelineID: pipeline, StageID: open,
		CompanyID: &companyB, ProjectID: &projectID, Source: "manual",
	}); err != nil {
		t.Fatalf("seeding the partner's deal on the project: %v", err)
	}

	err := e.Contacts.RemoveProjectCompany(admin, p.ID, companyIDOf(compB))
	if _, ok := errors.AsType[*contacts.CompanyHasDealsOnProjectError](err); !ok {
		t.Fatalf("taking off a company with deals on the project answered %v, want the refusal", err)
	}
}

// oneProjectCompanyEdge reads back the edge id the project's own create wrote,
// which no store method exposes: the edges are read as companies, not as
// relationship rows, and a test that needs the ROW id has to ask the table.
func oneProjectCompanyEdge(t *testing.T, e *Env, projectID ids.ProjectID) ids.UUID {
	t.Helper()
	var edge ids.UUID
	ctx := context.Background()
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT id FROM relationship WHERE kind = 'project_company' AND project_id = $1
			  AND archived_at IS NULL ORDER BY created_at, id LIMIT 1`,
			projectID).Scan(&edge)
	}); err != nil {
		t.Fatalf("reading the project's company edge: %v", err)
	}
	return edge
}
