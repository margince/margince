// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// The id wideners assert a harness-seeded untyped id as the entity a contacts-store
// call targets — the suites' spelling of the contracts-edge ids.From widening. The
// harness keeps its fixture ids untyped so every module's suite can share them,
// and each suite widens at the call it makes.
//
// Only ContactIDOf is exported, because integration/channels widens contact ids from
// outside this package. The other three have no caller beyond it, and a suite
// package that later needs one exports it then.

// ContactIDOf widens a harness fixture id to a contact id.
func ContactIDOf(u ids.UUID) ids.ContactID { return ids.From[ids.ContactKind](u) }

// companyIDOf widens a harness fixture id to a company id.
func companyIDOf(u ids.UUID) ids.CompanyID { return ids.From[ids.CompanyKind](u) }

// leadIDOf widens a harness fixture id to a lead id.
func leadIDOf(u ids.UUID) ids.LeadID       { return ids.From[ids.LeadKind](u) }
func projectIDOf(u ids.UUID) ids.ProjectID { return ids.From[ids.ProjectKind](u) }

func userIDPtr(owner *ids.UUID) *ids.UserID { return contactenv.UserIDPtr(owner) }

// SeedEmployedAccount creates an account owned by owner that employs contact,
// with an open deal on it and mail filed under both of them.
func (e *Env) SeedEmployedAccount(t *testing.T, contact, owner ids.UUID, pipeline ids.PipelineID, stage ids.StageID, mail activities.LogActivityInput) ids.UUID {
	t.Helper()
	company := e.SeedCompany(t, "Employed Account", &owner)
	companyID := ids.From[ids.CompanyKind](company)
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: new(ids.From[ids.ContactKind](contact)), CompanyID: &companyID, Source: provenance.RecordSourceManual,
	}); err != nil {
		t.Fatalf("employing the contact at the account: %v", err)
	}
	if _, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Source: provenance.RecordSourceManual,
		Name:   "Account rollout", PipelineID: pipeline, StageID: stage, CompanyID: &companyID, OwnerID: new(ids.From[ids.UserKind](owner)),
	}); err != nil {
		t.Fatalf("opening the account's deal: %v", err)
	}
	mail.Links = append(mail.Links, activities.ActivityLinkInput{EntityType: objContact, EntityID: contact},
		activities.ActivityLinkInput{EntityType: objCompany, EntityID: company})
	if _, _, err := e.Activities.LogActivity(e.Admin(), mail); err != nil {
		t.Fatalf("logging the account's mail: %v", err)
	}
	return company
}

// SeedOpenForeignDeal creates an open deal in the given currency in the default
// pipeline, acting as admin.
func (e *Env) SeedOpenForeignDeal(t *testing.T, currency string, amountMinor int64) {
	t.Helper()
	pipeline, open, _ := DealFixture(t, e)
	if _, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Name: "Abroad", PipelineID: pipeline, StageID: open, AmountMinor: &amountMinor, Currency: &currency, Source: "manual",
	}); err != nil {
		t.Fatal(err)
	}
}

// SeedScrubTombstone stamps an erase tombstone on one record's own audit spine,
// dated `at`.
//
// Raw rather than through the eraser, and deliberately: the eraser also ARCHIVES
// its subject and cascades over its links, and an archived record is withheld or
// refused on those grounds whatever any boundary says. A tombstone on a LIVE
// record is therefore the only seed that isolates the erasure boundary itself,
// and no product path writes one for a company at all — so this is the
// fixture that makes a boundary filter falsifiable rather than merely present.
func (e *Env) SeedScrubTombstone(t *testing.T, entityType string, id ids.UUID, at time.Time) {
	t.Helper()
	e.WsExec(t, `
		INSERT INTO audit_log (id, actor_type, actor_id, action, entity_type, entity_id, occurred_at)
		VALUES ($1, 'system', 'system', 'erase', $2, $3, $4)`,
		ids.NewV7(), entityType, id, at)
}

// CutShareAudits counts the record_share audit rows of a user's contact grant
// asked as write and saved as read. The cause is the evidence key,
// limited_by_seat or limited_by_role.
func (e *Env) CutShareAudits(t *testing.T, record, user ids.UUID, cause string) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM record_grant share JOIN audit_log logged
		ON logged.action = 'record_share' AND logged.entity_type = 'contact' AND logged.entity_id = share.record_id
		AND logged.after->>'subject_id' = share.subject_id::text
		WHERE share.record_id = $1 AND share.subject_id = $2 AND share.access = 'read'
		  AND logged.evidence->>'requested_access' = 'write' AND logged.evidence->>$3 = 'true'`, record, user, cause)
}

// tryGrantRole lets a refusal test inspect the result without stopping the test.
func (e *Env) tryGrantRole(t *testing.T, user ids.UUID, roleKey string) bool {
	t.Helper()
	return testworkspace.TryGrantSystemRole(e.Admin(), t, e.Pool, user, roleKey)
}

// holdsRole answers whether the seat already carries the role, which is the
// only honest reading of an insert that touched no row.
func (e *Env) holdsRole(t *testing.T, user ids.UUID, roleKey string) bool {
	t.Helper()
	return testworkspace.HoldsSystemRole(e.Admin(), t, e.Pool, user, roleKey)
}

// OfferDeskPerms is the deal-desk grant this suite drives the offer
// store under; row scope all keeps visibility out of the frame here.
var OfferDeskPerms = principal.Permissions{
	RoleKeys: []string{"deal_desk"},
	Objects: map[string]principal.ObjectGrant{
		"deal":                  {Create: true, Read: true, Update: true},
		"offer":                 {Create: true, Read: true, Update: true},
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeAll,
}

// ShareCompanyEmployee links the employee to the company for the chosen employment period.
func ShareCompanyEmployee(t *testing.T, e *Env, company ids.CompanyID, contact ids.UUID, ended bool) {
	t.Helper()
	in := contacts.CreateRelationshipInput{
		Kind: "employment", CompanyID: &company, ContactID: new(ContactIDOf(contact)), Source: "manual",
	}
	if ended {
		in.StartedAt = new(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
		in.EndedAt = new(time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC))
	}
	if _, err := e.Contacts.CreateRelationship(e.Admin(), in); err != nil {
		t.Fatal(err)
	}
}

// EmployContact makes an open employment the primary one.
func EmployContact(t *testing.T, e *Env, contact, company ids.UUID, ended *time.Time) {
	t.Helper()
	contactID := ids.From[ids.ContactKind](contact)
	companyID := ids.From[ids.CompanyKind](company)
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind:             "employment",
		ContactID:        &contactID,
		CompanyID:        &companyID,
		IsCurrentPrimary: new(ended == nil),
		EndedAt:          ended,
		Source:           "manual",
	}); err != nil {
		t.Fatalf("seeding the employment edge: %v", err)
	}
}

// PipelineFixtureFor returns the first open stage the caller can see.
func PipelineFixtureFor(ctx context.Context, t *testing.T, store *deals.Store) (ids.PipelineID, ids.StageID) {
	t.Helper()
	pipeline, open, _ := recordfixture.PipelineStages(ctx, t, store)
	return pipeline, open
}
