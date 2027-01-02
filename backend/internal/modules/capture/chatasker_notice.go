// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The answers the sweep sends to members. Each is claimed before the send, and a
// refused or doubtful one is not repeated.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// noticeScanLimit bounds the answers one sweep sends. The rest waits for the next.
const noticeScanLimit = 500

type dueNotice struct {
	id, member ids.UUID
	connection *ids.UUID
	provider   string
	kind       chatNoticeKind
	forward    *ids.UUID
	wrote      time.Time
}

func (n dueNotice) account() ids.UUID {
	if n.connection == nil {
		return ids.Nil
	}
	return *n.connection
}

// sendNotices answers each member on each account.
func (a *ChatAsker) sendNotices(ctx context.Context) error {
	var due []dueNotice
	if err := a.DB.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, member_id, connection_id, channel_provider, kind, activity_id, written_at
			FROM capture_chat_notice WHERE claimed_at IS NULL AND (send_next_at IS NULL OR send_next_at <= now()) ORDER BY id LIMIT $1`, noticeScanLimit)
		if err != nil {
			return fmt.Errorf("capture: reading the answers owed to members: %w", err)
		}
		due, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (n dueNotice, err error) {
			err = row.Scan(&n.id, &n.member, &n.connection, &n.provider, &n.kind, &n.forward, &n.wrote)
			return n, err
		})
		if err != nil {
			return fmt.Errorf("capture: reading the answers owed to members: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	type key struct{ member, connection ids.UUID }
	groups := map[key][]dueNotice{}
	var order []key
	for _, n := range due {
		k := key{n.member, n.account()}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], n)
	}
	var failed error
	for _, k := range order {
		failed = errors.Join(failed, a.answerMember(ctx, groups[k]))
	}
	return failed
}

// answerMember sends what one member on one account is owed. Answers that read
// the same go out as one message, so three plain texts get one reply.
func (a *ChatAsker) answerMember(ctx context.Context, owed []dueNotice) error {
	first := owed[0]
	account, verified, err := a.recipient(ctx, first.provider, first.member)
	if err != nil {
		return err
	}
	coming, err := a.earlyNoteHolds(ctx, owed)
	if err != nil {
		return err
	}
	ready, texts, failed := a.wordNotices(ctx, account.Locale, owed)
	if ready, err = a.claimNotices(ctx, ready); err != nil {
		return errors.Join(failed, err)
	}
	// The answer to a former member is claimed and dropped, never kept for later.
	if connector.AllowChannelSend(connector.PurposeClarification, first.provider, "", connector.SendStanding{RecipientIsVerifiedMember: verified}) != nil {
		return failed
	}
	byMessage := map[string][]ids.UUID{}
	textOf := map[string]string{}
	asks := map[string]bool{}
	var order []string
	for _, n := range ready {
		text := texts[n.id]
		// An early note whose question went out, or whose set was filed, is claimed
		// and dropped: it would promise a question that is not coming. So is a
		// choice whose set was filed, which words as empty.
		if text == "" || pastReplyWindow(n.provider, n.wrote, a.Now()) || (n.kind == noticeEarly && !coming) {
			continue
		}
		// A choice question's message id names its batch for the reply, so two
		// batches never share one message, even when their questions read the same.
		message := text
		if n.asks() {
			message = n.id.String()
		}
		if _, seen := byMessage[message]; !seen {
			order = append(order, message)
			textOf[message], asks[message] = text, n.asks()
		}
		byMessage[message] = append(byMessage[message], n.id)
	}
	for _, message := range order {
		failed = errors.Join(failed, a.sendNotice(ctx, first, account, textOf[message], byMessage[message], asks[message]))
	}
	return failed
}

// asks says the notice asks which contact a batch's customer is.
func (n dueNotice) asks() bool { return n.kind == noticeChoose || n.kind == noticeRechoose }

// earlyNoteHolds says the question an early note among owed promises is still to
// come. A group with no early note needs no read.
func (a *ChatAsker) earlyNoteHolds(ctx context.Context, owed []dueNotice) (coming bool, err error) {
	first := owed[0]
	if !slices.ContainsFunc(owed, func(n dueNotice) bool { return n.kind == noticeEarly }) {
		return false, nil
	}
	err = a.DB.Tx(ctx, func(tx pgx.Tx) (err error) {
		coming, err = questionComingTx(ctx, tx, first.provider, first.member, first.account())
		return err
	})
	return coming, err
}

// wordNotices words each answer before any is claimed. One whose words cannot be
// read now is left out, so it stays owed and the next sweep tries it again.
func (a *ChatAsker) wordNotices(ctx context.Context, locale string, owed []dueNotice) (ready []dueNotice, texts map[ids.UUID]string, failed error) {
	texts = map[ids.UUID]string{}
	for _, n := range owed {
		text, err := a.noticeText(ctx, locale, n)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		texts[n.id] = text
		ready = append(ready, n)
	}
	return ready, texts, failed
}

// claimNotices marks answers as sent before any is, and keeps the ones this sweep
// got.
func (a *ChatAsker) claimNotices(ctx context.Context, owed []dueNotice) ([]dueNotice, error) {
	named := make([]ids.UUID, 0, len(owed))
	for _, n := range owed {
		named = append(named, n.id)
	}
	won := map[ids.UUID]bool{}
	err := a.DB.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE capture_chat_notice SET claimed_at = now() WHERE id = ANY($1) AND claimed_at IS NULL RETURNING id`, named)
		if err != nil {
			return err
		}
		claimed, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		for _, id := range claimed {
			won[id] = true
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("capture: claiming the answers owed to a member: %w", err)
	}
	var mine []dueNotice
	for _, n := range owed {
		if won[n.id] {
			mine = append(mine, n)
		}
	}
	return mine, nil
}

