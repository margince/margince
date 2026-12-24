// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Creating a deal: the store-opened entry point (CreateDeal), the
// caller-opened one (CreateDealTx, for a caller whose own write must land with
// the deal or not at all), the validation both settle before any transaction
// opens, and the transactional body they share. Split from deal.go to keep
// each file one concept under the 500-LOC cap; the update half lives in
// deal_update.go.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// CreateDealInput is one deal birth: the record's own fields plus the pipeline
// placement it is born on. CustomFields carries the request body's extra
// top-level keys.
type CreateDealInput struct {
	Name        string
	AmountMinor *int64
	// ReferencesFromRequest says the caller typed the ids this deal points at,
	// so a miss is refused naming the field. A writer that derives them (a
	// stored suggestion, a lead, an import row) leaves it false.
	ReferencesFromRequest bool
	// ExpectedArrMinor is the recurring half of the price, in the same
	// currency as AmountMinor.
	ExpectedArrMinor *int64
	Currency         *string
	PipelineID       ids.PipelineID
	StageID          ids.StageID
	CompanyID        *ids.CompanyID
	// PartnerCompanyID and PartnerAttribution are the one fact the
	// schema stores as one: the deal_partner_attribution_pairing CHECK
	// rejects either half alone, so birthAttribution below settles them
	// together rather than letting a half-filled pair reach the insert.
	PartnerCompanyID   *ids.CompanyID
	PartnerAttribution *string
	ProjectID          *ids.ProjectID
	OwnerID            *ids.UserID
	// OwnerExact states that OwnerID — nil included — IS the decided owner,
	// so the actor fallback below must not run. The lead-qualify seam sets
	// it: the deal inherits the LEAD's owner, and an unassigned lead
	// qualifies into an unassigned deal rather than one silently owned by
	// whoever clicked Qualify.
	OwnerExact    bool
	ExpectedClose *time.Time
	WorkStartsOn  *time.Time
	// CloseDateProvisional marks ExpectedClose as a machine's proposal that no
	// human has confirmed; it is what the nightly close-date pass may move.
	CloseDateProvisional bool
	Source               string
	// SourceSystem names the system an import took this deal from; nil for
	// one created here, which is what makes it unattributable.
	SourceSystem *string
	// SourceID is this deal's id in SourceSystem; the pair is unique.
	SourceID *string
	// Author is who wrote it in the system it came from; zero when unknown.
	Author storekit.SourceAuthorInput
	// Description is the human-authored brief. Distinct from the GENERATED
	// deal briefing: no assembler writes this one.
	Description *string
	// CommercialMotion, Priority and AcquisitionSource are the deal's
	// commercial context. All three are optional and born null — priority
	// in particular is never defaulted from amount, score or stage, because
	// a value nobody chose reads exactly like one somebody did.
	CommercialMotion  *string
	Priority          *string
	AcquisitionSource *string
	// CustomFields carries the request body's cf_* keys. A key no active catalog
	// column takes is refused (storekit.CheckCustomValues).
	CustomFields map[string]any
	// auditEvidence rides into the create's audit row. Margince opening a deal
	// sets it, so the receipt can say why.
	auditEvidence map[string]any
}

// CreateDeal inserts the deal, its first stage-history row, the audit row and
// the outbox event inside the store's own transaction — the ordinary CRUD
// entry point (Handlers→Store). Use CreateDealTx when the write must share a
// caller-opened transaction.
const (
	capturedByField   = "captured_by"
	workStartsOnField = "work_starts_on"
)

// CreateDeal stores a new deal in its own transaction, with its audit row and event.
func (s *Store) CreateDeal(ctx context.Context, in CreateDealInput) (commonapi.Deal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionCreate); err != nil {
		return commonapi.Deal{}, err
	}
	born, err := s.readyDealCreate(ctx, in)
	if err != nil {
		return commonapi.Deal{}, err
	}

	var out commonapi.Deal
	err = s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		out, err = s.createDealInTx(ctx, tx, in, born, active)
		return err
	})
	return out, err
}

// CreateDealTx is CreateDeal for a caller that already opened a transaction —
// one whose own write must land with this deal or not at all. Same gates in
// the same order; only the transaction is borrowed.
//
// Custom fields ride on the columns the caller read before it opened the
// transaction (ActiveDealColumns); with none, they are refused, never dropped.
func (s *Store) CreateDealTx(ctx context.Context, tx pgx.Tx, in CreateDealInput, cols CustomColumns) (commonapi.Deal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionCreate); err != nil {
		return commonapi.Deal{}, err
	}
	if len(in.CustomFields) > 0 && len(cols.cols) == 0 {
		return commonapi.Deal{}, ErrCustomFieldsNeedTheStoresOwnTransaction
	}
	born, err := s.readyDealCreate(ctx, in)
	if err != nil {
		return commonapi.Deal{}, err
	}
	return s.createDealInTx(ctx, tx, in, born, cols.cols)
}

