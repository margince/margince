// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/recordmerge"
	"github.com/margince/margince/backend/internal/platform/sweepreach"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// The column names this module's lists order by, spelled once so a vocabulary
// entry and the clause reading it cannot drift apart.
const (
	listCreatedAtColumn = "created_at"
	listUpdatedAtColumn = "updated_at"
)

// whereSeed opens a list/read WHERE chain so every optional narrowing
// appends uniformly — the chain is never empty even when no filter applies.
const whereSeed = "1=1"

// liveRowsClause narrows a read to the rows nothing has archived. It lives
// beside the store every one of this module's reads runs through, because
// three of them append it — the offer-template list, the project read and the
// pipeline catalog — and a reader of any one should find it without knowing
// which record type happened to name it first.
const liveRowsClause = " AND archived_at IS NULL"

// Store owns this module's tables (data-seam ownership, ADR-0014 Am.1);
// every write rides the storekit audit+outbox shape in one transaction.
type Store struct {
	// db binds the workspace this store runs for (ADR-0091 §9 step 3).
	db *database.DB
	// catalog is the fieldcatalog seam (custom-field columns); nil means
	// no catalog is wired and every read/write runs core-columns-only.
	catalog storekit.FieldCatalog
	// clock is the "today" source for effective-dated writes (fx_rate);
	// injected so append-forward date validation is deterministic in tests.
	clock func() time.Time
	// installation resolves the values this module needs from the installation
	// itself (ADR-0090/A135). REQUIRED by the constructor: this module FREEZES
	// a conversion rate onto closed deals, so a store that only looked
	// constructed would write a basis it cannot take back.
	installation Installation

	// stampCorrespondence shields the correspondence a concluded deal turns
	// into a Handelsbrief. Injected, because deals may not import activities.
	stampCorrespondence StampCorrespondence

	// The project edges (projectseam.go), injected because deals may not import
	// the module that owns the project.
	ensureProjectAttachable EnsureProjectAttachable
	startDeliveryForWonDeal StartDeliveryForWonDeal

	// winChances and winChanceSQL are the installation's win chance reads; nil
	// keeps the stored probability.
	winChances   WinChanceReader
	winChanceSQL WinChanceSQL

	// followOwner hands pending proposals to a deal's new owner (ownerfollow.go).
	followOwner   FollowOwner
	managerOwners ManagerOwners
	// ownDomains, when bound, lets the stage-move check judge activity
	// evidence against the current own domains (WithOwnDomains).
	ownDomains OwnDomainReader

	// suggestionEffects are an accepted suggestion's writes outside this module.
	suggestionEffects SuggestionEffects
	// reviewDocs lists the documents a legal review pack carries.
	reviewDocs LegalReviewDocuments
	// reviewRecords lists the agreements and activity a review pack carries.
	reviewRecords LegalReviewRecords
	// reviewDesk tells the seats that answer a legal review that one waits.
	reviewDesk LegalReviewDesk
}

// InstallationValue resolves ONE installation-identity value inside a
// transaction the caller already holds. Compose supplies the real
// implementations: deals may not import the module that owns the settings, so
// the edge is injected rather than imported (ADR-0054).
type InstallationValue func(context.Context, pgx.Tx) (string, error)

