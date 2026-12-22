// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package installseam names the installation values a module reads and the
// readers that answer them. It is a leaf: it imports the module that OWNS the
// settings and the modules that consume them, and nothing imports it back.
//
// It exists so there is ONE spelling of that wiring. Compose owns cross-module
// edges (ADR-0054), but the integration harness cannot reach compose — the
// harness is a non-test file in a package compose's own tests import, so the
// import is a cycle — and a second copy built by hand there is exactly the
// drift NewSettingsStore was extracted to prevent.
package installseam

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/briefmerge"
	"github.com/margince/margince/backend/internal/compose/editaccess"
	"github.com/margince/margince/backend/internal/compose/extensionprivacy"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/assignments"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/commissions"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/sweepreach"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Deals is the installation seam the deals module reads through.
func Deals() deals.Installation {
	return deals.Installation{
		ReconcileRequests: activities.ReconcileDealRequestsTx,
		Name:              identity.NameOf,
		// contacts owns `company` and its provenance sidecar, so the "has a
		// human confirmed what this installation is called" read lives there
		// and the edge is injected here.
		IssuerLegalName: contacts.ConfirmedIssuerLegalName,
		BaseCurrency:    identity.BaseCurrencyOf,
		Country:         installationCountry,
		KnownCountry: func(code string) (bool, error) {
			return contacts.IsAssignedCountry(code), nil
		},
		// identity owns teams and leads, so whose requests a caller manages is
		// read there and the edge is injected here.
		ManagerOwners: identity.ManagerOwnersTx,
		// identity owns the grants, so the carry onto a merge's survivor lives
		// there and the edge is injected here.
		CarryGrants: identity.CarryGrantsTx,
		// Each module that keeps rows about a deal moves its own onto a merge
		// survivor, so the deals module writes none of them.
		MoveDealRefs: []deals.MoveDealRefs{
			contacts.MoveDealRefsTx, contracts.MoveDealRefsTx, assignments.MoveDealRefsTx,
			activities.MoveDealRefsTx, dealrooms.MoveDealRefsTx, chatlinks.MoveDealRefsTx,
			commissions.MoveDealRefsTx, briefmerge.MoveDealRefsTx,
		},
		// The core modules' declared tables; the composition answers the
		// installed extensions' too.
		MergeReach: coreMergeReach,
		// The Value sort reads both ungated: a seat that may read deals may
		// order them, whatever its installation_settings grant.
		BaseCurrencyApplied: identity.BaseCurrencyAppliedTx,
		TimezoneApplied:     identity.TimezoneAppliedTx,
		// activities owns `activity`, so the stamp's write lives there and the
		// edge is injected here (ADR-0054).
		StampCorrespondence: activities.StampCorrespondenceForDeal,
		// contacts owns `partner`, so the "is this company a partner" read lives
		// there and the edge is injected here for the same reason.
		EnsurePartner: contacts.EnsureCompanyIsPartner,
		// projects owns `project`, so the attach check and the delivery advance
		// live there and the edges are injected here for the same reason.
		EnsureProjectAttachable: projects.EnsureAttachable,
		StartDeliveryForWonDeal: projects.StartDeliveryForWonDeal,
		// contracts owns `contract`, so the read of a deal's contracts lives
		// there. The edge is injected here for the same reason.
		EnsureContractsShareCompany: contracts.EnsureDealContractsShareCompany,
		// approvals owns the pending proposals that follow a deal to its new
		// owner, so the hand-over lives there and the edge is injected here.
		// An edit access request put to the previous owner closes with it.
		FollowOwner: followDealOwner,
		// contracts owns the contract row rule, which stage evidence asks
		// before it calls a cited contract openable.
		ContractVisible: contracts.VisibleClause,
		// contacts owns the legal entities, so which one an author works for
		// and what an offer prints about it are read there.
		AuthorEntity: contacts.UserLegalEntity,
		IssuerEntity: dealsIssuerEntity,
	}
}

