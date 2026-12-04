// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Adopting the human an ADDRESS found, when a channel message names them by an
// account nothing is bound to yet.
//
// It sits beside the minting half rather than inside it because the two settle
// different questions. Minting decides who a stranger is; this decides that a
// human already on the books is the same human, and then attaches the account
// they can be answered at to the record that already describes them. The second
// is the one that writes onto a row somebody else created, which is why it
// carries the settle, the lock and the audit the first does not need.

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// correspondingEmails is the address list the subject lock covers: the
// corroborating address when there is one, and nothing otherwise. A record that
// names its human by account alone can reach no address-keyed subject, so it
// takes no address lock and never stalls an unrelated erasure.
func correspondingEmails(email string) []string {
	if email == "" {
		return nil
	}
	return []string{email}
}

// channelCandidate is what the ladder is asked about: the account that NAMES the
// human, and the address that merely corroborates them.
//
// Both go in together because the ladder's precedence is the answer to the
// question a caller would otherwise have to ask itself — an established channel
// binding outranks a shared address (dedupe.go) — and because a later lane
// naming a different contact is a report only the ladder can produce.
func channelCandidate(in EnsureChannelCounterpartyInput, name string) ContactCandidate {
	c := ContactCandidate{
		FullName:            name,
		ChannelIdentities:   in.Identity.All(),
		QueueNameCollisions: in.ReviewNameCollision && strings.TrimSpace(in.DisplayName) != "",
	}
	if phone := whatsAppPhone(in.Identity); phone != "" {
		c.Phones = []string{phone}
	}
	if in.CorroboratingEmail != "" {
		c.Emails = []string{in.CorroboratingEmail}
	}
	return c
}

// Adoption binds the channel to the contact an exact address matched without
// changing the contact's visibility or rewriting that address.
func (s *Store) adoptAddressRoutedIncumbent(
	ctx context.Context, tx pgx.Tx, in EnsureChannelCounterpartyInput,
	match ContactResolution, res *EnsureChannelCounterpartyResult,
) error {
	// A merge can retire the address match before binding, so settle under
	// lock, at the strength linkActivityToContact takes.
	var canonical ids.ContactID
	if err := tx.QueryRow(ctx,
		`SELECT coalesce(merged_into_id, id) FROM contact WHERE id = $1 FOR NO KEY UPDATE`,
		match.ContactID).Scan(&canonical); err != nil {
		return fmt.Errorf("contacts: settling the contact this channel account belongs to: %w", err)
	}
	// The identity index settles races with writers outside the subject lock.
	bound, err := ResolveOrCreateChannelIdentity(ctx, tx, canonical, in.Identity)
	if err != nil {
		return err
	}
	res.ContactID = bound
	res.Conflict = match.Conflict
	// The established account wins; its disagreement still needs review.
	if bound != canonical {
		res.Conflict = &LaneConflict{
			RoutedTo: bound, Rival: canonical,
			RoutedLane: laneChannelIdentity, RivalLane: match.MatchedLane,
		}
		return nil
	}
	return auditChannelIdentityChange(ctx, tx, canonical,
		nil, map[string]any{fieldChannelIdentity: auditedChannelIdentity(in.Identity)})
}

// An event can connect a newly disclosed phone to a known scoped identity.
// Bind the missing key under the same subject locks without reassigning either key.
func ensureChannelBindings(ctx context.Context, tx pgx.Tx, identity connector.ChannelIdentity, contact ids.ContactID) error {
	if identity.Alias == nil {
		return nil
	}
	for _, key := range identity.All() {
		var held bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM contact_channel_identity WHERE provider = @identity_provider
			 AND account_scope = @scope AND channel_user_id = @user AND archived_at IS NULL
		)`, pgx.StrictNamedArgs{"identity_provider": key.Provider, "scope": key.AccountScope, "user": key.ChannelUserID}).Scan(&held); err != nil {
			return err
		}
		if held {
			continue
		}
		winner, err := ResolveOrCreateChannelIdentity(ctx, tx, contact, key)
		if err != nil {
			return err
		}
		if winner == contact {
			if err := auditChannelIdentityChange(ctx, tx, contact, nil, map[string]any{fieldChannelIdentity: auditedChannelIdentity(key)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// auditedChannelIdentity is the identity as history shows it. A scoped key
// names its business account, because one user id may reach the contact
// through more than one account.
func auditedChannelIdentity(ci connector.ChannelIdentity) string {
	if ci.AccountScope == "" {
		return channelIdentityKey(ci)
	}
	return ci.Provider + ":" + ci.AccountScope + ":" + ci.ChannelUserID
}
