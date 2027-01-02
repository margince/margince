// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A colleague's answer to "who wrote this?", and the provider's echo of the
// question. Neither is a customer's message. Both are used up where they
// arrive: nothing is filed for them, they create no contact, and their stored
// original is deleted. FileChatMessage asks this before it routes anything.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ErrChatMessageConsumed answers a message that was a colleague's answer to a
// question, or the provider's echo of one. It is skipped, so the stored original
// is destroyed and nothing is filed.
var ErrChatMessageConsumed = fmt.Errorf("capture: the message answers or echoes a question about forwarded messages: %w", connector.ErrSkip)

// ErrHeldForwardGone answers a filing of a held forward that was archived, erased
// or filed already when the ensure took its lock. Nothing was written, and the
// caller skips the forward.
var ErrHeldForwardGone = errors.New("capture: the forward is no longer held")

// clarificationHandler is implemented by a Sink that can recognise a question's
// answer or echo.
type clarificationHandler interface {
	HandleClarification(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error)
}

// handleClarification reports whether the message was used up as an answer or an
// echo. A sink that cannot tell files every message as ordinary correspondence.
func handleClarification(ctx context.Context, sink connector.Sink, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	handler, ok := sink.(clarificationHandler)
	if !ok {
		return false, nil
	}
	return handler.HandleClarification(ctx, binding, msg)
}

// HandleClarification recognises the provider's echo of a question this system
// sent and a member's answer to one. It reports whether the message is used up,
// and then the caller files nothing.
func (s *Sink) HandleClarification(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	if msg.Direction == connector.DirectionOutbound {
		consumed, err := s.consumeEcho(ctx, binding, msg)
		if err != nil || consumed || s.members == nil || binding.Ownership != connector.ChatOwnedByWorkspace {
			return consumed, err
		}
		return s.consumeOwnMessage(ctx, binding, msg)
	}
	if msg.Forward != nil || s.members == nil || binding.Ownership != connector.ChatOwnedByWorkspace {
		return false, nil
	}
	if identity, name, named := customerNamedBy(binding, msg); named && s.channelEnsurer != nil {
		if answered, err := s.consumeAnswer(ctx, binding, msg, identity, name); err != nil || answered {
			return answered, err
		}
	}
	if msg.SharedContact == nil {
		if chose, err := s.consumeChoice(ctx, binding, msg); err != nil || chose {
			return chose, err
		}
	}
	if binding.Provider == zalo.Provider && msg.SharedContact == nil {
		quoted, err := s.quotesClarification(ctx, binding, msg)
		if err != nil || !quoted {
			return false, err
		}
	}
	return s.consumeOwnMessage(ctx, binding, msg)
}

// consumeOwnMessage uses up a verified colleague's message that is no code, no
// forward and no usable answer. It is the colleague's talk with the account and
// no customer's correspondence, so it files nothing and makes no contact.
func (s *Sink) consumeOwnMessage(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	var member bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		who, isMember, err := s.members.MemberOf(ctx, tx, binding.Provider, binding.AccountScope, msg.Counterparty.UserID)
		if err != nil || !isMember {
			return err
		}
		member = true
		if msg.Direction != connector.DirectionOutbound {
			if err := answerOwnTextTx(ctx, tx, binding, msg, who); err != nil {
				return err
			}
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
	return member, err
}

// hintLimit bounds the hints one batch gets. Each reply that names no customer
// earns one, up to this many, so two automatic accounts cannot answer each other
// without end.
const hintLimit = 3

// noteHintOwedTx flags the asked batches of one colleague on one account that
// have hints left as owed one. The reply's receipt keeps a reply delivered twice
// from spending two.
func noteHintOwedTx(ctx context.Context, tx pgx.Tx, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID) error {
	if recorded, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeHint}); err != nil || !recorded {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE raw_capture r SET ask_hint_due_at = now()
		  FROM activity a
		 WHERE a.raw_capture_id = r.id AND r.held_by = $1 AND r.held_connection IS NOT DISTINCT FROM $2
		   AND (r.ask_sent_at IS NOT NULL OR r.ask_claimed_at IS NOT NULL) AND r.ask_hint_count < $3 AND `+pendingforward.Predicate("a"),
		member, nullable(binding.Connection), hintLimit)
	if err != nil {
		return fmt.Errorf("capture: noting that a hint is owed: %w", err)
	}
	return nil
}

// namesColleague says the customer an answer names is a verified member of the
// workspace: the colleague's own card, another colleague's, or a colleague's
// number. Filing on one would make a colleague a contact.
func (s *Sink) namesColleague(ctx context.Context, identity connector.ChannelIdentity) (bool, error) {
	var colleague bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		_, colleague, err = s.members.MemberOf(ctx, tx, identity.Provider, identity.AccountScope, identity.ChannelUserID)
		return err
	})
	return colleague, err
}

// refuseColleagueAnswer uses up an answer that names a colleague. The batch
// stays held.
func (s *Sink) refuseColleagueAnswer(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID) error {
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := noteHintOwedTx(ctx, tx, binding, msg, member); err != nil {
			return err
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
}

// consumeEcho uses up the provider's copy of a question or answer this system sent.
// The source id names the chat, because a filed forward has left its thread.
func (s *Sink) consumeEcho(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	var echoed bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM raw_capture r
			 JOIN activity a ON a.raw_capture_id = r.id
			 WHERE r.held_by IS NOT NULL AND r.held_connection IS NOT DISTINCT FROM @connection
			   AND (@question = ANY(r.ask_message_ids) OR (@legacy = ANY(r.ask_message_ids) AND starts_with(a.source_id, @chat)))
			   AND coalesce(r.ask_sent_at, r.ask_claimed_at, r.ask_acked_at) > now() - make_interval(secs => @window))`,
			pgx.StrictNamedArgs{
				"connection": nullable(binding.Connection),
				"question":   clarifyMessageKey(binding.Provider, chatKeys(binding, msg).ThreadKey, msg.IdempotencyKey),
				"window":     pendingforward.Window.Seconds(), "legacy": msg.IdempotencyKey,
				sqlArgChat: chatSourcePrefix(binding, msg),
			}).Scan(&echoed); err != nil {
			return fmt.Errorf("capture: looking for the question an echo copies: %w", err)
		}
		if !echoed {
			var err error
			if echoed, err = isNoticeTx(ctx, tx, binding, msg, msg.IdempotencyKey); err != nil {
				return err
			}
		}
		if !echoed || msg.StoredOriginal.IsZero() {
			return nil
		}
		return DeleteRawCaptureTx(ctx, tx, msg.StoredOriginal)
	})
	return echoed, err
}