// Installation is the set of them this module reads. A struct rather than
// positional parameters because the three are added to over time and a
// constructor with four bare functions in a row invites a swapped pair that
// still compiles — currency and zone are both strings.
type Installation struct {
	ReconcileRequests func(context.Context, pgx.Tx, ids.DealID, bool, time.Time) error
	// Name is the installation's own settings name — the fallback an offer
	// issues under while nobody has confirmed a legal one.
	Name InstallationValue
	// IssuerLegalName is the anchor company's legal name when a human has
	// confirmed it, and the empty string otherwise. `contacts` owns the company
	// and its provenance sidecar, so the read lives there and the edge is
	// injected here (ADR-0054).
	IssuerLegalName InstallationValue
	// BaseCurrency is the currency amounts are reported in and frozen against.
	BaseCurrency InstallationValue
	// Country is the installation's own country, lower case, empty when unset.
	// The first tax rate recorded for it classifies the rate card.
	Country InstallationValue
	// KnownCountry answers whether a code is an assigned ISO 3166-1 alpha-2
	// country. `contacts` owns the list.
	KnownCountry KnownCountry
	// BaseCurrencyApplied and TimezoneApplied answer the base currency and the
	// zone a "today" is computed in. They skip the installation_settings gate,
	// so counting days and ordering by value need no settings grant.
	BaseCurrencyApplied InstallationValue
	TimezoneApplied     InstallationValue
	// StampCorrespondence shields the correspondence a concluded deal turns
	// into a Handelsbrief (A165/ADR-0114). It rides here rather than on a
	// WithX setter because every construction site already passes this struct,
	// and a seam a caller can forget is one that silently stops shielding.
	StampCorrespondence StampCorrespondence
	// EnsureProjectAttachable refuses a project_id this caller may not write
	// to (projectseam.go). `projects` owns that table, so the edge is injected
	// here rather than read across the module boundary (ADR-0054).
	EnsureProjectAttachable EnsureProjectAttachable
	// StartDeliveryForWonDeal moves a won deal's project into delivery, in the
	// transaction that recorded the win (projectseam.go).
	StartDeliveryForWonDeal StartDeliveryForWonDeal
	// EnsurePartner refuses a partner_company_id that names a company with no
	// partner programme. `contacts` owns that table, so the edge is injected
	// here rather than read across the module boundary (ADR-0054).
	EnsurePartner EnsurePartner
	// EnsureContractsShareCompany refuses a company_id that the contracts
	// filed against this deal do not name (contractseam.go). `contracts` owns
	// that table, so the edge is injected here for the same reason.
	EnsureContractsShareCompany EnsureContractsShareCompany
	// FollowOwner hands a deal's pending proposals to its new owner, in the
	// transaction that reassigns it (ownerfollow.go).
	FollowOwner FollowOwner
	// ManagerOwners answers which owners the caller manages. `identity` owns
	// teams and leads, so the edge is injected here.
	ManagerOwners ManagerOwners
	// ContractVisible is the contracts module's row rule, which stage
	// evidence asks before it calls a cited contract openable.
	ContractVisible ContractVisibleClause
	// WinChances and WinChanceSQL read the one win chance of an open deal and
	// of every deal in a filter (winchance.go). Unset, a read keeps the stored
	// probability, which is what a store built outside the composition reads.
	WinChances   WinChanceReader
	WinChanceSQL WinChanceSQL
	// AuthorEntity and IssuerEntity answer which legal entity an offer is
	// issued by, and what it prints about it. `contacts` owns the entities.
	AuthorEntity AuthorEntity
	IssuerEntity IssuerEntityReader
	// CarryGrants moves the shares on a merged-away deal onto its survivor.
	// `identity` owns the grants, so the edge is injected here.
	CarryGrants CarryGrants
	// MoveDealRefs are the owning modules' seams that move their rows onto a
	// merge survivor: contacts, contracts, assignments, activities, dealrooms,
	// chatlinks, commissions and the briefs.
	MoveDealRefs []MoveDealRefs
	// MergeReach answers the tables the core modules and the installed
	// extensions declare as naming a deal, which a merge moves to the survivor.
	MergeReach MergeReach
}

// MergeReach answers the declared tables a deal merge relinks.
type MergeReach func() (sweepreach.Set, error)

// EnsurePartner answers whether a company may be named as a deal's
// partner, inside the caller's own transaction so the answer cannot go stale
// between the check and the write.
type EnsurePartner func(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) error

// NewStore binds the store to the pool every tenant query runs through, and
// to the seam that answers the installation's own values.
func NewStore(db *database.DB, inst Installation) *Store {
	inst = inst.orRefusing()
	return &Store{
		db: db, clock: time.Now, installation: inst,
		stampCorrespondence:     inst.StampCorrespondence,
		ensureProjectAttachable: inst.EnsureProjectAttachable,
		startDeliveryForWonDeal: inst.StartDeliveryForWonDeal,
		followOwner:             inst.FollowOwner,
		winChances:              inst.WinChances,
		winChanceSQL:            inst.WinChanceSQL,
		managerOwners:           inst.ManagerOwners,
	}
}

