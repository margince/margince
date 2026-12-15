// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The channel half of the send-side resolve (telegram-oa design §8.3) — the
// second cross-module edge comms must not hold itself, wired here beside the
// mailbox half in commsjobs.go.
//
// It is a separate lookup rather than a parameter on the mailbox one because it
// asks a different question of a different table: a mailbox is one HUMAN's grant
// of one connector, while a channel is a bot an admin bound for the whole
// workspace. Only the credential lookup moves off the human, though — the seat
// gate still re-reads the colleague who staged the message, so a rep without a
// live, mutating seat is refused whichever transport they staged against.

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/sendfault"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// channelSenders is the capture lookup the channel half of the resolver needs,
// and nothing more — narrowed for the reason mailboxSenders is: the translation
// below is a branch whose mis-reading either destroys a legitimate message or
// keeps re-sending one, so it has to be provable without a database.
// *capture.Registry is the only implementation the product ships.
type channelSenders interface {
	ChannelSenderFor(ctx context.Context, provider string) (connector.MessageSender, connector.Auth, error)
	BusinessReplySenderFor(ctx context.Context, user ids.UserID, network string, seat ids.UUID, reply ids.ActivityID) (connector.MessageSender, connector.Auth, error)
	RecheckBusinessReply(ctx context.Context, user ids.UserID, network string, seat ids.UUID, reply ids.ActivityID) error
}

var _ channelSenders = (*capture.Registry)(nil)

// ResolveChannel resolves the workspace's transmitting channel binding over the
// capture registry.
//
// It reads capture's answer through sendfault, as the mailbox resolver does. A
// workspace holding TWO live bindings is a failure to get an answer, not a fact.
// Capture refuses to guess between them. Disconnecting the surplus binding
// repairs every pending message, so parking would destroy sound sends.
//
// A UNIT-supplied transport resolves somewhere else entirely, and the branch is
// FIRST because the two answer different questions: a core binding is the
// workspace's one bot and takes no user id, while a unit's credential is the
// member's own and is useless without one. Asking the capture registry about a
// unit's provider would answer ErrConnectorNotConfigured — a true statement
// about the core that would park a message the installation can perfectly well
// send.
//
//nolint:ireturn // implements comms.ConnectionResolver, whose contract returns the optional connector.MessageSender seam
func (r commsResolver) ResolveChannel(ctx context.Context, userID ids.UserID, provider string) (connector.MessageSender, connector.Auth, error) {
	if transport, supplied := r.composed.unitTransport(provider); supplied {
		return r.resolveUnitChannel(ctx, userID, transport)
	}
	sender, auth, err := r.channels.ChannelSenderFor(ctx, provider)
	if err != nil {
		return nil, nil, sendfault.Translate(err)
	}
	return sender, auth, nil
}

// ResolveBusinessChannel resolves the business account a reply goes out as.
//
//nolint:ireturn // implements comms.BusinessChannelResolver, whose contract returns the optional connector.MessageSender seam
func (r commsResolver) ResolveBusinessChannel(ctx context.Context, userID ids.UserID, provider string, seat ids.UUID, reply ids.ActivityID) (connector.MessageSender, connector.Auth, error) {
	sender, auth, err := r.channels.BusinessReplySenderFor(ctx, userID, provider, seat, reply)
	if err != nil {
		return nil, nil, sendfault.Translate(err)
	}
	return sender, auth, nil
}

// RecheckBusinessChannel asks again, just before the wire, whether the reply may
// still go out as the business account.
func (r commsResolver) RecheckBusinessChannel(ctx context.Context, userID ids.UserID, provider string, seat ids.UUID, reply ids.ActivityID) error {
	return sendfault.Translate(r.channels.RecheckBusinessReply(ctx, userID, provider, seat, reply))
}

// channelReachability is the send path's other cross-module edge: the contacts
// module owns the identity binding, and the reply surface must not read its rows
// directly. It carries no state because the answer is one query on the caller's
// transaction — the same transaction that reads the conversation, so the
// recipient and the conversation are one snapshot.
type channelReachability struct{}

var _ activities.ChannelReachability = channelReachability{}

// ReachableChannelIdentities forwards to contacts, typing the polymorphic link id
// as the contact it is. The activity link is (entity_type, entity_id) and stays
// untyped on the activities side by design; the type belongs at the boundary
// where the id is finally read as a contact.
func (channelReachability) ReachableChannelIdentities(ctx context.Context, tx pgx.Tx, contactID ids.UUID, provider string) ([]connector.ChannelIdentity, error) {
	return contacts.ReachableChannelIdentities(ctx, tx, ids.From[ids.ContactKind](contactID), provider)
}

// recipientDirectory is the mail twin of the edge above: an account-started
// send names its own addressees, and contact_email is the contacts module's
// table. Stateless for the same reason — one query on the caller's own
// transaction, so the addresses resolve in the same snapshot that stages
// the message.
type recipientDirectory struct{}

var _ activities.RecipientDirectory = recipientDirectory{}

func (recipientDirectory) VisibleAddresses(ctx context.Context, tx pgx.Tx, addresses []string) (map[string]bool, error) {
	return contacts.VisibleAddresses(ctx, tx, addresses)
}
