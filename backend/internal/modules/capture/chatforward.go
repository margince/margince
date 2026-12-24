// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A member who forwards a customer's message from their own chat app to a
// company account files that message. The member gets no contact.
// The check sits in FileChatMessage, so every network takes one path.
// Telegram may name the author; WhatsApp marks forwards. Zalo submissions
// need an author answer. An unverified sender remains external correspondence.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// MemberIdentities says which workspace member verified an account on a chat
// network. Zalo ids are per official account, so scope names it; it is empty elsewhere. A network with no verified member accounts answers no member, and
// every forward on it files as the sender's own correspondence.
type MemberIdentities interface {
	MemberOf(ctx context.Context, tx pgx.Tx, provider, scope, channelUserID string) (ids.UUID, bool, error)
}

// ChatCodeRedeemer verifies the account that sent a member's one-time code. It
// reports whether the text was a pending code, and so is no message to file. The
// member is zero when the code confirmed nothing.
type ChatCodeRedeemer interface {
	RedeemCodeTx(ctx context.Context, tx pgx.Tx, provider, scope, channelUserID, text string) (member ids.UUID, redeemed bool, err error)
}

// ErrChatCodeRedeemed answers a message that was a verification code. It is
// skipped, so the stored original is destroyed and nothing is filed.
var ErrChatCodeRedeemed = fmt.Errorf("capture: the message was a verification code: %w", connector.ErrSkip)

// WithChatCodeRedeemer returns a copy that verifies member accounts by code.
func (s *Sink) WithChatCodeRedeemer(redeemer ChatCodeRedeemer) *Sink {
	c := *s
	c.codes = redeemer
	return &c
}

// codeRedeemer is implemented by a Sink that verifies a member's chat account
// from a one-time code sent as a message. It also destroys the code's original.
type codeRedeemer interface {
	RedeemChatCode(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error)
}

// RedeemChatCode verifies the sender's account when msg is a pending code, and
// notes the answer the sender is owed.
func (s *Sink) RedeemChatCode(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	if s.codes == nil {
		return false, nil
	}
	var redeemed bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var member ids.UUID
		var err error
		member, redeemed, err = s.codes.RedeemCodeTx(ctx, tx, binding.Provider, binding.AccountScope, msg.Counterparty.UserID, msg.Body)
		if err != nil || !redeemed {
			return err
		}
		if err := s.noteCodeTx(ctx, tx, binding, msg, member); err != nil {
			return err
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
	return redeemed, err
}

// noteCodeTx answers a used code. One sent from an account a colleague confirmed
// before confirms nothing, and that colleague is the one who gets the answer.
func (s *Sink) noteCodeTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID) error {
	if !member.IsZero() {
		_, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeConfirmed})
		return err
	}
	if s.members == nil {
		return nil
	}
	holder, _, err := s.members.MemberOf(ctx, tx, binding.Provider, binding.AccountScope, msg.Counterparty.UserID)
	if err != nil {
		return err
	}
	_, err = noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: holder, kind: noticeGuide})
	return err
}

// memberAccounts is what a sink knows of members' chat accounts. A nil members
// recognises nobody, so every forward files as its sender's own message. A nil
// codes confirms no account.
type memberAccounts struct {
	members MemberIdentities
	codes   ChatCodeRedeemer
}

// WithMemberIdentities returns a copy that recognises members by finder. Compose passes ApprovedAccountMembers.
// A sink with none recognises nobody.
func (s *Sink) WithMemberIdentities(finder MemberIdentities) *Sink {
	c := *s
	c.members = finder
	return &c
}

// ChatMember satisfies connector.ChatMemberFinder.
func (s *Sink) ChatMember(ctx context.Context, provider, scope, channelUserID string) (ids.UUID, bool, error) {
	if s.members == nil {
		return ids.Nil, false, nil
	}
	var member ids.UUID
	var found bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		member, found, err = s.members.MemberOf(ctx, tx, provider, scope, channelUserID)
		return err
	})
	return member, found, err
}