// chatSourcePrefix starts the source id of every message of msg's chat, wherever
// the message is filed.
func chatSourcePrefix(binding connector.ChatBinding, msg connector.ChatMessage) string {
	return binding.KeyScope + ":" + msg.ConversationID + ":"
}

func clarifyMessageKey(provider, thread, message string) string {
	return thread + ":" + chatMessageID(provider, message)
}

// chatMessageID is a sent message's id in the form its echo and a quote carry.
func chatMessageID(provider, message string) string {
	if provider == zalo.Provider {
		return zalo.ChatKeyPart(message)
	}
	return message
}

func nullable(id ids.UUID) *ids.UUID {
	if id.IsZero() {
		return nil
	}
	return &id
}

// askedMessage is one held forward of a batch the account has asked about.
type askedMessage struct {
	batch      ids.UUID
	askIDs     []string
	askedAt    time.Time
	activity   ids.UUID
	capturedBy string
	source     string
	pending    bool
}

// consumeAnswer files the batch a member's answer names, or asks the member
// which one they mean. It reports false when the message is no answer: the
// sender is no member, or no question about their forwards is waiting.
func (s *Sink) consumeAnswer(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage,
	identity connector.ChannelIdentity, name string,
) (bool, error) {
	var member ids.UUID
	var asked []askedMessage
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var isMember bool
		var err error
		member, isMember, err = s.members.MemberOf(ctx, tx, binding.Provider, binding.AccountScope, msg.Counterparty.UserID)
		if err != nil || !isMember {
			return err
		}
		asked, err = askedMessagesTx(ctx, tx, member, binding, msg)
		return err
	})
	if err != nil || member.IsZero() || len(asked) == 0 {
		return false, err
	}
	quoted := msg.ReplyToID
	if quoted != "" {
		quoted = clarifyMessageKey(binding.Provider, chatKeys(binding, msg).ThreadKey, quoted)
	}
	target, quotesAsked, ambiguous := answeredBatch(asked, quoted, msg.ReplyToID)
	switch {
	case ambiguous:
		return true, s.askWhichBatch(ctx, binding, msg, member)
	case len(target) == 0:
		return s.consumeLateAnswer(ctx, binding, msg, member, asked, quotesAsked)
	}
	colleague, err := s.namesColleague(ctx, identity)
	if err != nil {
		return false, err
	}
	if colleague {
		return true, s.refuseColleagueAnswer(ctx, binding, msg, member)
	}
	alike, err := s.namesakes(ctx, member, identity, name)
	if err != nil {
		return false, err
	}
	if len(alike) > 0 {
		return true, s.askWhichContact(ctx, binding, msg, member, target, identity, name, alike)
	}
	return true, s.fileAnswered(ctx, binding, msg, member, target, identity, name, answerFiling{})
}

