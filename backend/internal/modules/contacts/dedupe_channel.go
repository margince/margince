// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The two exact lanes a messaging channel needs, siblings of
// exactContactByEmail (dedupe.go): a previously established channel binding,
// and an E.164 phone number. Both share the email lane's contract — live
// rows only, lowest contact id on a tie, so the same candidate resolves the
// same way on every run.

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ChannelIdentityBoundTx reports whether the channel ladder's first lane
// already names a contact for ci, so a message from it creates none.
func ChannelIdentityBoundTx(ctx context.Context, tx pgx.Tx, ci connector.ChannelIdentity) (bool, error) {
	hits, err := exactContactByChannelIdentity(ctx, tx, ci.All())
	return len(hits) != 0, err
}

// exactContactByChannelIdentity is the ladder's first lane: a
// (provider, account_scope, channel_user_id) key already bound to a live contact.
//
// blocked_at is deliberately not read. Blocking is reachability — the fact
// "telegram user 123 is contact A" stays true while the user has the bot
// blocked, and a lane that missed on it would create a SECOND contact the
// moment they unblocked and wrote again, which the partial unique index
// (0146) happily admits.
func exactContactByChannelIdentity(ctx context.Context, tx pgx.Tx, identities []connector.ChannelIdentity) ([]ids.ContactID, error) {
	if len(identities) == 0 {
		return nil, nil
	}
	providers := make([]string, 0, len(identities))
	channelUserIDs := make([]string, 0, len(identities))
	scopes := make([]string, 0, len(identities))
	for _, ci := range identities {
		if ci.Provider == "" || ci.ChannelUserID == "" {
			// Half a key is no key: it can only match by accident, and the
			// unique index never admitted such a row in the first place.
			continue
		}
		providers = append(providers, ci.Provider)
		channelUserIDs = append(channelUserIDs, ci.ChannelUserID)
		scopes = append(scopes, ci.AccountScope)
	}
	if len(providers) == 0 {
		return nil, nil
	}
	return exactContactIDs(ctx, tx, `
		SELECT pci.contact_id
		  FROM contact_channel_identity pci
		  JOIN unnest($1::text[], $2::text[], $3::text[]) WITH ORDINALITY AS k(provider, channel_user_id, account_scope, priority)
		    ON k.provider = pci.provider AND k.channel_user_id = pci.channel_user_id
		   AND k.account_scope = pci.account_scope
		 WHERE pci.archived_at IS NULL
		 GROUP BY pci.contact_id
		 ORDER BY min(k.priority), pci.contact_id
		 LIMIT 2`, providers, channelUserIDs, scopes)
}

// exactContactByPhone matches on the E.164 form contact_phone stores. The
// candidate side is normalized here so the comparison is like for like;
// a number that cannot be normalized is dropped rather than compared,
// because it can never equal a stored E.164 value and refusing the whole
// resolution over one malformed provider field would drop the message.
// A re-check excludes the contact it scores, which holds its own numbers.
func exactContactByPhone(ctx context.Context, tx pgx.Tx, phones []string, exclude *ids.ContactID) ([]ids.ContactID, error) {
	if len(phones) == 0 {
		return nil, nil
	}
	normalized := make([]string, 0, len(phones))
	for _, raw := range phones {
		parsed, err := values.ParsePhone(raw)
		if err != nil {
			continue
		}
		normalized = append(normalized, parsed.String())
	}
	if len(normalized) == 0 {
		return nil, nil
	}
	return exactContactIDs(ctx, tx, contactByPhoneSQL, normalized, exclude)
}

// contactByPhoneSQL is served by idx_contact_phone_live_phone, whose predicate
// is this query's archived_at filter.
const contactByPhoneSQL = `
		SELECT DISTINCT contact_id FROM contact_phone
		WHERE phone = ANY($1) AND archived_at IS NULL
		  AND ($2::uuid IS NULL OR contact_id <> $2)
		ORDER BY contact_id
		LIMIT 2`
