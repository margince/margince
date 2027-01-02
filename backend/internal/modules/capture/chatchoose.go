// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A colleague who names a customer sharing a name with contacts they may see is
// asked which one it is. The reply picks one by number, or asks for a new one.
// Nothing is filed and no contact is made before that reply.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// maxChoices bounds the contacts one question lists, and maxChoiceNameRunes
// the card's name kept while the colleague chooses.
const (
	maxChoices         = 5
	maxChoiceNameRunes = 200
)

// ErrChosenContactGone answers a filing on a contact archived since it was
// chosen. Nothing was filed, and the colleague is asked again.
var ErrChosenContactGone = errors.New("capture: the chosen contact is archived")

// ContactChoices answers, with one member's own rights, which contacts the
// customer an answer names could be.
type ContactChoices interface {
	// Namesakes lists the contacts the member may see that are named alike, the
	// last active first. It is empty when a contact already holds the account.
	Namesakes(ctx context.Context, member ids.UUID, customer connector.ChannelIdentity, name string, limit int) ([]ids.UUID, error)
	// Chosen is the live contact the member's pick stands for now, zero when it
	// is archived or hidden from them. editable says they may change it.
	Chosen(ctx context.Context, member, contact ids.UUID) (settled ids.UUID, editable bool, err error)
}

// WithContactChoices returns a copy that asks which contact a namesake answer
// means. A sink with none files every answer on the contact the ensure finds.
func (s *Sink) WithContactChoices(choices ContactChoices) *Sink {
	c := *s
	c.choices = choices
	return &c
}

// answerFiling is what a colleague decided about the customer they named. The
// zero value lets the ensure find or make the contact, as for no question.
type answerFiling struct {
	chosen  ids.UUID
	bind    bool
	decided bool
}

func (s *Sink) namesakes(ctx context.Context, member ids.UUID, customer connector.ChannelIdentity, name string) ([]ids.UUID, error) {
	if s.choices == nil {
		return nil, nil
	}
	alike, err := s.choices.Namesakes(ctx, member, customer, name, maxChoices)
	if err != nil {
		return nil, fmt.Errorf("capture: listing the contacts named like the customer: %w", err)
	}
	return alike, nil
}

// askWhichContact keeps the customer on the batch's held forwards and notes the
// question the member is owed, then uses up the answer. A redelivered answer
// changes nothing.
func (s *Sink) askWhichContact(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID,
	batch []askedMessage, customer connector.ChannelIdentity, name string, alike []ids.UUID,
) error {
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		// Under the erasure's own lock, a customer erased since the namesakes were
		// read is never kept. The reply is used up, and the set expires unfiled.
		erased, err := customerErasedTx(ctx, tx, customer)
		if err != nil || erased {
			return errors.Join(err, deleteReply(ctx, tx, msg.StoredOriginal))
		}
		noted, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeChoose, forward: batch[0].activity})
		if err != nil {
			return err
		}
		if noted {
			if _, err := tx.Exec(ctx, `UPDATE raw_capture r SET ask_choice_user = $2, ask_choice_name = $3, ask_choice_contacts = $4, ask_choice_retold_at = NULL, ask_choice_at = now()
				  FROM activity a WHERE a.raw_capture_id = r.id AND a.id = ANY($1) AND `+pendingforward.Predicate("a"),
				activitiesOf(batch), customer.ChannelUserID, textcut.Runes(name, maxChoiceNameRunes), alike); err != nil {
				return fmt.Errorf("capture: keeping the contacts a member chooses between: %w", err)
			}
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
}

// customerErasedTx locks the customer's accounts against an erasure and says
// whether one already suppressed them.
func customerErasedTx(ctx context.Context, tx pgx.Tx, customer connector.ChannelIdentity) (bool, error) {
	keys := storekit.ChannelSubjectKeys(customer)
	if err := storekit.LockSubjectKeys(ctx, tx, keys, nil); err != nil {
		return false, fmt.Errorf("capture: locking the customer against an erasure: %w", err)
	}
	erased, err := storekit.ChannelSubjectSuppressed(ctx, tx, keys)
	if err != nil {
		return false, fmt.Errorf("capture: checking the customer was not erased: %w", err)
	}
	return erased, nil
}