// bornDeal is what a create settles before any transaction opens: who is
// stamped as having captured the row, and what it claims about the partner it
// names. Both travel to createDealInTx as decided values, so the insert has
// nothing left to resolve and no half-settled pair can reach the pairing CHECK.
type bornDeal struct {
	by string
	// attribution is nil exactly when the deal names no partner — the pair the
	// deal_partner_attribution_pairing CHECK admits populated together or not
	// at all.
	attribution *string
	// pastCloseAllowed lets an imported deal that is born into history keep
	// the close date its source recorded. Only ImportDealTx sets it, and only
	// when the deal is about to be closed in the same transaction.
	pastCloseAllowed bool
}

// readyDealCreate runs what a create settles BEFORE any transaction opens —
// the captured-by resolution, the money-pair invariant and the partner pair.
// Both entry points call it, so neither can drift from the other's validation.
func (s *Store) readyDealCreate(ctx context.Context, in CreateDealInput) (bornDeal, error) {
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return bornDeal{}, err
	}
	if err := dealNameWithin(in.Name); err != nil {
		return bornDeal{}, err
	}
	if err := dealDescriptionWithin(in.Description); err != nil {
		return bornDeal{}, err
	}
	// The money pair holds from birth (data-model §6): a deal with an
	// amount and no currency would silently skip the FX freeze at close
	// and trip the deal_closed_fx CHECK far from the cause. moneyPairError is
	// the same rule the update path applies, so a row cannot be born in a
	// state no edit could have reached.
	if err := moneyPairError(in.AmountMinor, in.ExpectedArrMinor, in.Currency); err != nil {
		return bornDeal{}, err
	}
	if in.Currency != nil {
		if err := values.RequireAssignableCurrency(*in.Currency); err != nil {
			return bornDeal{}, err
		}
	}
	if err := amountSetError(in.AmountMinor); err != nil {
		return bornDeal{}, err
	}
	attribution, err := birthAttribution(in)
	if err != nil {
		return bornDeal{}, err
	}
	return bornDeal{by: by, attribution: attribution}, nil
}

// birthAttribution settles what a newborn deal claims about the partner it
// names, refusing what it may not claim, under the same rules the update path
// holds one file over in applyPartnerAttributionPatch.
//
// The vocabulary is closed. An attribution naming no partner is refused rather
// than defaulted: there is nobody to attribute it to, and inventing a partner
// is worse than saying no. Naming a partner without an attribution means
// "sourced" — what the link meant for every row written before the column
// existed, so an older caller and a newer one say the same thing.
//
// A deal naming no partner carries no attribution, which is what the
// deal_partner_attribution_pairing CHECK requires: the columns are populated
// together or not at all. Settling this before any transaction opens is what
// earns the caller "you left out the partner" instead of a constraint
// violation from the database.
//
// The vocabulary is checked before the pairing, in that order, because the
// update path checks it in that order — the same body must earn the same
// refusal whichever verb carried it.
func birthAttribution(in CreateDealInput) (*string, error) {
	if in.PartnerAttribution != nil {
		if err := validPartnerAttribution(*in.PartnerAttribution); err != nil {
			return nil, err
		}
	}
	if in.PartnerCompanyID == nil {
		if in.PartnerAttribution == nil {
			return nil, nil //nolint:nilnil // both halves empty IS the settled answer for a deal naming no partner — the pairing CHECK admits the pair populated together or not at all, and a sentinel here would be an error the caller must discard.
		}
		return nil, &PartnerAttributionUnpairedError{}
	}
	if in.PartnerAttribution != nil {
		return in.PartnerAttribution, nil
	}
	sourced := attributionSourced
	return &sourced, nil
}

