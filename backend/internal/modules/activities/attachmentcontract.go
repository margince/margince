// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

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
		entityType, lock, err := lockChangeableAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		before, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := authorizeContractFiling(ctx, tx, id, before, contractID); err != nil {
			return err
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

// authorizeContractFiling asks the contract authorities for a filing or a
// detach, against the attachment as it stands under its lock.
func authorizeContractFiling(
	ctx context.Context, tx pgx.Tx, id ids.UUID, before crmcontracts.Attachment, target *ids.UUID,
) error {
	current := (*ids.UUID)(nil)
	if before.ContractId != nil {
		held := ids.UUID(*before.ContractId)
		current = &held
	}
	if target == nil {
		if current == nil {
			return nil
		}
		return ensureContractWritable(ctx, tx, *current)
	}
	if err := ensureContractWritable(ctx, tx, *target); err != nil {
		return err
	}
	if err := ensureContractFileable(ctx, tx, target); err != nil {
		return err
	}
	if current != nil && *current != *target {
		return &values.ParseError{
			Field: fieldContractID, Code: "document_on_another_contract",
			Message: "this document is already filed on another contract; detach it there first",
		}
	}
	return ensureInContractCompany(ctx, tx, id, target)
}

// ensureContractWritable asks what the contracts module asks of a write to an
// agreement. First the object grant, then sight of it (not found when hidden).
// Then write authority on its deal or company (denied when visible only). Last,
// an archived agreement answers Archived, for a filing and a detach alike.
func ensureContractWritable(ctx context.Context, tx pgx.Tx, contractID ids.UUID) error {
	if err := auth.Require(ctx, "contract", principal.ActionUpdate); err != nil {
		return err
	}
	anchor, anchorID, err := auth.ContractAnchorTx(ctx, tx, contractID)
	if err != nil {
		return err
	}
	if err := auth.EnsureWritable(ctx, tx, anchor, anchorID); err != nil {
		return err
	}
	return refuseArchivedContract(ctx, tx, contractID)
}

// refuseArchivedContract answers Archived for an archived agreement, which
// takes no new paper. The share lock holds until the write commits, so an
// archive cannot land between this check and the write.
func refuseArchivedContract(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM contract WHERE id = $1 FOR SHARE`, id); err != nil {
		return fmt.Errorf("activities: holding the contract: %w", err)
	}
	return auth.RefuseArchived(ctx, tx, contractTable, id)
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