// choiceForward is one held forward of a batch waiting for its contact.
type choiceForward struct {
	askedMessage
	customer, name string
	contacts       []ids.UUID
	retold, quoted bool
	// staleQuote says the reply quotes a question of the batch asked before its
	// list was replaced.
	staleQuote bool
	// ownQuote says the reply quotes any message sent about the batch, such as
	// its first question.
	ownQuote bool
}

// consumeChoice takes a member's reply to the question which contact is meant.
// A number files the batch there, and a word for new files it on a new contact.
// Anything else repeats the choices once. It reports false when no choice waits.
func (s *Sink) consumeChoice(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage) (bool, error) {
	if s.choices == nil {
		return false, nil
	}
	in, err := s.readChoiceReply(ctx, binding, msg)
	if err != nil || len(in.waiting) == 0 {
		return false, err
	}
	member, waiting := in.member, in.waiting
	// A redelivered reply, or one to a question whose set is filed, answers no
	// other batch.
	if in.used || !in.settled.IsZero() {
		return true, s.useUpSettledReply(ctx, binding, msg, member, in.settled)
	}
	// Zalo marks no forwards, so an unquoted message is a submission there and
	// must reach the hold. A reply quoting another set's message answers that set.
	if (binding.Provider == zalo.Provider || msg.ReplyToID != "") && !anyQuoted(waiting) {
		return false, nil
	}
	// Unquoted, a number could answer any of several waiting sets, so the member
	// is asked which set they mean, as for the first question.
	if !anyQuoted(waiting) && severalBatches(waiting) {
		return true, s.askWhichBatch(ctx, binding, msg, member)
	}
	return true, s.answerChoice(ctx, binding, msg, member, chosenBatch(waiting))
}

// answerChoice applies the member's reply to the one batch it answers.
func (s *Sink) answerChoice(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID, batch []choiceForward) error {
	first := batch[0]
	// A reply to a question whose list was replaced since reads no number from it.
	if !first.quoted && first.staleQuote {
		return s.askAgain(ctx, binding, msg, member, batch, first.contacts)
	}
	customer := customerIdentity(binding, first.customer)
	pick, fresh := parseChoice(msg.Body, len(first.contacts))
	filing := answerFiling{decided: true}
	if pick > 0 {
		filed, alike, err := s.fileOnPick(ctx, binding, msg, member, batch, customer, first.contacts[pick-1])
		switch {
		case filed || err != nil:
			return err
		case len(alike) > 0:
			return s.askAgain(ctx, binding, msg, member, batch, alike)
		}
		fresh, filing = true, answerFiling{}
	}
	if fresh {
		return s.fileAnswered(ctx, binding, msg, member, askedOf(batch), customer, first.name, filing)
	}
	return s.askAgain(ctx, binding, msg, member, batch, nil)
}

// fileOnPick files the batch on the contact the member picked. When the pick
// went away before or during the filing, it reports the namesakes left to offer.
// With none left, the answer files as if none had been there.
func (s *Sink) fileOnPick(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID,
	batch []choiceForward, customer connector.ChannelIdentity, picked ids.UUID,
) (filed bool, alike []ids.UUID, err error) {
	chosen, bind, err := s.choices.Chosen(ctx, member, picked)
	if err != nil {
		return false, nil, fmt.Errorf("capture: checking the contact a member chose: %w", err)
	}
	if !chosen.IsZero() {
		err = s.fileAnswered(ctx, binding, msg, member, askedOf(batch), customer, batch[0].name, answerFiling{chosen: chosen, bind: bind, decided: true})
		if !errors.Is(err, ErrChosenContactGone) {
			return true, nil, err
		}
	}
	alike, err = s.namesakes(ctx, member, customer, batch[0].name)
	return false, alike, err
}

