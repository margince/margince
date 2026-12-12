// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// businessReplyArgument names the reply in the statements below.
const businessReplyArgument = "reply_id"

// businessReply is what a reply sent as a linked business account needs
// beyond an ordinary channel reply. It names the link the reply goes out
// through, the seat whose team may use it, and the customer.
type businessReply struct {
	provider, threadKey string
	link, seat, entity  ids.UUID
	customerKeys        []string
	// accountScopes are the link's own ids. A network scopes a user id to one of
	// them or to none: Zalo to the OA, a WhatsApp BSUID to the business account.
	accountScopes []string
	live          bool
	mayReply      bool
	reader        bool
	lastInbound   *time.Time
}

// windowClosesAt is when the network stops taking a reply, nil when the
// customer never wrote into this conversation.
func (b businessReply) windowClosesAt() *time.Time {
	if b.lastInbound == nil {
		return nil
	}
	return new(b.lastInbound.Add(connector.BusinessReplyWindow(b.provider)))
}

// standing is this reply's side of connector.AllowChannelSend.
func (b businessReply) standing(sender principal.Principal, now time.Time) connector.SendStanding {
	return connector.SendStanding{
		SenderIsHuman:      sender.Type == principal.PrincipalHuman,
		SenderReadsAccount: b.reader,
		AccountLive:        b.live,
		AccountMayReply:    b.mayReply,
		WindowOpen:         connector.BusinessReplyWindowOpen(b.provider, b.lastInbound, now),
	}
}

// noID stands in for a link, seat or team the conversation has none of.
const noID = "'00000000-0000-0000-0000-000000000000'::uuid"

// businessReplyFactsSQL reads one business conversation's link through the
// message that names it, or else the latest message of its thread that does.
// A reconnect archives that link and makes a new one for the same account, so
// an archived link stands for the account's live one. A thread filed before
// links were recorded names none: its account reads as not connected.
var businessReplyFactsSQL = `
	WITH named AS (
	  SELECT coalesce(m.business_chat_link_id, (SELECT t.business_chat_link_id FROM activity t
	           WHERE t.thread_key = m.thread_key AND t.business_chat_link_id IS NOT NULL AND t.kind = 'message'
	           ORDER BY t.occurred_at DESC, t.id DESC LIMIT 1)) AS link_id, m.thread_key, m.channel_provider
	    FROM activity m WHERE m.id = @anchor_id AND m.restricted_at IS NULL),
	anchor AS (
	  SELECT coalesce((SELECT live.id FROM channel_connection named_link
	           JOIN channel_connection live ON live.provider = named_link.provider
	            AND live.account_id = named_link.account_id AND live.archived_at IS NULL
	           WHERE named_link.id = named.link_id AND named_link.archived_at IS NOT NULL), named.link_id) AS link_id,
	         named.thread_key, named.channel_provider
	    FROM named)
	SELECT coalesce(anchor.channel_provider, ''), coalesce(anchor.thread_key, ''),
	       coalesce(account.id, ` + noID + `), coalesce(seat.id, ` + noID + `),
	       coalesce(` + storekit.ChannelEntitySQL("account") + `, ` + noID + `),
	       ARRAY[coalesce(account.account_id, ''), coalesce(account.channel_id, '')],
	       coalesce(customer.keys, '{}'),
	       coalesce(` + storekit.BusinessLinkLiveSQL("account") + `, false),
	       coalesce(` + storekit.BusinessLinkMayReplySQL("account") + `, false),
	       %s,
	       ` + storekit.BusinessCustomerLastInboundSQL("anchor.thread_key", "customer.keys", "account") + `
	  FROM anchor LEFT JOIN channel_connection account ON account.id = anchor.link_id
	  LEFT JOIN capture_connection seat ON seat.id = account.seat_id
	  LEFT JOIN LATERAL (SELECT k.business_chat_customer_keys AS keys FROM activity k
	          JOIN channel_connection k_link ON k_link.id = k.business_chat_link_id
	          WHERE k.thread_key = anchor.thread_key AND k_link.provider = account.provider
	            AND k_link.account_id = account.account_id
	            AND k.business_chat_customer_keys IS NOT NULL AND k.kind = 'message'
	          ORDER BY (k.direction = 'inbound') DESC, k.occurred_at DESC, k.id DESC LIMIT 1) customer ON true`