// orRefusing replaces any value the composition left unset with one that
// refuses. An un-injected seam fails CLOSED at the first operation that needs
// it rather than dereferencing nil inside an open transaction; the fields'
// docs call them required, and this is what makes that a check rather than a
// claim. A panic would say it sooner, but this module may not raise one (the
// craft gate's panic-in-domain rule).
func (i Installation) orRefusing() Installation {
	for name, f := range map[string]*InstallationValue{
		"Name": &i.Name, "BaseCurrency": &i.BaseCurrency,
		"IssuerLegalName": &i.IssuerLegalName, "BaseCurrencyApplied": &i.BaseCurrencyApplied,
		"TimezoneApplied": &i.TimezoneApplied, "Country": &i.Country,
	} {
		if *f == nil {
			*f = refusing(name)
		}
	}
	if i.StampCorrespondence == nil {
		i.StampCorrespondence = refusingStamp()
	}
	if i.EnsureProjectAttachable == nil {
		i.EnsureProjectAttachable = refusingEnsureProjectAttachable()
	}
	if i.StartDeliveryForWonDeal == nil {
		i.StartDeliveryForWonDeal = refusingStartDelivery()
	}
	if i.ReconcileRequests == nil {
		i.ReconcileRequests = func(context.Context, pgx.Tx, ids.DealID, bool, time.Time) error {
			return errors.New("deals: inject ReconcileRequests through installseam.Deals()")
		}
	}
	if i.MergeReach == nil {
		i.MergeReach = func() (sweepreach.Set, error) {
			return sweepreach.Set{}, errors.New("deals: the installation MergeReach seam was not injected; " +
				"construct this store with installseam.Deals(), which binds the declared tables a merge moves")
		}
	}
	if i.EnsurePartner == nil {
		i.EnsurePartner = refusingEnsurePartner()
	}
	if i.EnsureContractsShareCompany == nil {
		i.EnsureContractsShareCompany = refusingEnsureContractsShareCompany()
	}
	if i.FollowOwner == nil {
		i.FollowOwner = refusingFollowOwner()
	}
	if i.ContractVisible == nil {
		i.ContractVisible = refusingContractVisible()
	}
	if i.ManagerOwners == nil {
		i.ManagerOwners = func(context.Context, pgx.Tx, []ids.UUID, *ids.UUID) (map[ids.UUID]bool, error) {
			return nil, errEntitySeamUnwired("ManagerOwners")
		}
	}
	if i.KnownCountry == nil {
		i.KnownCountry = func(string) (bool, error) {
			return false, errEntitySeamUnwired("KnownCountry")
		}
	}
	if i.AuthorEntity == nil {
		i.AuthorEntity = func(context.Context, pgx.Tx, ids.UserID) (ids.LegalEntityID, error) {
			return ids.LegalEntityID{}, errEntitySeamUnwired("AuthorEntity")
		}
	}
	if i.IssuerEntity == nil {
		i.IssuerEntity = func(context.Context, pgx.Tx, *ids.LegalEntityID) (IssuerEntity, error) {
			return IssuerEntity{}, errEntitySeamUnwired("IssuerEntity")
		}
	}
	if len(i.MoveDealRefs) == 0 {
		i.MoveDealRefs = []MoveDealRefs{func(context.Context, pgx.Tx, ids.UUID, ids.UUID) ([]recordmerge.Moved, error) {
			return nil, errEntitySeamUnwired("MoveDealRefs")
		}}
	}
	if i.CarryGrants == nil {
		i.CarryGrants = func(context.Context, pgx.Tx, string, ids.UUID, ids.UUID) error {
			return errEntitySeamUnwired("CarryGrants")
		}
	}
	return i
}

// refusingEnsurePartner is what an un-injected partner check becomes: it
// refuses every attribution rather than admitting every one. A seam that failed
// OPEN here would silently restore the hole it exists to close.
func refusingEnsurePartner() EnsurePartner {
	return func(context.Context, pgx.Tx, ids.CompanyID) error {
		return errors.New("deals: the EnsurePartner seam was not injected; " +
			"construct this store with installseam.Deals(), which binds contacts's " +
			"EnsureCompanyIsPartner")
	}
}