// dealsIssuerEntity resolves the entity an offer names, the default entity
// for none, in the shape deals prints from.
func dealsIssuerEntity(ctx context.Context, tx pgx.Tx, id *ids.LegalEntityID) (deals.IssuerEntity, error) {
	var entityID ids.LegalEntityID
	if id != nil {
		entityID = *id
	} else {
		var err error
		if entityID, err = contacts.DefaultLegalEntity(ctx, tx); err != nil {
			return deals.IssuerEntity{}, err
		}
	}
	e, live, err := contacts.ResolveLegalEntity(ctx, tx, entityID)
	if err != nil {
		return deals.IssuerEntity{}, err
	}
	text := func(value *string) string {
		if value == nil {
			return ""
		}
		return *value
	}
	country := text(e.Country)
	if e.IsDefault {
		// The default entity's country is the installation's jurisdiction, the
		// one value data protection and retention read for it too.
		if country, err = installationCountry(ctx, tx); err != nil {
			return deals.IssuerEntity{}, err
		}
	}
	a := e.Address
	return deals.IssuerEntity{
		ID: e.ID, IsDefault: e.IsDefault, Live: live,
		DisplayName: e.DisplayName, LegalName: text(e.LegalName), Country: country,
		Address: deals.IssuerAddress{
			Line1: text(a.Line1), Line2: text(a.Line2), PostalCode: text(a.PostalCode),
			City: text(a.City), Region: text(a.Region),
		},
		VatID: text(e.VatID), RegisterCourt: text(e.RegisterCourt), RegisterNumber: text(e.RegisterNumber),
		BankAccountHolder: text(e.BankAccountHolder), IBAN: text(e.IBAN), BIC: text(e.BIC),
		LogoKey: text(e.LogoObjectKey), DefaultLanguage: text(e.DefaultLanguage),
	}, nil
}

// installationCountry is the installation's country in the lower-case spelling
// a tax rate's country takes.
func installationCountry(ctx context.Context, tx pgx.Tx) (string, error) {
	code, err := identity.CountryOf(ctx, tx)
	return strings.ToLower(string(code)), err
}

// ProjectDealLink answers the two halves of linking the deal a new project
// comes from. The check is what the approval preview and the create both run.
// The link runs that check, then the deal store's own update with its write
// check, attach check and audit row.
func ProjectDealLink(store *deals.Store) (projects.CheckDeal, projects.AttachDeal) {
	check := func(ctx context.Context, tx pgx.Tx, dealID ids.DealID, company ids.CompanyID, dealStatuses projects.DealStatuses) error {
		_, err := dealForNewProject(ctx, tx, store, dealID, company, dealStatuses)
		return err
	}
	attach := func(ctx context.Context, tx pgx.Tx, dealID ids.DealID, projectID ids.ProjectID, company ids.CompanyID, dealStatuses projects.DealStatuses) error {
		deal, err := dealForNewProject(ctx, tx, store, dealID, company, dealStatuses)
		if err != nil {
			return err
		}
		// The version read above, so a link made in between is not overwritten.
		err = store.ApplyDealUpdateTx(ctx, tx, dealID, deals.UpdateDealInput{ProjectID: &projectID, IfVersion: deal.Version}, deals.CustomColumns{})
		if _, mismatch := errors.AsType[*deals.DealProjectCompanyMismatchError](err); mismatch {
			return &projects.DealCompanyMismatchError{}
		}
		return auth.NameMissingReference("deal_id", err)
	}
	return check, attach
}

// dealForNewProject reads the deal and refuses it for the create. The caller
// must be able to write it, and it must be open or won (open only for an
// import), unlinked and on company.
func dealForNewProject(ctx context.Context, tx pgx.Tx, store *deals.Store, dealID ids.DealID, company ids.CompanyID, dealStatuses projects.DealStatuses) (crmcontracts.Deal, error) {
	deal, err := store.GetDealTx(ctx, tx, dealID, storekit.LiveOnly, deals.CustomColumns{})
	if err != nil {
		return deal, auth.NameMissingReference("deal_id", err)
	}
	if err := auth.EnsureWritable(ctx, tx, "deal", dealID.UUID); err != nil {
		return deal, err
	}
	if refusal := projects.RefuseDealForNewProject(string(deal.Status), deal.ProjectId != nil, deal.MaskedFields, dealStatuses); refusal != nil {
		return deal, refusal
	}
	// The database holds a deal with a project to the project's company, so a deal
	// with none cannot start one either.
	if deal.CompanyId == nil || ids.UUID(*deal.CompanyId) != company.UUID {
		return deal, &projects.DealCompanyMismatchError{}
	}
	return deal, nil
}

// followDealOwner hands the deal's proposals on and closes the edit access
// requests put to its previous owner.
func followDealOwner(ctx context.Context, tx pgx.Tx, dealID ids.UUID, from, to *ids.UUID) error {
	if err := approvals.FollowDealOwnerInTx(ctx, tx, dealID, from, to); err != nil {
		return err
	}
	return editaccess.FollowOwnerTx(ctx, tx, "deal", dealID, to)
}

// coreMergeReach is the reach the core modules declare, for a store built
// outside the composition.
var coreMergeReach = sync.OnceValues(func() (sweepreach.Set, error) {
	registry, err := extensionprivacy.Registry(nil)
	if err != nil {
		return sweepreach.Set{}, err
	}
	return registry.Reach(), nil
})
