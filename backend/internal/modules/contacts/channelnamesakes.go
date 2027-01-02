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
// It is empty when the account already names a contact, since the ensure files
// there without asking. It is empty for an erased account too, so none is kept.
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
		suppressed, err := s.channelSubjectSuppressed(ctx, tx, in)
		if err != nil || suppressed {
			return err
		}
		candidate := channelCandidate(in, channelCounterpartyName(name, identity))
		candidate.AllRivals = true
		match, err := DedupeContact(ctx, tx, candidate)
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
// merged into, under the attach lock, and still visible to them. The account is
// saved on it only when BindChosen asks and they may still change it.
func settleChosenContact(ctx context.Context, tx pgx.Tx, in EnsureChannelCounterpartyInput, res *EnsureChannelCounterpartyResult) error {
	if in.ChosenBy == nil {
		return errors.New("contacts: a chosen contact names no colleague who chose it")
	}
	canonical, err := liveSurvivorTx(ctx, tx, in.Chosen, " FOR NO KEY UPDATE")
	if err != nil {
		return err
	}
	chooser := principal.WithActor(ctx, *in.ChosenBy)
	if visible, err := auth.VisibleTo(chooser, tx, "contact", canonical.UUID); err != nil || !visible {
		if err != nil {
			return err
		}
		return ErrChosenContactGone
	}
	res.ContactID = canonical
	if !in.BindChosen || !mayChangeTx(chooser, tx, canonical) {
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

// ChosenContact is the contact a caller's pick stands for now, with the caller's
// own rights: zero when it is archived, gone or hidden from them. editable says
// they may change it, and so may save an account on it.
func (s *Store) ChosenContact(ctx context.Context, picked ids.ContactID) (settled ids.ContactID, editable bool, err error) {
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		survivor, err := liveSurvivorTx(ctx, tx, picked, "")
		if errors.Is(err, ErrChosenContactGone) {
			return nil
		}
		if err != nil {
			return err
		}
		if visible, err := auth.VisibleTo(ctx, tx, "contact", survivor.UUID); err != nil || !visible {
			return err
		}
		settled, editable = survivor, mayChangeTx(ctx, tx, survivor)
		return nil
	})
	return settled, editable, err
}

// mayChangeTx says the caller may change the contact, and so may save an account on it.
func mayChangeTx(ctx context.Context, tx pgx.Tx, contact ids.ContactID) bool {
	return auth.Require(ctx, "contact", principal.ActionUpdate) == nil && auth.EnsureWritable(ctx, tx, "contact", contact.UUID) == nil
}

// liveSurvivorTx follows a merge to the contact that survived it. lock is empty
// or a row lock clause for the write that files on it.
func liveSurvivorTx(ctx context.Context, tx pgx.Tx, picked ids.ContactID, lock string) (ids.ContactID, error) {
	var survivor ids.ContactID
	var archived bool
	err := tx.QueryRow(ctx, `SELECT c.id, c.archived_at IS NOT NULL FROM contact c
		WHERE c.id = (SELECT coalesce(merged_into_id, id) FROM contact WHERE id = $1)`+lock, picked).Scan(&survivor, &archived)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && archived) {
		return ids.ContactID{}, ErrChosenContactGone
	}
	if err != nil {
		return ids.ContactID{}, fmt.Errorf("contacts: following the contact a colleague chose: %w", err)
	}
	return survivor, nil
}