// ensureBirthLinksVisible holds every row-scoped record a newborn deal points
// at to the caller's own row scope.
//
// An FK argument that names a row-scoped business record is a read of that
// record: embedding company_id into a deal the caller will read back
// discloses the link, so the target must be visible under the caller's row
// scope — not merely same-workspace, which the composite FK already enforces.
// The partner link is the same kind of disclosure and carries the same gate.
//
// Owner references point at app_user, which carries no row scope: any workspace
// member may be an owner, so the FK check alone governs them.
func ensureBirthLinksVisible(ctx context.Context, tx pgx.Tx, in CreateDealInput,
	ensureProjectAttachable EnsureProjectAttachable,
) error {
	// A link the deal does not name is not a read, so it is left out rather
	// than checked as a zero id.
	var links []recordLink
	if in.CompanyID != nil {
		links = append(links, recordLink{fieldCompanyID, linkEntityCompany, in.CompanyID.UUID})
	}
	if in.PartnerCompanyID != nil {
		links = append(links, recordLink{fieldPartnerCompanyID, linkEntityCompany, in.PartnerCompanyID.UUID})
	}
	for _, link := range links {
		err := auth.EnsureLinkTarget(ctx, tx, link.entity, link.id)
		if in.ReferencesFromRequest {
			err = auth.NameMissingReference(link.field, err)
		}
		if err != nil {
			return err
		}
	}
	// The project pointer is held to a higher bar than the rest: winning this
	// deal advances the project's phase without re-checking the caller's
	// authority over it, so attaching is where that authority is proven.
	// ensureProjectAttachable says the whole reasoning.
	if in.ProjectID != nil {
		if err := ensureProjectAttachable(ctx, tx, in.ProjectID.UUID); err != nil {
			if in.ReferencesFromRequest {
				err = auth.NameMissingReference("project_id", err)
			}
			return err
		}
	}
	return nil
}

// recordLink is one row-scoped record a deal points at: the body field that
// carried the id, and the entity the visibility gate knows it as.
type recordLink struct {
	field  string
	entity string
	id     ids.UUID
}

// The entities a deal's birth links point at, as the visibility gate names
// them. Both the customer and the partner are companies.
const (
	linkEntityCompany = "company"
	linkEntityProject = "project"
)

// The body fields a refusal names for those links.
const (
	fieldCompanyID        = "company_id"
	fieldPartnerCompanyID = "partner_company_id"
)

// clearedForBirth runs every gate a newborn deal must pass and answers the
// input with its owner settled. They are one step because they share a
// moment: each reads the transaction and none of them writes, so a gate that
// slipped past the insert would be refusing a row that already exists.
func (s *Store) clearedForBirth(ctx context.Context, tx pgx.Tx, in CreateDealInput, pastCloseAllowed bool) (CreateDealInput, error) {
	return s.clearedForBirthWithOwner(ctx, tx, in, pastCloseAllowed, storekit.OwnerOrActor(ctx))
}

func (s *Store) clearedForBirthWithOwner(ctx context.Context, tx pgx.Tx, in CreateDealInput, pastCloseAllowed bool, fallback *ids.UserID) (CreateDealInput, error) {
	if err := provenance.AdmitRecordSource(in.Source); err != nil {
		return in, err
	}
	// A decided owner arrives already settled: the qualify seam carries the
	// LEAD's owner over rather than assigning one, and the suggestion seam
	// asks auth.EnsureAssignee itself before it decides.
	if !in.OwnerExact {
		owner, err := storekit.NewRecordOwnerWithDefault(ctx, tx, in.OwnerID, fallback)
		if err != nil {
			return in, err
		}
		in.OwnerID = owner
	}

	if err := ensureOpenBirthStage(ctx, tx, in.StageID, in.PipelineID, in.ReferencesFromRequest); err != nil {
		return in, err
	}
	if err := refuseBirthPastLegalGate(ctx, tx, in.StageID); err != nil {
		return in, err
	}

	// INV-CLOSE-PAST (formulas §11): deals are born open, and an open
	// deal never claims a past close date — reject at source rather
	// than let the nightly corrector inherit a knowingly-invalid row.
	if !pastCloseAllowed {
		if err := s.rejectPastCloseDate(ctx, tx, in.ExpectedClose); err != nil {
			return in, err
		}
	}
	if err := storekit.RefuseUnknownSeat(ctx, tx, in.Author); err != nil {
		return in, err
	}

	if err := ensureBirthLinksVisible(ctx, tx, in, s.ensureProjectAttachable); err != nil {
		return in, err
	}

	// A newborn deal has no current source, so every named key is a NEW
	// assignment and a retired one is refused. The insert's FK would catch an
	// unknown key, but not a retired one — the row exists, it is simply no
	// longer a choice.
	if in.AcquisitionSource != nil {
		if err := ensureAssignableAcquisitionSource(ctx, tx, *in.AcquisitionSource, nil); err != nil {
			return in, err
		}
	}
	// Visible is not enough for the partner: it must actually BE one, or the
	// deal reads as credited and can never earn anything (the accrual prices
	// from the partner row's margin tier).
	if in.PartnerCompanyID != nil {
		if err := s.installation.EnsurePartner(ctx, tx, *in.PartnerCompanyID); err != nil {
			return in, err
		}
	}
	return in, nil
}

