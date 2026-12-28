// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func renewClaimDeadline(ctx context.Context, tx pgx.Tx, in ClaimInput, claim contactsapi.ConversationClaim, by string) (contactsapi.ConversationClaim, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || storekit.StampIsForAUser(actor.ID) || claim.Status != contactsapi.ConversationClaimStatusOpen || claim.CorrectedAt != nil || in.DueAt == nil {
		return claim, nil
	}
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	query := fmt.Sprintf(`UPDATE conversation_claim SET due_at = $%[1]d
 WHERE id = $%[2]d AND captured_by = ANY($%[3]d::text[]) AND due_at IS DISTINCT FROM $%[1]d`,
		arg(in.DueAt), arg(claim.Id), arg(append([]string{by}, in.SameFilers...)))
	tag, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return claim, fmt.Errorf("renew the claim's deadline: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return claim, nil
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "contact", in.ContactID.UUID,
		map[string]any{claimIDKey: claim.Id.String(), "due_at": claim.DueAt},
		map[string]any{claimIDKey: claim.Id.String(), "due_at": in.DueAt})
	if err != nil {
		return claim, err
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, in.ContactID.UUID,
		eventsapi.PublicEventConversationClaimChanged{ClaimId: claim.Id, Status: string(claim.Status)}); err != nil {
		return claim, err
	}
	claim.DueAt = in.DueAt
	return claim, nil
}