func refusing(field string) InstallationValue {
	return func(context.Context, pgx.Tx) (string, error) {
		return "", errors.New("deals: the installation " + field + " seam was not injected; " +
			"construct this store with installseam.Deals(), which binds identity's " +
			"NameOf/BaseCurrencyOf/TimezoneAppliedTx and contacts's ConfirmedIssuerLegalName")
	}
}

// WithOwnDomains binds the own-domain reader the stage-move check judges an
// activity's author with, so a card is held to the domains as they stand.
func (s *Store) WithOwnDomains(own OwnDomainReader) *Store {
	s.ownDomains = own
	return s
}

// SetClock sets the clock on this store itself and returns it for chaining.
func (s *Store) SetClock(clock func() time.Time) *Store {
	s.clock = clock
	return s
}

// WithFieldCatalog wires the workspace custom-field catalog in
// (compose injects modules/customfields' Service here — ADR-0054: a
// module never imports a sibling), making active cf_* columns
// participate in deal reads and writes.
func (s *Store) WithFieldCatalog(catalog storekit.FieldCatalog) *Store {
	s.catalog = catalog
	return s
}

// activeColumnsIn answers the workspace's active custom columns for the deal
// object. It reads on the transaction the store's entry point opened, so no
// second connection is taken. A store without a wired catalog answers empty.
func (s *Store) activeColumnsIn(ctx context.Context, tx pgx.Tx) ([]fieldcatalog.Column, error) {
	if s.catalog == nil {
		return nil, nil
	}
	return s.catalog.ActiveColumnsIn(ctx, tx, dealTable)
}

// CustomColumns is the catalog's answer, carried from a caller that had to
// fetch it before it opened its transaction to the seam that runs inside that
// transaction.
//
// The columns are unexported deliberately. They become quoted identifiers in a
// SELECT list and in an UPDATE's SET clause (storekit's customcolumns
// helpers), so a caller able to name its own would be able to widen a read to
// any column of the same table, or to write a core column past the typed input
// this store validates — `fx_rate_to_base` reached through the custom-field
// patch would bypass every money invariant beside it. Only this package can
// populate one, so that is unrepresentable rather than forbidden by comment.
// The zero value is the honest empty answer: core columns only.
type CustomColumns struct {
	cols []fieldcatalog.Column
}

// ErrCustomFieldsNeedTheStoresOwnTransaction refuses custom-field values on a
// caller-opened create whose caller read no catalog.
//
// The catalog is read in a transaction of its own, so only the caller can read
// it, before it opens the write. A create that dropped the values instead would
// come back created and missing what the caller sent, with nothing saying why.
var ErrCustomFieldsNeedTheStoresOwnTransaction = errors.New(
	"deals: a caller-opened create carrying custom fields needs the active columns its caller read before opening the transaction")

// ActiveDealColumns is the caller-side half of UpdateDealTx and CreateDealTx.
// A caller that opens the transaction itself does this read before opening it,
// because its catalog read takes a connection of its own.
//
// Unlike contacts's twin it takes no grant of its own. Its one caller, the
// extraction accept-write, has already taken deal:update before the write.
func (s *Store) ActiveDealColumns(ctx context.Context) (CustomColumns, error) {
	if s.catalog == nil {
		return CustomColumns{}, nil
	}
	cols, err := s.catalog.ActiveColumns(ctx, dealTable)
	if err != nil {
		return CustomColumns{}, err
	}
	return CustomColumns{cols: cols}, nil
}

// DealColumnsFrom is ActiveDealColumns through a catalog the caller bound to the
// transaction it already holds, so reading it takes no second connection.
func DealColumnsFrom(ctx context.Context, catalog fieldcatalog.Reader) (CustomColumns, error) {
	cols, err := catalog.ActiveColumns(ctx, dealTable)
	if err != nil {
		return CustomColumns{}, err
	}
	return CustomColumns{cols: cols}, nil
}

// Tx opens the transaction every read and write in this module runs inside,
// bound to the workspace the store holds. Exported because storekit's list
// helper takes the opener rather than a database handle of its own.
func (s *Store) Tx(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.db.Tx(ctx, fn)
}

func uuidPtr(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	converted := openapi_types.UUID(*id)
	return &converted
}