// sendNotice sends one text. A question whose held set waits on its answer is
// sent again after a refusal the network gave for sure.
func (a *ChatAsker) sendNotice(ctx context.Context, to dueNotice, account MemberAccount, text string, notices []ids.UUID, asks bool) error {
	receipt, err := a.send(ctx, to.provider, to.account(), account, text, "notice:"+notices[0].String(), 0)
	if err != nil {
		a.Log.WarnContext(ctx, "capture: an answer to a member was not delivered", "err", err)
		if asks && sendRefusedForNow(err) {
			return a.releaseNotices(ctx, notices, err)
		}
		return nil
	}
	if receipt.ProviderMessageID == "" {
		return nil
	}
	if err := a.DB.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE capture_chat_notice SET message_id = $2 WHERE id = ANY($1)`, notices, chatMessageID(to.provider, receipt.ProviderMessageID))
		return err
	}); err != nil {
		return fmt.Errorf("capture: keeping the id of an answer to a member: %w", err)
	}
	return nil
}

// noticeText words one answer. A message or set that is filed nowhere by now gets
// the guide, whatever was true when the answer was noted.
func (a *ChatAsker) noticeText(ctx context.Context, locale string, n dueNotice) (string, error) {
	words := wordsFor(locale)
	switch n.kind {
	case noticeConfirmed:
		return words.confirmed, nil
	case noticeGuide:
		return words.guide, nil
	case noticeEarly:
		return questionComing(words, n.provider, words.early), nil
	case noticeChoose, noticeRechoose:
		return a.choiceText(ctx, words, n)
	}
	filed, contact, err := a.filedOn(ctx, n.forward)
	if err != nil {
		return "", err
	}
	if filed == 0 {
		return words.guide, nil
	}
	name := ""
	if !contact.IsZero() && a.Names != nil {
		if name, err = a.Names.NameFor(ctx, n.member, contact); err != nil {
			return "", fmt.Errorf("capture: reading the name a member's messages are filed on: %w", err)
		}
	}
	link := ""
	if name != "" {
		link = a.contactLink(contact)
	}
	if n.kind == noticeKept {
		return withLink(filedText(words, noticeFiled, name, filed)+" "+keptText(words, n.provider), link), nil
	}
	return withLink(filedText(words, n.kind, name, filed), link), nil
}

// contactLink is the contact's page in the app, empty with no app address.
func (a *ChatAsker) contactLink(contact ids.UUID) string {
	return mailcopy.Destination(a.PublicBaseURL, mailcopy.RecordFragment("contact", contact.String()))
}

// withLink puts a link on the line after text, so chat apps show it whole.
func withLink(text, link string) string {
	if link == "" {
		return text
	}
	return text + "\n" + link
}

// filedOn counts the messages of the set a forward belongs to that are filed on a
// record, and names the contact. The contact is zero when they are on none or on
// several.
func (a *ChatAsker) filedOn(ctx context.Context, forward *ids.UUID) (filed int, contact ids.UUID, err error) {
	if forward == nil {
		return 0, ids.Nil, nil
	}
	var contacts []ids.UUID
	err = a.DB.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `WITH named AS (
			  SELECT f.id, r.held_by, r.ask_batch_id FROM activity f LEFT JOIN raw_capture r ON r.id = f.raw_capture_id
			   WHERE f.id = $1 AND f.restricted_at IS NULL),
			told AS (
			  SELECT id FROM named
			  UNION SELECT s.id FROM named JOIN raw_capture r ON r.held_by = named.held_by AND r.ask_batch_id = named.ask_batch_id
			    JOIN activity s ON s.raw_capture_id = r.id AND s.restricted_at IS NULL)
			SELECT count(DISTINCT a.id), coalesce(array_agg(DISTINCT l.contact_id) FILTER (WHERE l.contact_id IS NOT NULL), '{}')
			  FROM told JOIN activity a ON a.id = told.id AND a.archived_at IS NULL AND a.restricted_at IS NULL
			  JOIN activity_link l ON l.activity_id = a.id`, *forward).Scan(&filed, &contacts)
	})
	if err != nil {
		return 0, ids.Nil, fmt.Errorf("capture: reading where a member's messages are filed: %w", err)
	}
	if len(contacts) == 1 {
		contact = contacts[0]
	}
	return filed, contact, nil
}

// sendAcks tells each member once per set that their forwards arrived. A set that
// has its batch is asked about, or was, and is told nothing more.
func (a *ChatAsker) sendAcks(ctx context.Context) error {
	var open [][]heldForward
	if err := a.DB.Tx(ctx, func(tx pgx.Tx) (err error) {
		open, err = unbatchedRunsTx(ctx, tx)
		return err
	}); err != nil {
		return fmt.Errorf("capture: reading the forwards to acknowledge: %w", err)
	}
	var failed error
	for _, run := range open {
		if !slices.ContainsFunc(run, func(h heldForward) bool { return h.acked }) {
			failed = errors.Join(failed, a.sendAck(ctx, run))
		}
	}
	return failed
}

func (a *ChatAsker) sendAck(ctx context.Context, run []heldForward) error {
	last, raws := run[len(run)-1], rawsOf(run)
	account, verified, err := a.recipient(ctx, last.provider, last.group.member)
	if err != nil {
		return err
	}
	if err := connector.AllowChannelSend(connector.PurposeClarification, last.provider, last.thread, connector.SendStanding{RecipientIsVerifiedMember: verified}); err != nil {
		return nil //nolint:nilerr // a refused conversation is left without the word, not retried
	}
	if pastReplyWindow(last.provider, last.wrote, a.Now()) {
		return nil
	}
	var claimed int64
	if err := a.DB.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE raw_capture r SET ask_acked_at = now() FROM activity a
			 WHERE a.raw_capture_id = r.id AND r.id = ANY($1) AND r.ask_batch_id IS NULL AND r.ask_acked_at IS NULL AND `+pendingforward.Predicate("a"), raws)
		claimed = tag.RowsAffected()
		return err
	}); err != nil {
		return fmt.Errorf("capture: claiming the word that forwards arrived: %w", err)
	}
	if claimed == 0 {
		return nil
	}
	words := wordsFor(account.Locale)
	receipt, err := a.send(ctx, last.provider, last.group.connection, account, questionComing(words, last.provider, words.received), "ack:"+raws[0].String(), 0)
	if err != nil {
		a.Log.WarnContext(ctx, "capture: the word that forwards arrived was not delivered", "err", err)
		return nil
	}
	return a.rememberSent(ctx, raws, last.provider, last.thread, receipt)
}