// readBusinessReplyTx reads the business conversation an anchor belongs to,
// and sender's standing in it. A missing anchor reads as no conversation.
func readBusinessReplyTx(ctx context.Context, tx pgx.Tx, anchor ids.UUID, sender ids.UUID) (businessReply, error) {
	var b businessReply
	query := fmt.Sprintf(businessReplyFactsSQL, auth.SeatReadsSharedMailboxSQL("seat", "@sender::uuid"))
	err := tx.QueryRow(ctx, query, pgx.StrictNamedArgs{"anchor_id": anchor, "sender": sender}).Scan(
		&b.provider, &b.threadKey, &b.link, &b.seat, &b.entity, &b.accountScopes, &b.customerKeys,
		&b.live, &b.mayReply, &b.reader, &b.lastInbound)
	if errors.Is(err, pgx.ErrNoRows) {
		return businessReply{}, nil
	}
	if err != nil {
		return businessReply{}, fmt.Errorf("activities: reading the business account a reply goes out as: %w", err)
	}
	return b, nil
}

// resolveBusinessConversation answers who a reply into a business thread
// goes to and through which link, or why it may not go. The customer is the
// conversation itself: the network addresses the chat, not a contact.
func (s *Store) resolveBusinessConversation(ctx context.Context, tx pgx.Tx, anchorID ids.ActivityID, provider string, out *channelConversation) error {
	sender, err := storekit.Actor(ctx)
	if err != nil {
		return err
	}
	reply, err := readBusinessReplyTx(ctx, tx, anchorID.UUID, sender.UserID)
	if err != nil {
		return err
	}
	if err := connector.AllowChannelSend(connector.PurposeReply, provider, out.threadKey, reply.standing(sender, s.now())); err != nil {
		return err
	}
	out.recipient = reply.customer(out.threadKey)
	out.business = &reply
	return nil
}

// customer is the conversation's customer under the scope capture stored them
// with, since consent finds the contact only under that scope.
func (b businessReply) customer(threadKey string) connector.ChannelIdentity {
	_, conversation, _ := connector.BusinessConversation(b.provider, threadKey)
	for _, scope := range append([]string{""}, b.accountScopes...) {
		if slices.Contains(b.customerKeys, storekit.BusinessChatCustomerKey(b.provider, scope, conversation)) {
			return connector.ChannelIdentity{Provider: b.provider, AccountScope: scope, ChannelUserID: conversation}
		}
	}
	return connector.ChannelIdentity{Provider: b.provider, ChannelUserID: conversation}
}

func (b *businessReply) linkID() *ids.UUID {
	if b == nil {
		return nil
	}
	return &b.link
}

func (b *businessReply) keys() []string {
	if b == nil {
		return nil
	}
	return b.customerKeys
}

func (b *businessReply) seatID() ids.UUID {
	if b == nil {
		return ids.Nil
	}
	return b.seat
}

// lockLinkTx holds the account's link while the reply is written, and asks
// again what the offer asked of it. A disconnect closes the account's work and
// waits for this transaction.
func (b *businessReply) lockLinkTx(ctx context.Context, tx pgx.Tx) error {
	if b == nil {
		return nil
	}
	var live, mayReply bool
	err := tx.QueryRow(ctx, `SELECT `+storekit.BusinessLinkLiveSQL("account")+`, `+storekit.BusinessLinkMayReplySQL("account")+`
		FROM channel_connection account WHERE account.id = @chat_link FOR SHARE`,
		pgx.StrictNamedArgs{businessChatLinkArg: b.link}).Scan(&live, &mayReply)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("activities: locking the business account a reply goes out as: %w", err)
	}
	switch {
	case !live:
		return &connector.BusinessReplyRefusedError{Reason: connector.BusinessReplyAccountOffline}
	case !mayReply:
		return &connector.BusinessReplyRefusedError{Reason: connector.BusinessReplyNoReplyRight}
	}
	return nil
}