// askAgain repeats the choices once, then uses up the reply. A refreshed list
// replaces a pick that went away, and is always told.
func (s *Sink) askAgain(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, member ids.UUID,
	batch []choiceForward, refreshed []ids.UUID,
) error {
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE raw_capture r SET ask_choice_retold_at = now(), ask_choice_contacts = coalesce($2, r.ask_choice_contacts),
			       ask_choice_at = CASE WHEN $2::uuid[] IS NULL OR $2 = r.ask_choice_contacts THEN r.ask_choice_at ELSE now() END
			  FROM activity a WHERE a.raw_capture_id = r.id AND a.id = ANY($1) AND `+pendingforward.Predicate("a")+`
			   AND (r.ask_choice_retold_at IS NULL OR $2::uuid[] IS NOT NULL)`,
			activitiesOf(askedOf(batch)), refreshed)
		if err != nil {
			return fmt.Errorf("capture: noting that the choices were repeated: %w", err)
		}
		if tag.RowsAffected() > 0 {
			if _, err := noteNoticeTx(ctx, tx, binding, msg, owedNotice{member: member, kind: noticeRechoose, forward: batch[0].activity}); err != nil {
				return err
			}
		}
		return deleteReply(ctx, tx, msg.StoredOriginal)
	})
}

// waitingChoicesTx lists the held forwards of one member in one chat whose
// contact is still to be chosen, the newest question first.
func waitingChoicesTx(ctx context.Context, tx pgx.Tx, member ids.UUID, binding connector.ChatBinding, msg connector.ChatMessage) ([]choiceForward, error) {
	quoted := ""
	if msg.ReplyToID != "" {
		quoted = chatMessageID(binding.Provider, msg.ReplyToID)
	}
	rows, err := tx.Query(ctx, `
		SELECT r.ask_batch_id, a.id, a.captured_by, coalesce(a.source, ''), r.ask_choice_user, coalesce(r.ask_choice_name, ''),
		       r.ask_choice_contacts, r.ask_choice_retold_at IS NOT NULL,
		       EXISTS (`+choiceQuestionOfBatchSQL+` AND n.created_at >= r.ask_choice_at),
		       EXISTS (`+choiceQuestionOfBatchSQL+` AND n.created_at < r.ask_choice_at),
		       @ownQuotes AND @quoted <> '' AND (@question = ANY(r.ask_message_ids) OR @legacy = ANY(r.ask_message_ids) OR EXISTS (`+noticeOfBatchSQL+`))
		  FROM raw_capture r JOIN activity a ON a.raw_capture_id = r.id
		 WHERE `+pendingforward.Predicate("a")+` AND r.held_by = @member AND r.held_connection IS NOT DISTINCT FROM @connection
		   AND r.ask_choice_user IS NOT NULL AND starts_with(a.source_id, @chat)
		 ORDER BY r.ask_choice_at DESC, a.id`, pgx.StrictNamedArgs{
		sqlArgMember: member, sqlArgConnection: nullable(binding.Connection), sqlArgChat: chatSourcePrefix(binding, msg), "quoted": quoted,
		"question": clarifyMessageKey(binding.Provider, chatKeys(binding, msg).ThreadKey, msg.ReplyToID), "legacy": msg.ReplyToID,
		// On Zalo a colleague speaks to the account only by quoting it. So there only
		// a quote of the choice question answers the choice.
		"ownQuotes": binding.Provider != zalo.Provider,
	})
	if err != nil {
		return nil, fmt.Errorf("capture: reading the forwards waiting for their contact: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (f choiceForward, err error) {
		err = row.Scan(&f.batch, &f.activity, &f.capturedBy, &f.source, &f.customer, &f.name, &f.contacts, &f.retold, &f.quoted, &f.staleQuote, &f.ownQuote)
		f.pending = true
		return f, err
	})
}

// noticeOfBatchSQL finds the notice with the quoted id among those sent about
// raw_capture r's batch.
const noticeOfBatchSQL = `SELECT 1 FROM capture_chat_notice n JOIN activity told ON told.id = n.activity_id
		                 JOIN raw_capture told_raw ON told_raw.id = told.raw_capture_id
		                WHERE told_raw.ask_batch_id = r.ask_batch_id AND n.message_id = @quoted`

// choiceQuestionOfBatchSQL narrows noticeOfBatchSQL to the batch's choice questions.
const choiceQuestionOfBatchSQL = noticeOfBatchSQL + ` AND n.kind IN ('choose', 'rechoose')`

func anyQuoted(waiting []choiceForward) bool {
	return slices.ContainsFunc(waiting, func(f choiceForward) bool { return f.quoted || f.staleQuote || f.ownQuote })
}

func severalBatches(waiting []choiceForward) bool {
	return slices.ContainsFunc(waiting, func(f choiceForward) bool { return f.batch != waiting[0].batch })
}

// chosenBatch is the batch whose question the reply quotes, else the only one.
func chosenBatch(waiting []choiceForward) []choiceForward {
	batch := waiting[0].batch
	if i := slices.IndexFunc(waiting, func(f choiceForward) bool { return f.quoted }); i >= 0 {
		batch = waiting[i].batch
	} else if i := slices.IndexFunc(waiting, func(f choiceForward) bool { return f.staleQuote }); i >= 0 {
		batch = waiting[i].batch
	} else if i := slices.IndexFunc(waiting, func(f choiceForward) bool { return f.ownQuote }); i >= 0 {
		batch = waiting[i].batch
	}
	var out []choiceForward
	for _, f := range waiting {
		if f.batch == batch {
			out = append(out, f)
		}
	}
	return out
}

// freshWords are the replies that ask for a new contact, in each language the
// question is written in.
var freshWords = []string{"new", "neu", "mới", "moi"}

// parseChoice reads a reply to the question: the number of one of count
// contacts, or a word for a new one. Anything else is neither.
func parseChoice(body string, count int) (pick int, fresh bool) {
	reply := strings.ToLower(strings.TrimRight(strings.TrimSpace(body), ".!"))
	if slices.Contains(freshWords, reply) {
		return 0, true
	}
	if n, err := strconv.Atoi(reply); err == nil && n >= 1 && n <= count {
		return n, false
	}
	return 0, false
}

func askedOf(batch []choiceForward) []askedMessage {
	out := make([]askedMessage, 0, len(batch))
	for _, f := range batch {
		out = append(out, f.askedMessage)
	}
	return out
}

func activitiesOf(batch []askedMessage) []ids.UUID {
	out := make([]ids.UUID, 0, len(batch))
	for _, m := range batch {
		out = append(out, m.activity)
	}
	return out
}

// choiceText words the question which contact a batch's customer is, read from
// any of its forwards still held. A batch filed since, or whose contacts are all
// hidden from the member now, words as empty, and its question is dropped.
func (a *ChatAsker) choiceText(ctx context.Context, words clarifyWords, n dueNotice) (string, error) {
	if n.forward == nil || a.Names == nil {
		return "", nil
	}
	var name string
	var contacts []ids.UUID
	err := a.DB.Tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT coalesce(r.ask_choice_name, ''), r.ask_choice_contacts
			  FROM activity anchor JOIN raw_capture asked ON asked.id = anchor.raw_capture_id
			  JOIN raw_capture r ON r.held_by = asked.held_by AND r.ask_batch_id = asked.ask_batch_id
			  JOIN activity a ON a.raw_capture_id = r.id
			 WHERE anchor.id = $1 AND r.ask_choice_user IS NOT NULL AND `+pendingforward.Predicate("a")+` LIMIT 1`, *n.forward).Scan(&name, &contacts)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil || len(contacts) == 0 {
		return "", wrapChoiceErr(err)
	}
	seen, err := a.Names.Choices(ctx, n.member, contacts)
	if err != nil {
		return "", wrapChoiceErr(err)
	}
	question := chooseQuestion(words, n.kind == noticeRechoose, name, contacts, seen, a.contactLink)
	if question == "" {
		return "", a.forgetChoice(ctx, *n.forward)
	}
	return question, nil
}

// forgetChoice drops a choice none of whose contacts the member may see now. The
// set then waits for their answer again, and a new card files as with no namesake.
func (a *ChatAsker) forgetChoice(ctx context.Context, forward ids.UUID) error {
	return a.DB.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE raw_capture r SET ask_choice_user = NULL, ask_choice_name = NULL, ask_choice_contacts = NULL, ask_choice_at = NULL
			  FROM activity a JOIN raw_capture asked ON asked.id = a.raw_capture_id
			 WHERE a.id = $1 AND r.held_by = asked.held_by AND r.ask_batch_id = asked.ask_batch_id`, forward)
		return wrapChoiceErr(err)
	})
}

func wrapChoiceErr(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("capture: reading the contacts a member chooses between: %w", err)
}