// sendRefusedForNow says the network refused a send for certain, for a cause a
// later try can outlast.
func sendRefusedForNow(err error) bool {
	return !errors.Is(err, connector.ErrSendOutcomeUnknown) && !errors.Is(err, connector.ErrOutsideReplyWindow) &&
		!errors.Is(err, connector.ErrRecipientUnreachable)
}

// releaseNotices gives refused questions back to a later sweep, after the pause
// a question about forwards waits, and never past its number of tries.
func (a *ChatAsker) releaseNotices(ctx context.Context, notices []ids.UUID, sendErr error) error {
	retryAfter := time.Duration(0)
	if limited, ok := errors.AsType[*connector.RateLimitedError](sendErr); ok {
		retryAfter = limited.RetryAfter
	}
	return a.DB.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE capture_chat_notice SET claimed_at = NULL, send_attempts = send_attempts + 1,
			send_next_at = now() + make_interval(secs => greatest($4::float8, least($2::float8, $3::float8 * power(2, send_attempts))))
			 WHERE id = ANY($1) AND send_attempts + 1 < $5`,
			notices, clarifyRetryCap.Seconds(), clarifyRetryBase.Seconds(), retryAfter.Seconds(), clarifyMaxAttempts)
		if err != nil {
			return fmt.Errorf("capture: giving a refused question back for another try: %w", err)
		}
		if tag.RowsAffected() == 0 {
			a.Log.WarnContext(ctx, "capture: a question about a contact was refused on its last try")
		}
		return nil
	})
}