// forwardRoute is what FileChatMessage does with a message after it knows who
// forwarded it.
type forwardRoute struct {
	msg connector.ChatMessage
	// held says the message names no author, so it is filed for the forwarding
	// member alone and no contact is made.
	held bool
	// member is the colleague who forwarded a message that names no author. It is
	// zero otherwise, because only that message is asked about.
	member ids.UUID
	// answered is the colleague whose forward is asked nothing, zero when a
	// question will answer it or no colleague forwarded it.
	answered ids.UUID
}

// routeForward turns a member's forward into the message it carries. Anything
// else comes back unchanged, with ctx unchanged. The returned context acts for
// the member, so the filed message names them as its submitter.
func routeForward(ctx context.Context, sink connector.Sink, binding connector.ChatBinding, msg connector.ChatMessage) (context.Context, forwardRoute, error) {
	unchanged := forwardRoute{msg: msg}
	finder, ok := sink.(connector.ChatMemberFinder)
	// Zalo supplies no forward marker. A confirmed member's submissions to the
	// company OA therefore wait for an author instead of being discarded.
	unmarkedSubmission := binding.Provider == zalo.Provider && binding.Ownership == connector.ChatOwnedByWorkspace
	if (msg.Forward == nil && !unmarkedSubmission) || msg.Direction != connector.DirectionInbound || !ok {
		return ctx, unchanged, nil
	}
	member, isMember, err := finder.ChatMember(ctx, binding.Provider, binding.AccountScope, msg.Counterparty.UserID)
	if err != nil || !isMember {
		return ctx, unchanged, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok {
		return ctx, unchanged, errors.New("capture: a forwarded chat message arrived with no connector on the context")
	}
	actor.UserID = member
	ctx = principal.WithActor(ctx, actor)
	forward := msg.Forward
	if forward == nil {
		forward = &connector.ChatForward{}
	}
	if forward.Author == nil {
		return ctx, forwardRoute{msg: msg, held: true, member: member}, nil
	}
	// A colleague is no customer. Their message is held for the forwarder, as
	// one with no author is, and no contact is made for the colleague.
	_, colleague, err := finder.ChatMember(ctx, binding.Provider, binding.AccountScope, forward.Author.UserID)
	if err != nil || colleague {
		return ctx, forwardRoute{msg: msg, held: colleague, answered: member}, err
	}
	// The forward is its own conversation, so it never reads as the member's
	// answer inside the member's chat with the account.
	keys := chatKeys(binding, msg)
	keys.ThreadKey = connector.ForwardThreadKey(binding.Provider, keys.ThreadKey, keys.SourceID)
	msg.Keys = &keys
	msg.Counterparty = *forward.Author
	if !forward.OriginalAt.IsZero() {
		msg.OccurredAt = forward.OriginalAt
	}
	return ctx, forwardRoute{msg: msg, answered: member}, nil
}

// heldForwardRecord strips the record of the forwarder's identity, so the sink
// creates no contact. Held for the member by the sink's own rule for a message
// that names nobody a record could be made for. The colleague is no customer of
// the account, so the message opens no reply window and lends no customer key.
func heldForwardRecord(rec connector.NormalizedRecord) connector.NormalizedRecord {
	rec.Counterparty = connector.Counterparty{Direction: rec.Counterparty.Direction}
	if fields, ok := rec.Fields.(ActivityFields); ok {
		fields.businessChatLink, fields.businessChatCustomerKeys = ids.Nil, nil
		rec.Fields = fields
	}
	return rec
}

// redeemChatCode reports whether an inbound message is a member's pending
// verification code and nothing else. Such a message is never filed.
func redeemChatCode(ctx context.Context, sink connector.Sink, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	redeemer, ok := sink.(codeRedeemer)
	if !ok || msg.Direction != connector.DirectionInbound || msg.Forward != nil {
		return false, nil
	}
	return redeemer.RedeemChatCode(ctx, binding, msg)
}
