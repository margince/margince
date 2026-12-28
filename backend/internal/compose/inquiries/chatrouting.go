// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package inquiries

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/carddoer"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// ChatRouting hands a business account's new conversation to a reader of the
// account, the way Routing hands out a website inquiry. The customer's owner
// keeps it, else the plan's colleagues get it, else its coordinator.
type ChatRouting struct {
	db       *database.DB
	replies  *activities.Store
	records  *contacts.Store
	channels *capture.ChannelStore
	// network names a chat provider id as a member reads it.
	network func(provider string) string
	// asHolder reads as the colleague a chat is handed to, who reads its notice.
	asHolder carddoer.ColleagueAuthority
}

// NewChatRouting writes reply tasks and contact owners through their modules,
// and asks channels who reads an account.
func NewChatRouting(db *database.DB, records *contacts.Store, channels *capture.ChannelStore, network func(provider string) string, asHolder carddoer.ColleagueAuthority) ChatRouting {
	return ChatRouting{db: db, replies: activities.NewStore(db), records: records, channels: channels, network: network, asHolder: asHolder}
}

var _ automation.ChatConversations = ChatRouting{}

// ReplyAccount is activities.Store.BusinessReplyAccount.
func (r ChatRouting) ReplyAccount(ctx context.Context, task ids.UUID) (account ids.UUID, waiting bool, err error) {
	return r.replies.BusinessReplyAccount(ctx, task)
}

// Readers is capture.ChannelStore.ChatAccountReaders.
func (r ChatRouting) Readers(ctx context.Context, account ids.UUID) ([]ids.UUID, error) {
	return r.channels.ChatAccountReaders(ctx, account)
}

// Validate refuses a plan that names a colleague outside the account's reader
// team, whether the account is held or shared.
func (r ChatRouting) Validate(ctx context.Context, policy connectorsapi.ChatConversationPolicy) error {
	pool := chatPool(policy)
	readers, err := r.channels.BusinessChatReaders(ctx, ids.UUID(policy.ChatAccountId), append(pool, ids.UUID(policy.CoordinatorId)))
	if err != nil {
		return err
	}
	for _, id := range pool {
		if !readers[id] {
			return &automation.ParamError{Field: "params.routing.owners", Reason: "must be members of the account's reader team who can hold work"}
		}
	}
	if !readers[ids.UUID(policy.CoordinatorId)] {
		return &automation.ParamError{Field: "params.coordinator_id", Reason: "must be a member of the account's reader team who can hold work"}
	}
	return nil
}

// HandOut gives the task its holder and due date, under the account's lock.
// A customer with no owner gets a colleague the plan chose as owner when
// mayOwnCustomer allows it. The coordinator only reviews, so the customer
// stays unowned.
func (r ChatRouting) HandOut(ctx context.Context, task ids.UUID, policy connectorsapi.ChatConversationPolicy, mayOwnCustomer bool) (automation.ChatHandOut, error) {
	var out automation.ChatHandOut
	run := func() error {
		out = automation.ChatHandOut{}
		return r.db.Tx(ctx, func(tx pgx.Tx) error {
			reply, open, err := r.replies.LockBusinessReplyTx(ctx, tx, ids.UUID(policy.ChatAccountId), task)
			if err != nil || !open {
				out.Reason = automation.ChatHandOutUnavailable
				return err
			}
			customer, err := r.lockCustomer(ctx, tx, reply.Contact)
			if err != nil {
				return err
			}
			candidates := append(chatPool(policy), ids.UUID(policy.CoordinatorId))
			if customer.owner != nil {
				candidates = append(candidates, *customer.owner)
			}
			takers, err := r.replies.BusinessReplyTakersTx(ctx, tx, reply, candidates)
			if err != nil {
				return err
			}
			out = chooseChatHolder(policy, customer.owner, takers)
			if out.Holder.IsZero() {
				return nil
			}
			var unowned ids.UUID
			if mayOwnCustomer && out.Reason == chatReasonColleague && customer.owner == nil {
				unowned = customer.id
			}
			return r.give(ctx, tx, policy, reply, unowned, out.Holder)
		})
	}
	return out, storekit.RetryLockCycles(ctx, run)
}

// chatCustomer is the live contact a reply task is filed on, locked for the
// hand-out. A zero id means the task names no live contact.
type chatCustomer struct {
	id    ids.UUID
	owner *ids.UUID
}

func (r ChatRouting) lockCustomer(ctx context.Context, tx pgx.Tx, contact ids.UUID) (chatCustomer, error) {
	if contact.IsZero() {
		return chatCustomer{}, nil
	}
	owner, live, err := r.records.LockContactOwnerTx(ctx, tx, contact)
	if err != nil || !live {
		return chatCustomer{}, err
	}
	return chatCustomer{id: contact, owner: owner}, nil
}

