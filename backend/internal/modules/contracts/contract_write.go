// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contracts

// The contract write paths: create, patch, archive.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contractsapi "github.com/margince/margince/backend/internal/contracts/contracts"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// CreateContractInput is one agreement as a human recorded it. Status is
// absent by design: an agreement is born a draft and leaves that state only
// through an asserted transition.
type CreateContractInput struct {
	CompanyID      ids.CompanyID
	DealID         *ids.DealID
	ProjectID      *ids.ProjectID
	ContractNumber *string
	Title          string
	ValueMinor     *int64
	// ArrMinor is the recurring half of the agreement's worth, in the same
	// currency as ValueMinor.
	ArrMinor         *int64
	Currency         *string
	ValueBasis       string
	StartsOn         *time.Time
	EndsOn           *time.Time
	RenewalOn        *time.Time
	AutoRenew        bool
	NoticePeriodDays *int
	PaymentTermDays  *int
	// CustomFields are the cf_* values a create carries, as the wire sent them.
	CustomFields map[string]any
	SignedOn     *time.Time
	Source       string
}

// CreateContract records an agreement.
func (s *Store) CreateContract(ctx context.Context, in CreateContractInput) (commonapi.Contract, error) {
	if err := auth.Require(ctx, contractObject, principal.ActionCreate); err != nil {
		return commonapi.Contract{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return commonapi.Contract{}, err
	}

	var out commonapi.Contract
	err = s.tx(ctx, func(tx pgx.Tx) error {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		today, err := s.today(ctx, tx)
		if err != nil {
			return err
		}
		out, err = createContractTx(ctx, tx, in, by, today, active, true)
		return err
	})
	return out, err
}

func createContractTx(ctx context.Context, tx pgx.Tx, in CreateContractInput, by string, asOf time.Time, active []fieldcatalog.Column, fromRequest bool) (commonapi.Contract, error) {
	if in.Currency != nil {
		if err := values.RequireAssignableCurrency(*in.Currency); err != nil {
			return commonapi.Contract{}, err
		}
	}
	// Naming the counterparty is a read of it, and naming a deal is a read of
	// that deal — both are client-supplied references to row-scoped records, so
	// a caller may not hang an agreement off something it cannot see.
	// Deal edits lock the deal before refreshing its company, so references use that order too.
	if err := ensureLinksVisible(ctx, tx, fromRequest, dealRef(in.DealID), projectRef(in.ProjectID)); err != nil {
		return commonapi.Contract{}, err
	}
	companyProbe := auth.EnsureLinkTarget(ctx, tx, companyTable, in.CompanyID.UUID)
	if fromRequest {
		companyProbe = auth.NameMissingReference("company_id", companyProbe)
	}
	if companyProbe != nil {
		return commonapi.Contract{}, companyProbe
	}
	if err := ensureLinksShareCompany(ctx, tx, in.CompanyID.UUID,
		dealRef(in.DealID), projectRef(in.ProjectID)); err != nil {
		return commonapi.Contract{}, err
	}

	id := ids.New[ids.ContractKind]()
	cfCols, cfHolders, args, err := storekit.InsertFragmentsIn(ctx, tx, active, in.CustomFields, []any{
		id, in.CompanyID, in.DealID, in.ProjectID, in.ContractNumber, in.Title,
		in.ValueMinor, in.Currency, in.ValueBasis, in.StartsOn, in.EndsOn, in.RenewalOn,
		in.AutoRenew, in.NoticePeriodDays, in.PaymentTermDays, in.SignedOn, in.Source, by,
		in.ArrMinor,
	})
	if err != nil {
		return commonapi.Contract{}, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO contract (id, company_id, deal_id, project_id, contract_number, title,
		                       value_minor, currency, value_basis, starts_on, ends_on, renewal_on,
		                       auto_renew, notice_period_days, payment_term_days, signed_on,
		                       source, captured_by, arr_minor`+cfCols+`)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18,
		         $19`+cfHolders+`)`,
		args...)
	if err != nil {
		if storekit.IsForeignKeyViolation(err) {
			return commonapi.Contract{}, apperrors.ErrNotFound
		}
		if constraint, ok := storekit.CheckViolation(err); ok {
			return commonapi.Contract{}, contractCheckError(constraint)
		}
		return commonapi.Contract{}, fmt.Errorf("insert contract: %w", err)
	}

	auditID, err := storekit.Audit(ctx, tx, "create", contractObject, id.UUID, nil,
		map[string]any{"title": in.Title, "company_id": in.CompanyID.UUID})
	if err != nil {
		return commonapi.Contract{}, fmt.Errorf("audit contract create: %w", err)
	}
	created := eventsapi.PublicEventContractCreated{
		Title:          in.Title,
		CompanyId:      openapi_types.UUID(in.CompanyID.UUID),
		Status:         StatusDraft,
		ValueBasis:     in.ValueBasis,
		ContractNumber: in.ContractNumber,
	}
	if in.DealID != nil {
		dealID := openapi_types.UUID(in.DealID.UUID)
		created.DealId = &dealID
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, created); err != nil {
		return commonapi.Contract{}, fmt.Errorf("emit contract.created: %w", err)
	}
	return readContractForCaller(ctx, tx, id, asOf, active)
}

// UpdateContract applies a partial patch. Status is absent by design: it moves
// through ChangeStatus, so a correction to a term can never silently activate
// an agreement.
func (s *Store) UpdateContract(ctx context.Context, id ids.ContractID, in contractsapi.UpdateContractRequest, cleared []string, ifVersion *int64) (commonapi.Contract, error) {
	if err := auth.Require(ctx, contractObject, principal.ActionUpdate); err != nil {
		return commonapi.Contract{}, err
	}

	var out commonapi.Contract
	err := s.tx(ctx, func(tx pgx.Tx) error {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		today, err := s.today(ctx, tx)
		if err != nil {
			return err
		}
		// The patch is a write, so the row must first be visible as a read —
		// otherwise a caller learns a contract exists by patching it.
		existing, err := writableContract(ctx, tx, id, today)
		if err != nil {
			return err
		}
		if err := auth.RefuseArchived(ctx, tx, contractTable, id.UUID); err != nil {
			return err
		}
		// Naming a deal or a project is a read of it, on a PATCH exactly as on a
		// create. Without this a caller re-points a contract at a record it
		// cannot see — and because the company arm of the visibility
		// predicate enforces capture privacy while the deal arm does not,
		// moving the anchor would strip that boundary from the row for good.
		if err := ensureLinksVisible(ctx, tx, true, uuidRef(dealTable, in.DealId), uuidRef(projectTable, in.ProjectId)); err != nil {
			return err
		}
		if err := refuseContractPatchConflicts(ctx, tx, existing, in); err != nil {
			return err
		}
		patch, err := contractPatch(existing, in, cleared)
		if err != nil {
			return err
		}
		// The cf_* values travel in the request's extension bag, so they are
		// patched from it rather than from a named field. Without this a PATCH
		// carrying custom fields succeeds and changes nothing.
		// A stale version answers 409 before a refused custom field answers 422.
		if err := storekit.EnsureIfMatch(ctx, tx, contractTable, id.UUID, ifVersion); err != nil {
			return err
		}
		if err := storekit.SetCustomFieldPatchIn(ctx, tx, patch, active, in.AdditionalProperties, existing.AdditionalProperties); err != nil {
			return err
		}
		if patch.Empty() {
			err = storekit.EnsureIfMatch(ctx, tx, contractTable, id.UUID, ifVersion)
		} else {
			err = applyContractUpdate(ctx, tx, id, patch, ifVersion, storekit.LiveOnly, "contract update")
		}
		if err != nil {
			return err
		}
		// An unchanged row is re-read too, with the catalog: `existing` was read
		// without custom columns, so answering with it would drop every custom value.
		out, err = readContractForCaller(ctx, tx, id, today, active)
		return err
	})
	return out, err
}

// refuseContractPatchConflicts refuses a patch that links a record of another
// company, or changes the currency in a way that silently reprices the contract.
func refuseContractPatchConflicts(ctx context.Context, tx pgx.Tx, existing commonapi.Contract, in contractsapi.UpdateContractRequest) error {
	anchor, err := anchorOf(existing)
	if err != nil {
		return err
	}
	if err := ensureLinksShareCompany(ctx, tx, anchor,
		uuidRef(dealTable, in.DealId), uuidRef(projectTable, in.ProjectId)); err != nil {
		return err
	}
	if in.Currency != nil && (existing.Currency == nil || *existing.Currency != *in.Currency) {
		if err := values.RequireAssignableCurrency(*in.Currency); err != nil {
			return err
		}
	}
	if err := refuseARedenominatedDraft(existing, in); err != nil {
		return err
	}
	return refuseRepricingAFrozenContract(existing, in)
}

// applyContractUpdate is the update write shape: guard the patch, audit it,
// emit contract.updated, and leave the row read to the caller. `what` names the
// change for an operator reading a failure — which of the four steps broke, and
// on which verb.
//
// It authorizes NOTHING. Every caller runs auth.Require for the action and
// resolves the row through writableContract, which is what carries the row
// scope; this is handed a patch and a row that were both already permitted.
//
// And it PUBLISHES the patch's after-image, whole, as contract.updated's
// changed_fields — which is `additionalProperties: true` on the public webhook
// contract. Both obligations are invisible from in here, and a shared write
// seam is exactly the thing a later caller reaches for directly: a patch built
// over custom-field columns would put their values in front of external
// subscribers with nothing at the call site saying so.
func applyContractUpdate(ctx context.Context, tx pgx.Tx, id ids.ContractID,
	patch *storekit.Patch, ifVersion *int64, archived storekit.ArchivedFilter, what string,
) error {
	if err := patch.ApplyGuardedIn(ctx, tx, contractTable, id.UUID, ifVersion, archived); err != nil {
		if constraint, ok := storekit.CheckViolation(err); ok {
			return contractCheckError(constraint)
		}
		return fmt.Errorf("write %s: %w", what, err)
	}
	auditID, err := storekit.Audit(ctx, tx, "update", contractObject, id.UUID,
		patch.Before(), patch.After())
	if err != nil {
		return fmt.Errorf("audit %s: %w", what, err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID,
		eventsapi.PublicEventContractUpdated{ChangedFields: patch.After()}); err != nil {
		return fmt.Errorf("emit contract.updated for %s: %w", what, err)
	}
	return nil
}

// ArchiveContract soft-deletes an agreement. The row and its history stay:
// deleting one would silently change whether an account ever counted as a
// customer and destroy the evidence behind a deal that was marked won.
func (s *Store) ArchiveContract(ctx context.Context, id ids.ContractID) error {
	if err := auth.Require(ctx, contractObject, principal.ActionDelete); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		today, err := s.today(ctx, tx)
		if err != nil {
			return err
		}
		existing, err := writableContract(ctx, tx, id, today)
		if err != nil {
			return err
		}
		if archived, err := auth.ArchivedAlready(ctx, tx, contractTable, id.UUID); err != nil || archived {
			return err
		}
		// Archiving takes no If-Match on the wire, so the write is serialized by
		// the row lock instead. Taken by name rather than by handing the guarded
		// seam a nil version, which does the same thing while reading as a
		// caller who had a version and chose not to use it.
		lock, err := storekit.LockRow(ctx, tx, contractTable, id.UUID, storekit.LiveOnly)
		if err != nil {
			return err
		}
		patch := storekit.NewPatch()
		patch.Set("archived_at", existing.ArchivedAt, time.Now().UTC())
		if err := patch.ApplyLocked(ctx, tx, lock); err != nil {
			return fmt.Errorf("archive contract: %w", err)
		}
		auditID, err := storekit.Audit(ctx, tx, "archive", contractObject, id.UUID, patch.Before(), patch.After())
		if err != nil {
			return fmt.Errorf("audit contract archive: %w", err)
		}
		anchor, err := anchorOf(existing)
		if err != nil {
			return err
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID,
			eventsapi.PublicEventContractArchived{CompanyId: openapi_types.UUID(anchor)}); err != nil {
			return fmt.Errorf("emit contract.archived: %w", err)
		}
		return nil
	})
}

// refuseARedenominatedDraft holds for a DRAFT what the frozen-rate guard below
// holds for everything else: a currency changed under a figure nobody restated
// silently reprices the agreement.
//
// A draft is still the human's to re-price, so the currency may move — but the
// stored numeral carries no unit, and moving the code alone turns 12,000 EUR
// into 12,000 JPY with nothing in the row or its audit diff saying the value
// changed. Requiring every populated figure to be sent again in the same
// request makes the reprice explicit and puts it in the diff.
//
// Re-sending the currency the draft already holds is not a change and asks for
// nothing.
func refuseARedenominatedDraft(existing commonapi.Contract, in contractsapi.UpdateContractRequest) error {
	if in.Currency == nil || statusOf(existing) != StatusDraft {
		return nil
	}
	if existing.Currency == nil || *existing.Currency == *in.Currency {
		return nil
	}
	if existing.ValueMinor != nil && in.ValueMinor == nil {
		return &ContractCheckError{
			Field:  "value_minor",
			Reason: "changing the currency requires restating the value in the new currency, because the stored number carries no unit of its own",
		}
	}
	if existing.ArrMinor != nil && in.ArrMinor == nil {
		return &ContractCheckError{
			Field:  "arr_minor",
			Reason: "changing the currency requires restating the recurring value in the new currency, because the stored number carries no unit of its own",
		}
	}
	return nil
}

// refuseRepricingAFrozenContract keeps a contract's currency and its frozen
// conversion rate describing the same money.
//
// Activation freezes the rate once and never re-reads it (freezeRateForActivation
// says why), and the base-currency value every rollup reports is value × that
// rate. A currency changed afterwards leaves the rate naming the old currency, so
// the rollup either multiplies by a rate for a currency the row no longer holds or,
// with the currency moved to base, skips the conversion and reports the raw
// figure — both restate what the agreement was worth without anybody
// renegotiating it.
//
// Keyed on the status AND on whether a rate is frozen, because neither answers
// alone. A contract that activated with no currency froze nothing, and giving it
// one afterwards would make an active foreign-currency contract with no rate —
// the state the freeze exists to end. And a draft is the human's to re-price only
// while it froze nothing: a rate on the row prices it, whatever the status says.
func refuseRepricingAFrozenContract(existing commonapi.Contract, in contractsapi.UpdateContractRequest) error {
	if in.Currency == nil || (statusOf(existing) == StatusDraft && existing.FxRateToBase == nil) {
		return nil
	}
	if existing.Currency != nil && *existing.Currency == *in.Currency {
		return nil
	}
	return &ContractCheckError{
		Field:  "currency",
		Reason: "a contract's currency is fixed once it leaves draft, because activation freezes its conversion; record a new contract to change it",
	}
}

// The clear map, the field assignment and the list's sort all write these two
// columns.
const (
	startsOnColumn = "starts_on"
	endsOnColumn   = "ends_on"
)

// clearableContractColumns are the contract's nullable columns, by the request
// field that names each.
//
// A field absent from this map is refused rather than cleared, because the
// column is NOT NULL.
//
// `title`, `auto_renew` and `value_basis` are the contract itself, not details
// of it.
//
// Money is a trio. contract_money_currency_pair ties `currency` to
// `value_minor` and `arr_minor`, so clearing one of them alone is a refusal the
// CHECK states rather than one this map can.
func clearableContractColumns(current commonapi.Contract) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		"deal_id":            {Column: "deal_id", Current: current.DealId},
		"project_id":         {Column: "project_id", Current: current.ProjectId},
		"contract_number":    {Column: "contract_number", Current: current.ContractNumber},
		"value_minor":        {Column: "value_minor", Current: current.ValueMinor},
		"arr_minor":          {Column: "arr_minor", Current: current.ArrMinor},
		"currency":           {Column: "currency", Current: current.Currency},
		startsOnColumn:       {Column: startsOnColumn, Current: current.StartsOn},
		endsOnColumn:         {Column: endsOnColumn, Current: current.EndsOn},
		"signed_on":          {Column: "signed_on", Current: current.SignedOn},
		"renewal_on":         {Column: "renewal_on", Current: current.RenewalOn},
		"notice_period_days": {Column: "notice_period_days", Current: current.NoticePeriodDays},
		"payment_term_days":  {Column: "payment_term_days", Current: current.PaymentTermDays},
	}
}

// contractPatch is the field-by-field update, plus the explicit nulls.
//
// contractPatch turns the decoded body into a patch. The generated request
// struct IS the allowlist — a field it does not carry cannot be set, and a key
// the client misspelled is refused by the decoder before it reaches here, so
// there is no second list to keep in step with the contract.
//
// A field the caller sent as null is CLEARED rather than skipped. An absent
// field means "leave it alone" and a null means "empty it", and reading both
// off one nil pointer left a nullable column unclearable.
func contractPatch(existing commonapi.Contract, in contractsapi.UpdateContractRequest, cleared []string) (*storekit.Patch, error) {
	patch := storekit.NewPatch()
	if err := storekit.ApplyClears(patch, cleared, clearableContractColumns(existing)); err != nil {
		return nil, err
	}
	setContractFields(patch, existing, in)
	return patch, nil
}