// consumeLateAnswer uses up an answer to a batch filed already. One that quotes
// nothing means the newest, unless forwards not yet asked about could be meant.
func (s *Sink) consumeLateAnswer(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID,
	asked []askedMessage, quotesAsked bool,
) (late bool, err error) {
	late = quotesAsked
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if !quotesAsked {
			if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM raw_capture r JOIN activity a ON a.raw_capture_id = r.id
				WHERE r.held_by = $1 AND r.held_connection IS NOT DISTINCT FROM $2 AND `+pendingforward.Predicate("a")+`)`,
				member, nullable(binding.Connection)).Scan(&late); err != nil {
				return fmt.Errorf("capture: asking whether forwards wait for their question: %w", err)
			}
		}
		if !late {
			return nil
		}
		settled := quotedOrNewest(asked, clarifyMessageKey(binding.Provider, chatKeys(binding, msg).ThreadKey, msg.ReplyToID), msg.ReplyToID)
		if _, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeSettled, forward: settled.activity}); err != nil {
			return err
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
	return late, err
}

// quotedOrNewest is a message of the question an answer quotes, or of the newest.
func quotedOrNewest(asked []askedMessage, quoted, legacy string) askedMessage {
	for _, m := range asked {
		if hasClarifyQuote(m.askIDs, quoted, legacy) {
			return m
		}
	}
	return asked[0]
}

// askedMessagesTx lists the forwards of one member in one chat that a
// question was sent about, newest first. It reads back as far as a held forward
// lives. The account's answer about a batch names that batch as its question does.
func askedMessagesTx(ctx context.Context, tx pgx.Tx, member ids.UUID, binding connector.ChatBinding, msg connector.ChatMessage) ([]askedMessage, error) {
	rows, err := tx.Query(ctx, `
		SELECT r.ask_batch_id,
		       r.ask_message_ids || ARRAY(SELECT @thread || ':' || n.message_id FROM capture_chat_notice n
		          JOIN activity told ON told.id = n.activity_id JOIN raw_capture told_raw ON told_raw.id = told.raw_capture_id
		         WHERE told_raw.ask_batch_id = r.ask_batch_id AND n.message_id IS NOT NULL),
		       coalesce(r.ask_sent_at, r.ask_claimed_at), a.id, a.captured_by, coalesce(a.source, ''),
		       (`+pendingforward.Predicate("a")+`)
		  FROM raw_capture r JOIN activity a ON a.raw_capture_id = r.id
		 WHERE r.held_by = @member AND r.held_connection IS NOT DISTINCT FROM @connection AND (r.ask_sent_at IS NOT NULL OR r.ask_claimed_at IS NOT NULL)
		   AND starts_with(a.source_id, @chat)
		   AND coalesce(r.ask_sent_at, r.ask_claimed_at) > now() - make_interval(secs => @window)
		 ORDER BY coalesce(r.ask_sent_at, r.ask_claimed_at) DESC, a.id`, pgx.StrictNamedArgs{
		"member": member, "connection": nullable(binding.Connection), sqlArgChat: chatSourcePrefix(binding, msg),
		"thread": chatKeys(binding, msg).ThreadKey, "window": pendingforward.Window.Seconds(),
	})
	if err != nil {
		return nil, fmt.Errorf("capture: reading the questions asked about forwards: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (askedMessage, error) {
		var m askedMessage
		err := row.Scan(&m.batch, &m.askIDs, &m.askedAt, &m.activity, &m.capturedBy, &m.source, &m.pending)
		return m, err
	})
}

// answeredBatch picks the messages an answer is for. An answer that quotes a
// question is bound to that question's batch, filed or not. An answer that
// quotes none is bound to the one batch that waits. Several waiting batches and
// no quote bind to nothing, and the caller asks which is meant. The messages it
// returns are the ones still held. quotesAsked says the answer quoted a question
// of ours, so an empty target means the batch was filed already.
func answeredBatch(asked []askedMessage, quoted, legacy string) (target []askedMessage, quotesAsked, ambiguous bool) {
	if quoted != "" {
		var matched ids.UUID
		found := false
		for _, m := range asked {
			if hasClarifyQuote(m.askIDs, quoted, legacy) {
				if found && matched != m.batch {
					return nil, true, slices.ContainsFunc(asked, func(m askedMessage) bool {
						return m.pending && hasClarifyQuote(m.askIDs, quoted, legacy)
					})
				}
				matched, found = m.batch, true
			}
		}
		if found {
			return pendingOf(asked, matched), true, false
		}
	}
	waiting := map[ids.UUID]bool{}
	var only ids.UUID
	for _, m := range asked {
		if m.pending {
			waiting[m.batch] = true
			only = m.batch
		}
	}
	switch len(waiting) {
	case 0:
		return nil, false, false
	case 1:
		return pendingOf(asked, only), false, false
	}
	return nil, false, true
}

// Legacy ids have no thread prefix; their caller reads only the current chat.
func hasClarifyQuote(questions []string, quoted, legacy string) bool {
	return slices.Contains(questions, quoted) || (legacy != "" && slices.Contains(questions, legacy))
}

func pendingOf(asked []askedMessage, batch ids.UUID) []askedMessage {
	var out []askedMessage
	for _, m := range asked {
		if m.batch == batch && m.pending {
			out = append(out, m)
		}
	}
	return out
}

// askWhichBatch notes that the member is owed one question that lists the
// batches waiting for them, and uses up their answer. The question goes out
// from the sweep, not from the webhook.
func (s *Sink) askWhichBatch(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID) error {
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		noted, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticePick})
		if err != nil {
			return err
		}
		if !noted {
			return deleteReply(ctx, tx, msg.StoredOriginal)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE raw_capture r SET ask_followup_at = coalesce(r.ask_followup_at, now())
			  FROM activity a
			 WHERE a.raw_capture_id = r.id AND r.held_by = $1 AND r.held_connection IS NOT DISTINCT FROM $2
			   AND (r.ask_sent_at IS NOT NULL OR r.ask_claimed_at IS NOT NULL) AND `+pendingforward.Predicate("a"), member, nullable(binding.Connection)); err != nil {
			return fmt.Errorf("capture: noting that a follow-up question is owed: %w", err)
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
}