// createDealInTx clears the birth gates, inserts the deal with its first
// stage-history row, and runs the write shape — all inside the caller's
// transaction.
func (s *Store) createDealInTx(ctx context.Context, tx pgx.Tx, in CreateDealInput, born bornDeal, active []fieldcatalog.Column) (commonapi.Deal, error) {
	in, err := s.clearedForBirth(ctx, tx, in, born.pastCloseAllowed)
	if err != nil {
		return commonapi.Deal{}, err
	}

	if err := checkPipelineScope(in.PipelineID, active, in.CustomFields); err != nil {
		return commonapi.Deal{}, err
	}

	id := ids.New[ids.DealKind]()
	columns, holders, base := columnValues(
		columnValue{"id", id}, columnValue{dealNameColumn, in.Name}, columnValue{amountField, in.AmountMinor}, columnValue{currencyField, in.Currency},
		columnValue{pipelineIDColumn, in.PipelineID}, columnValue{stageIDColumn, in.StageID}, columnValue{fieldCompanyID, in.CompanyID},
		columnValue{fieldPartnerCompanyID, in.PartnerCompanyID}, columnValue{partnerAttributionField, born.attribution},
		columnValue{filterProjectID, in.ProjectID}, columnValue{filterOwnerID, in.OwnerID}, columnValue{closeDateField, in.ExpectedClose},
		columnValue{sourceColumn, in.Source}, columnValue{capturedByField, born.by}, columnValue{descriptionColumn, in.Description},
		columnValue{filterCommercialMotion, in.CommercialMotion}, columnValue{filterPriority, in.Priority}, columnValue{acquisitionSourceField, in.AcquisitionSource},
		columnValue{arrField, in.ExpectedArrMinor}, columnValue{filterSourceSystem, in.SourceSystem}, columnValue{provisionalField, in.CloseDateProvisional},
		columnValue{workStartsOnField, in.WorkStartsOn},
	)
	provenanceCols, provenanceHolders, base := storekit.ProvenanceInsertFragments(in.SourceID, in.Author, base)
	cfCols, cfHolders, args, err := storekit.InsertFragmentsIn(ctx, tx, active, in.CustomFields, base)
	if err != nil {
		return commonapi.Deal{}, err
	}
	err = storekit.ExecSourceInsert(ctx, tx, dealTable,
		`INSERT INTO deal (`+columns+provenanceCols+cfCols+`) VALUES (`+holders+provenanceHolders+cfHolders+`)`,
		args)
	if err != nil {
		// Covers the remaining FKs (pipeline, owner); the stage/pipeline
		// pairing and the company target were pre-checked above.
		if constraint, ok := storekit.CheckViolation(err); ok && constraint == dealProjectSameCompanyConstraint {
			return commonapi.Deal{}, &DealProjectCompanyMismatchError{}
		}
		// The acquisition-source FK names a key the catalog does not hold.
		// Told apart from the record FKs below because the caller's fix is
		// different: a bad source is a field to correct, not a missing deal.
		if constraint, ok := storekit.ForeignKeyViolation(err); ok &&
			constraint == dealAcquisitionSourceConstraint {
			return commonapi.Deal{}, &UnknownAcquisitionSourceError{}
		}
		if storekit.IsForeignKeyViolation(err) {
			return commonapi.Deal{}, apperrors.ErrNotFound
		}
		return commonapi.Deal{}, fmt.Errorf("insert deal: %w", err)
	}

	if _, err := s.recordStageHistory(ctx, tx, stageHistoryInput{
		DealID: id, ToStageID: in.StageID, ChangedBy: born.by, OwnerID: uuidOfFilter(in.OwnerID), PipelineID: in.PipelineID.UUID,
		Amount: in.AmountMinor, Currency: in.Currency,
	}); err != nil {
		return commonapi.Deal{}, err
	}

	imported, importRun := storekit.ImportMark(ctx)
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "create", "deal", id.UUID, nil, map[string]any{dealNameColumn: in.Name}, in.auditEvidence)
	if err != nil {
		return commonapi.Deal{}, fmt.Errorf("audit deal create: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventDealCreated{Name: in.Name, Imported: imported, ImportRunId: importRun}); err != nil {
		return commonapi.Deal{}, fmt.Errorf("emit deal.created: %w", err)
	}
	out, err := s.readDealStamped(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return commonapi.Deal{}, fmt.Errorf("read created deal: %w", err)
	}
	return out, nil
}
