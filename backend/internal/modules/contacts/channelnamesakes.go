// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The contacts a colleague could mean by a customer whose account no contact
// holds. The ensure then files on the one they pick.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ErrChosenContactGone answers an ensure whose chosen contact was archived since
// the colleague picked it. Nothing was written.
var ErrChosenContactGone = errors.New("contacts: the chosen contact is archived")

// ChannelNamesakes lists the live contacts the caller may see whose name the
// name-collision lane pairs with name, the last active first and at most limit.
// It is empty when the account already names a contact, because the ensure files
// there without asking.
func (s *Store) ChannelNamesakes(ctx context.Context, identity connector.ChannelIdentity, name string, limit int) ([]ids.ContactID, error) {
	if err := auth.Require(ctx, entityContact, principal.ActionRead); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil, nil
		}
		return nil, err
	}
	in := EnsureChannelCounterpartyInput{Identity: identity, DisplayName: name, ReviewNameCollision: true}
	var found []ids.ContactID
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		match, err := DedupeContact(ctx, tx, channelCandidate(in, channelCounterpartyName(name, identity)))
		if err != nil || match.Decision == DecisionExactCollision {
			return err
		}
		var visible []ids.UUID
		for _, review := range match.Reviews {
			if !review.Decision.queuesReview() {
				continue
			}
			seen, err := auth.VisibleTo(ctx, tx, entityContact, review.ContactID.UUID)
			if err != nil {
				return fmt.Errorf("contacts: probing a namesake's visibility: %w", err)
			}
			if seen {
				visible = append(visible, review.ContactID.UUID)
			}
		}
		rows, err := tx.Query(ctx, `SELECT id FROM contact WHERE id = ANY($1) AND archived_at IS NULL
			ORDER BY last_activity_at DESC NULLS LAST, id LIMIT $2`, visible, limit)
		if err != nil {
			return fmt.Errorf("contacts: ordering a customer's namesakes: %w", err)
		}
		found, err = pgx.CollectRows(rows, pgx.RowTo[ids.ContactID])
		return err
	})
	return found, err
}

// settleChosenContact files on the contact a colleague picked: the one it was
// merged into, under the attach lock. BindChosen saves the account on it too;
// without it the contact is left as it was.
func settleChosenContact(ctx context.Context, tx pgx.Tx, in EnsureChannelCounterpartyInput, res *EnsureChannelCounterpartyResult) error {
	var canonical ids.ContactID
	var archived bool
	err := tx.QueryRow(ctx, `SELECT c.id, c.archived_at IS NOT NULL FROM contact c
		WHERE c.id = (SELECT coalesce(merged_into_id, id) FROM contact WHERE id = $1) FOR NO KEY UPDATE`, in.Chosen).Scan(&canonical, &archived)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && archived) {
		return ErrChosenContactGone
	}
	if err != nil {
		return fmt.Errorf("contacts: settling the contact a colleague chose: %w", err)
	}
	res.ContactID = canonical
	if !in.BindChosen {
		res.IdentityWithheld = true
		return nil
	}
	// The identity index settles a race with a writer that bound the account first.
	bound, err := ResolveOrCreateChannelIdentity(ctx, tx, canonical, in.Identity)
	if err != nil || bound != canonical {
		res.ContactID = bound
		return err
	}
	return auditChannelIdentityChange(ctx, tx, canonical,
		nil, map[string]any{fieldChannelIdentity: auditedChannelIdentity(in.Identity)})
}