// fileAnswered files each held message of the batch on the customer the answer
// names, as the member who forwarded them, then uses up the answer. A message
// that expired or that the member filed by hand since it was read is left alone.
// An answer with nothing left to file is used up all the same, since the
// forwards it answers are gone. filing is what the member chose, if asked.
func (s *Sink) fileAnswered(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID, batch []askedMessage,
	identity connector.ChannelIdentity, name string, filing answerFiling,
) error {
	ctx, err := memberActing(ctx, binding, member)
	if err != nil {
		return err
	}
	var ensured []ids.UUID
	withheld := false
	for _, m := range batch {
		// A held forward may have expired or been filed by hand since it was read.
		if held, err := s.stillHeld(ctx, m.activity); err != nil || !held {
			if err != nil {
				return err
			}
			continue
		}
		out, err := s.channelEnsurer.EnsureChannelCounterparty(ctx, EnsureChannelRequest{
			Identity: identity, DisplayName: name, ActivityID: m.activity, Source: m.source, CapturedBy: m.capturedBy, RequireHeld: true,
			ReviewNameCollision: !filing.decided, Chosen: filing.chosen, BindChosen: filing.bind, Decided: filing.decided,
		})
		if errors.Is(err, ErrHeldForwardGone) {
			continue
		}
		if errors.Is(err, ErrChosenContactGone) {
			if len(ensured) == 0 {
				return err
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("capture: filing a held forward on the customer the member named: %w", err)
		}
		ensured = append(ensured, m.activity)
		withheld = withheld || out.IdentityWithheld
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := noteAnswerTx(ctx, tx, binding, msg, member, batch, ensured, withheld); err != nil {
			return err
		}
		// The customer a choice was kept for is no longer needed once it is filed.
		if _, err := tx.Exec(ctx, `UPDATE raw_capture r SET ask_choice_user = NULL, ask_choice_name = NULL, ask_choice_contacts = NULL, ask_choice_at = NULL
			  FROM activity a WHERE a.raw_capture_id = r.id AND a.id = ANY($1) AND r.ask_choice_user IS NOT NULL`, activitiesOf(batch)); err != nil {
			return fmt.Errorf("capture: forgetting the customer a choice was kept for: %w", err)
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
}

// stillHeld locks one held forward and says it is still held. The lock waits
// out a purge that has begun on it.
func (s *Sink) stillHeld(ctx context.Context, activity ids.UUID) (bool, error) {
	var held bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var id ids.UUID
		err := tx.QueryRow(ctx, `SELECT a.id FROM activity a WHERE a.id = $1 AND `+pendingforward.Predicate("a")+` FOR UPDATE OF a`, activity).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		held = err == nil
		return err
	})
	return held, err
}

func deleteReply(ctx context.Context, tx pgx.Tx, reply ids.UUID) error {
	if reply.IsZero() {
		return nil
	}
	return DeleteRawCaptureTx(ctx, tx, reply)
}

// memberActing is the context the member's forwards are filed under, so each
// names them as its submitter.
func memberActing(ctx context.Context, binding connector.ChatBinding, member ids.UUID) (context.Context, error) {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return ctx, errors.New("capture: an answer arrived with no connector on the context")
	}
	actor.UserID = member
	return chatActingContext(principal.WithActor(ctx, actor), binding)
}
