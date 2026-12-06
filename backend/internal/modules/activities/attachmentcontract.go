// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	fieldContractID  = "contract_id"
	categoryContract = "contract"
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
	case "", "other", "email_attachment", "message_attachment":
		return categoryContract
	}
	return current
}

// SetAttachmentContract files an existing document as paper for a contract, or
// takes it off (contractID nil). The uploads set the column on a new row; this
// sets it on one that exists.
//
// The caller must be able to change the document's own record, and to file
// against the contract (ensureContractFileable), as an upload asks.
//
// The document must be in the Documents list of the contract's company, read
// through documentMembership. A file of another company is not found, which
// keeps its existence hidden.
func (s *Store) SetAttachmentContract(
	ctx context.Context, id ids.UUID, contractID *ids.UUID,
) (crmcontracts.Attachment, error) {
	var out crmcontracts.Attachment
	err := s.tx(ctx, func(tx pgx.Tx) error {
		entityType, err := resolveAttachmentParent(ctx, tx, id, principal.ActionUpdate)
		if err != nil {
			return err
		}
		before, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := ensureContractFileable(ctx, tx, contractID); err != nil {
			return err
		}
		if err := ensureInContractCompany(ctx, tx, id, contractID); err != nil {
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
		lock, err := storekit.LockRow(ctx, tx, "attachment", id, storekit.LiveOnly)
		if err != nil {
			return err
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

// ensureInContractCompany answers not-found unless the document is in the
// Documents list of the company the contract belongs to. A detach (nil
// contract) has no company to compare against.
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
	args := []any{id}
	arg := func(v any) int { args = append(args, v); return len(args) }
	var member bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attachment at WHERE at.id = $1 AND `+
		documentMembership(holderCompany, arg(companyID))+`)`, args...).Scan(&member); err != nil {
		return fmt.Errorf("activities: checking the document belongs to the contract's company: %w", err)
	}
	if !member {
		return apperrors.ErrNotFound
	}
	return nil
}