// give assigns the reply task to holder, and makes holder the owner of the
// unowned customer when that id is not zero.
func (r ChatRouting) give(ctx context.Context, tx pgx.Tx, policy connectorsapi.ChatConversationPolicy, reply activities.BusinessReply, unowned, holder ids.UUID) error {
	if !unowned.IsZero() {
		if _, err := r.records.OwnUnownedContactTx(ctx, tx, unowned, holder); err != nil {
			return err
		}
	}
	due, timed, err := automation.ChatConversationDueAt(policy, reply.ReceivedAt, reply.Provider)
	if err != nil {
		return err
	}
	if err := r.replies.AssignBusinessReplyTx(ctx, tx, reply, holder, due, timed); err != nil {
		return err
	}
	text, err := r.chatNoticeText(ctx, tx, reply, holder)
	if err != nil {
		return err
	}
	return tellChatHolder(ctx, tx, reply, holder, text)
}

// chatNoticeText names the waiting contact and the network they wrote on,
// each when it is known to holder.
func (r ChatRouting) chatNoticeText(ctx context.Context, tx pgx.Tx, reply activities.BusinessReply, holder ids.UUID) (*systemtext.Message, error) {
	text := &systemtext.Message{Version: 1, Subject: systemtext.Sentence("notice.chat_reply_assigned.subject"), Body: systemtext.Sentence("notice.chat_reply_assigned.body")}
	if !reply.Contact.IsZero() {
		name, err := r.contactNameFor(ctx, tx, holder, reply.Contact)
		if err != nil {
			return nil, err
		}
		if name != "" {
			text.Subject = systemtext.Sentence("notice.chat_reply_assigned.subject_named", systemtext.Text(name))
		}
	}
	if network := r.network(reply.Provider); network != "" {
		text.Body = systemtext.Sentence("notice.chat_reply_assigned.body_on", systemtext.Text(network))
	}
	return text, nil
}

// contactNameFor reads the contact's name under holder's own grants, not the
// plan owner's, and is empty for a contact holder may not open.
func (r ChatRouting) contactNameFor(ctx context.Context, tx pgx.Tx, holder, contact ids.UUID) (string, error) {
	var names map[ids.UUID]string
	asHolder, err := r.asHolder(ctx, holder)
	if err == nil {
		names, err = r.records.ContactNamesTx(asHolder, tx, []ids.ContactID{ids.From[ids.ContactKind](contact)})
	}
	if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) {
		return "", nil
	}
	return names[contact], err
}

// tellChatHolder puts the handed-out chat in the holder's notifications, so it
// does not wait unseen until they open the Worklist.
func tellChatHolder(ctx context.Context, tx pgx.Tx, reply activities.BusinessReply, holder ids.UUID, text *systemtext.Message) error {
	subject, body := text.Subject, text.Body
	target := notices.Target{Type: string(datasource.EntityActivity), ID: reply.Task}
	if !reply.Contact.IsZero() {
		target = notices.Target{Type: string(datasource.EntityContact), ID: reply.Contact}
	}
	_, err := notices.NewStore(nil).CreateTx(ctx, tx, notices.NewNotice{
		Recipient: ids.From[ids.UserKind](holder), Kind: notices.KindChatReplyAssigned,
		Subject: systemtext.Canonical(subject, textlang.English), Body: systemtext.Canonical(body, textlang.English),
		SystemText: text,
		DedupeKey:  fmt.Sprintf("chat-reply-assigned:%s:%s", reply.Task, holder),
		Target:     target,
	})
	if err != nil {
		return fmt.Errorf("telling the holder of a customer chat: %w", err)
	}
	return nil
}

const (
	chatReasonOwner       = "existing_owner"
	chatReasonColleague   = "plan_colleague"
	chatReasonCoordinator = "coordinator_review"
)

// chooseChatHolder is the plan's order. First comes the customer's owner who
// may take the task. Then comes the colleague of the pool who holds the fewest
// open reply tasks of the account, then the coordinator. Someone who left the reader team or
// the company is not a taker, so the next step is tried.
func chooseChatHolder(policy connectorsapi.ChatConversationPolicy, owner *ids.UUID, takers map[ids.UUID]int) automation.ChatHandOut {
	if owner != nil {
		if _, takes := takers[*owner]; takes {
			return automation.ChatHandOut{Holder: *owner, Reason: chatReasonOwner}
		}
	}
	if policy.Mode != commonapi.WebsiteInquiryModeCoordinator {
		pool := make([]ids.UserID, 0, len(chatPool(policy)))
		held := map[ids.UserID]int{}
		for _, id := range chatPool(policy) {
			user := ids.From[ids.UserKind](id)
			pool = append(pool, user)
			held[user] = takers[id]
		}
		if chosen, ok := contacts.RoundRobin(pool, held, func(id ids.UserID) bool { _, takes := takers[id.UUID]; return takes }); ok {
			return automation.ChatHandOut{Holder: chosen.UUID, Reason: chatReasonColleague}
		}
	}
	if _, takes := takers[ids.UUID(policy.CoordinatorId)]; takes {
		return automation.ChatHandOut{Holder: ids.UUID(policy.CoordinatorId), Reason: chatReasonCoordinator}
	}
	return automation.ChatHandOut{Reason: automation.ChatHandOutNoReader}
}

func chatPool(policy connectorsapi.ChatConversationPolicy) []ids.UUID {
	if policy.Routing.Owners == nil {
		return nil
	}
	pool := make([]ids.UUID, 0, len(*policy.Routing.Owners))
	for _, id := range *policy.Routing.Owners {
		pool = append(pool, ids.UUID(id))
	}
	return pool
}