// SettleSentBusinessReply closes, as of sentAt, the reply task of a business
// reply the network took. A reply that never went leaves the task open.
func (s *Store) SettleSentBusinessReply(ctx context.Context, reply ids.ActivityID, sentAt time.Time) error {
	var link *ids.UUID
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT business_chat_link_id FROM activity
			WHERE id = @reply_id AND kind = 'message' AND direction = 'outbound'`,
			pgx.StrictNamedArgs{businessReplyArgument: reply}).Scan(&link)
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && link == nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("activities: reading the business account a sent reply answered: %w", err)
	}
	return s.settleBusinessChatAsOf(ctx, *link, reply.UUID, sentAt)
}

// AdoptBusinessReplyEchoTx files a sent business reply under the natural key
// of the account's own copy of it. The copy then replays onto the reply, and
// the conversation holds the message once. It answers whether the reply holds
// that key.
func AdoptBusinessReplyEchoTx(ctx context.Context, tx pgx.Tx, reply ids.ActivityID, key connector.NaturalKey) (bool, error) {
	var held string
	err := tx.QueryRow(ctx, `SELECT coalesce(source_system || ':' || source_id, '') FROM activity
		WHERE id = @reply_id AND kind = 'message' AND direction = 'outbound' AND business_chat_link_id IS NOT NULL
		  AND archived_at IS NULL AND restricted_at IS NULL
		FOR UPDATE`, pgx.StrictNamedArgs{businessReplyArgument: reply}).Scan(&held)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("activities: reading the business reply a copy belongs to: %w", err)
	}
	if held != "" {
		return held == key.SourceSystem+":"+key.SourceID, nil
	}
	filed, err := fileReplyAbsorbingItsCopyTx(ctx, tx, reply, key)
	if err != nil || !filed {
		return false, err
	}
	return true, auditIdentityReKey(ctx, tx, reply, "", key.SourceID)
}

// fileReplyAbsorbingItsCopyTx puts the copy's key on the reply. A copy filed
// on its own first holds the key. It is folded into the reply, as a mail send
// absorbs its captured echo, and the reply takes the key. A holder shaped like
// no copy of the reply keeps the key, and the reply stays as sent.
func fileReplyAbsorbingItsCopyTx(ctx context.Context, tx pgx.Tx, reply ids.ActivityID, key connector.NaturalKey) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	keyErr := fileReplyUnderKeyTx(ctx, sp, reply, key)
	if keyErr == nil {
		return true, sp.Commit(ctx)
	}
	if rbErr := sp.Rollback(ctx); rbErr != nil {
		return false, errors.Join(keyErr, rbErr)
	}
	if constraint, collided := storekit.UniqueViolation(keyErr); !collided || constraint != uqActivitySource {
		return false, keyErr
	}
	copied, found, err := businessReplyCopyOfTx(ctx, tx, reply, key)
	if err != nil || !found {
		return false, err
	}
	if err := foldEchoTx(ctx, tx, reply, copied, key.SourceID); err != nil {
		return false, err
	}
	return true, fileReplyUnderKeyTx(ctx, tx, reply, key)
}

func fileReplyUnderKeyTx(ctx context.Context, tx pgx.Tx, reply ids.ActivityID, key connector.NaturalKey) error {
	if _, err := tx.Exec(ctx, `UPDATE activity SET source_system = @echo_system, source_id = @echo_id WHERE id = @reply_id AND archived_at IS NULL`,
		pgx.StrictNamedArgs{businessReplyArgument: reply, "echo_system": key.SourceSystem, "echo_id": key.SourceID}); err != nil {
		return fmt.Errorf("activities: filing a business reply under its copy's key: %w", err)
	}
	return nil
}

// businessReplyCopyOfTx is the captured message holding key, if it is shaped
// like the account's copy of reply. Such a copy is outbound, on the same
// conversation, and filed after the reply was written.
func businessReplyCopyOfTx(ctx context.Context, tx pgx.Tx, reply ids.ActivityID, key connector.NaturalKey) (ids.ActivityID, bool, error) {
	var copied ids.ActivityID
	err := tx.QueryRow(ctx, `SELECT copy.id FROM activity reply JOIN activity copy
		    ON copy.id <> reply.id AND copy.source_system = @echo_system AND copy.source_id = @echo_id
		   AND copy.kind = 'message' AND copy.direction = 'outbound' AND copy.thread_key = reply.thread_key
		   AND copy.business_chat_link_id IS NOT NULL AND copy.captured_by LIKE 'connector:%'
		   AND copy.created_at >= reply.created_at AND copy.restricted_at IS NULL
		WHERE reply.id = @reply_id AND reply.restricted_at IS NULL`,
		pgx.StrictNamedArgs{businessReplyArgument: reply, "echo_system": key.SourceSystem, "echo_id": key.SourceID}).Scan(&copied)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.ActivityID{}, false, nil
	}
	if err != nil {
		return ids.ActivityID{}, false, fmt.Errorf("activities: finding the account's copy of a business reply: %w", err)
	}
	return copied, true, nil
}
