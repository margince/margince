// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const (
	fieldContractID  = "contract_id"
	contractTable    = "contract"
	categoryContract = "contract"
	categoryOther    = "other"
)

// categoryOnContract is the category a file carries once it is paper for an
// agreement. A category that says only how the file arrived, or that it is
// unsorted, becomes `contract`. One a human chose (offer, legal, contract)
// stays. Upload, link and filing an existing file all call it, so contract
// paper does not land in a category the win check refuses.
func categoryOnContract(current string, contractID *ids.UUID) string {
	if contractID == nil {
		return current
	}
	switch current {
	case "", categoryOther, "email_attachment", "message_attachment":
		return categoryContract
	}
	return current
}

// SetAttachmentContract files an existing document as paper for a contract, or
// takes it off (contractID nil). The uploads set the column on a new row; this
// sets it on one that exists.
//
// The caller needs update on the document's own record. They also need it on
// the contract the paper goes to and on the one it leaves. A document on
// another contract is refused, not moved. One write then never strips a
// contract the caller did not name. The document must be in the Documents list
// of the contract's company (documentMembership); another company's file is
// not found.
func (s *Store) SetAttachmentContract(
	ctx context.Context, id ids.UUID, contractID *ids.UUID,
) (crmcontracts.Attachment, error) {
	var out crmcontracts.Attachment
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := changeableAttachmentParent(ctx, tx, id); err != nil {
			return err
		}
		// The contracts are held before the file, the order a company merge
		// takes them in. A filing that moved the file in between is a conflict.
		seen, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := authorizeContractFiling(ctx, tx, id, seen, contractID); err != nil {
			return err
		}
		lock, entityType, err := lockChangeableAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		before, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		if !sameContract(seen.ContractId, before.ContractId) {
			return apperrors.ErrConflict
		}
		p := storekit.NewPatch()
		p.Set(fieldContractID, before.ContractId, contractID)
		if before.Category != nil {
			if next := categoryOnContract(string(*before.Category), contractID); next != string(*before.Category) {
				p.Set(fieldCategory, before.Category, next)
			}
		}
		if p.Empty() {
			out = before
			return nil
		}
		if err := p.ApplyLocked(ctx, tx, lock); err != nil {
			return err
		}
		if err := announceAttachmentUpdate(ctx, tx, id, entityType, before, p); err != nil {
			return err
		}
		out, err = readAttachment(ctx, tx, id)
		return err
	})
	return out, err
}

func sameContract(a, b *openapi_types.UUID) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// authorizeContractFiling asks the contract authorities for a filing or a
// detach, on contracts it holds first. The archived check comes last, so only a
// caller every other gate admits learns that an agreement is archived.
func authorizeContractFiling(
	ctx context.Context, tx pgx.Tx, id ids.UUID, before crmcontracts.Attachment, target *ids.UUID,
) error {
	current := (*ids.UUID)(nil)
	if before.ContractId != nil {
		held := ids.UUID(*before.ContractId)
		current = &held
	}
	if err := holdContracts(ctx, tx, current, target); err != nil {
		return err
	}
	if target == nil {
		if current == nil {
			return nil
		}
		if err := ensureContractWritable(ctx, tx, *current); err != nil {
			return err
		}
		return auth.RefuseArchived(ctx, tx, contractTable, *current)
	}
	if err := ensureContractWritable(ctx, tx, *target); err != nil {
		return err
	}
	if err := ensureContractAttachable(ctx, tx, *target); err != nil {
		return err
	}
	if current != nil && *current != *target {
		return &values.ParseError{
			Field: fieldContractID, Code: "document_on_another_contract",
			Message: "this document is already filed on another contract; detach it there first",
		}
	}
	if err := ensureInContractCompany(ctx, tx, id, target); err != nil {
		return err
	}
	return auth.RefuseArchived(ctx, tx, contractTable, *target)
}

// ensureContractWritable asks what the contracts module asks of a write to an
// agreement. First the object grant, then sight of it (not found when hidden).
// Last, write authority on its deal or company (denied when visible only).
func ensureContractWritable(ctx context.Context, tx pgx.Tx, contractID ids.UUID) error {
	if err := auth.Require(ctx, "contract", principal.ActionUpdate); err != nil {
		return err
	}
	anchor, anchorID, err := auth.ContractAnchorTx(ctx, tx, contractID)
	if err != nil {
		return err
	}
	return auth.EnsureWritable(ctx, tx, anchor, anchorID)
}

// holdContracts holds the named agreements until the write commits, before any
// gate reads them. An archive or a new anchor cannot land between the checks
// and the write. Share locks do not block another filing.
func holdContracts(ctx context.Context, tx pgx.Tx, contracts ...*ids.UUID) error {
	var named []ids.UUID
	for _, id := range contracts {
		if id != nil {
			named = append(named, *id)
		}
	}
	if len(named) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx,
		`SELECT 1 FROM `+contractTable+` WHERE id = ANY($1) ORDER BY id FOR SHARE`, named); err != nil {
		return fmt.Errorf("activities: holding the contract: %w", err)
	}
	return nil
}

// ensureContractFileable refuses a contract reference the uploader may not see.
// Naming a contract is a read of it; otherwise the upload is an existence
// oracle. Visibility comes through the contract's deal or company, as in the
// contracts module. Nil is the ordinary case: most paper names no agreement.
func ensureContractFileable(ctx context.Context, tx pgx.Tx, contractID *ids.UUID) error {
	if contractID == nil {
		return nil
	}
	if err := holdContracts(ctx, tx, contractID); err != nil {
		return err
	}
	if err := ensureContractAttachable(ctx, tx, *contractID); err != nil {
		return err
	}
	// An archived agreement takes no new paper.
	return auth.RefuseArchived(ctx, tx, contractTable, *contractID)
}

// ensureContractAttachable is ensureContractFileable without the archived
// check, for a filing that runs more gates before it.
func ensureContractAttachable(ctx context.Context, tx pgx.Tx, contractID ids.UUID) error {
	if err := auth.Require(ctx, "contract", principal.ActionRead); err != nil {
		return err
	}
	anchor, anchorID, err := auth.ContractAnchorTx(ctx, tx, contractID)
	if err != nil {
		return err
	}
	return auth.EnsureAttachTarget(ctx, tx, anchor, anchorID)
}

// ensureInContractCompany answers not-found unless the caller sees the company
// the contract belongs to and the document is in its Documents list. A detach
// (nil contract) has no company to compare against.
func ensureInContractCompany(ctx context.Context, tx pgx.Tx, id ids.UUID, contractID *ids.UUID) error {
	if contractID == nil {
		return nil
	}
	var companyID ids.UUID
	err := tx.QueryRow(ctx, `SELECT company_id FROM contract WHERE id = $1`, *contractID).Scan(&companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("activities: reading the contract's company: %w", err)
	}
	// The Documents list is the company's. A caller who cannot read or see the
	// company cannot file from it, and the list refuses them the same way.
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return err
	}
	if err := auth.EnsureVisible(ctx, tx, "company", companyID); err != nil {
		return err
	}
	args := []any{id}
	arg := func(v any) int { args = append(args, v); return len(args) }
	query := `SELECT EXISTS (SELECT 1 FROM attachment at WHERE at.id = $1 AND ` +
		documentMembership(holderCompany, arg(companyID)) + `)`
	var member bool
	if err := tx.QueryRow(ctx, query, args...).Scan(&member); err != nil {
		return fmt.Errorf("activities: checking the document belongs to the contract's company: %w", err)
	}
	if !member {
		return apperrors.ErrNotFound
	}
	return nil
}
