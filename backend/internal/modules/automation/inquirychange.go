// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Update changes a rule. A website inquiry policy changes under its form's
// fence, so no submission is handled halfway through the change.
func (s *AutomationStore) Update(ctx context.Context, id ids.AutomationID, in UpdateAutomationInput) (Automation, error) {
	var out Automation
	err := s.withInquiryChange(ctx, id, principal.ActionUpdate, func(bound context.Context) error {
		var err error
		out, err = s.updateRule(bound, id, in)
		return err
	})
	return out, err
}

// Archive archives a rule, under its form's fence as Update does.
func (s *AutomationStore) Archive(ctx context.Context, id ids.AutomationID) error {
	return s.withInquiryChange(ctx, id, principal.ActionDelete, func(bound context.Context) error { return s.archiveRule(bound, id) })
}

func (s *AutomationStore) withInquiryChange(ctx context.Context, id ids.AutomationID, action principal.Action, run func(context.Context) error) error {
	if err := auth.Require(ctx, "automation", action); err != nil {
		return err
	}
	var key string
	var form *string
	var archived bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT key,params->>'form_id' FROM automation WHERE id=$1`, id).Scan(&key, &form); err != nil {
			return err
		}
		// Asked under the caller's row scope, so a rule it cannot see is not found
		// whether or not it is archived.
		refusal := auth.RefuseArchived(ctx, tx, "automation", id.UUID)
		archived = errors.Is(refusal, apperrors.ErrArchived)
		if archived {
			return nil
		}
		return refusal
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	// An archived rule takes no write, so its answer waits on no form.
	if key != inquiryRecipeName || archived {
		return run(ctx)
	}
	if form == nil || s.inquiries == nil {
		return errors.New("automation: inquiry change has no form fence")
	}
	formID, err := ids.Parse(*form)
	if err != nil {
		return err
	}
	return s.inquiries.Within(ctx, formID, run)
}
