// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The window must cover older imports as well as the newest mail.
// The cursor therefore tracks both ends of a conversation.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarmethod"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Read new mail first. Once caught up, walk backwards through older imports.
// Re-reading only the latest window would mark older messages read unseen.
// Keep the oldest message in each window for the cursor, even for an invitation.
func threadMessages(ctx context.Context, tx pgx.Tx, thread *settledThread) ([]threadMessage, error) {
	// The upper bound of the window. Nothing to read older means the newest
	// end; a backfill below where reading started means walk back from there.
	var olderThan *time.Time
	var olderThanID *ids.UUID
	if thread.ReadTo != nil && !thread.Newest.After(*thread.ReadTo) && thread.ReadFrom != nil {
		olderThan, olderThanID = thread.ReadFrom, thread.ReadFromID
	}
	messages, err := threadWindow(ctx, tx, thread.Key, olderThan, olderThanID, nil)
	if err != nil {
		return nil, err
	}
	covered := len(messages) < extractThreadMessages
	// Nothing older LEFT is not the same as nothing to read. A thread grows at
	// the same instant as its newest message — the count moves and the clock
	// does not — and one whose history is fully covered has an empty older
	// window every time. Both fall back to the newest window, which is where
	// the new content is.
	if len(messages) == 0 && olderThan != nil {
		messages, err = threadWindow(ctx, tx, thread.Key, nil, nil, nil)
		if err != nil {
			return nil, err
		}
	}
	messages = finishThreadWindow(ctx, thread, messages)
	if covered {
		coverThreadStart(thread)
	}
	if olderThan != nil {
		return withCurrentThreadContext(ctx, tx, thread.Key, messages)
	}
	return messages, nil
}

// coverThreadStart lowers the read's cursor to the thread's oldest message.
// A window short of its limit holds all the mail this read may reach.
// threadHasMoved compares the cursor with every message on the key, but the
// window reads only one correspondence. Without this, older mail of another
// correspondence keeps the thread due, and every pass re-reads the same window.
func coverThreadStart(thread *settledThread) {
	if thread.Oldest == nil || thread.OldestID == nil {
		return
	}
	if thread.ReadFromNow != nil && thread.ReadFromIDNow != nil &&
		(thread.ReadFromNow.Before(*thread.Oldest) ||
			(thread.ReadFromNow.Equal(*thread.Oldest) && thread.ReadFromIDNow.String() <= thread.OldestID.String())) {
		return
	}
	thread.ReadFromNow, thread.ReadFromIDNow = thread.Oldest, thread.OldestID
}

// threadWindow reads one window, oldest first. olderThan bounds it above; nil
// is the newest end. through admits the one message at that bound as well, so
// a window can END at a message rather than just before it.
func threadWindow(
	ctx context.Context, tx pgx.Tx, key string, olderThan *time.Time, olderThanID, through *ids.UUID,
) ([]threadMessage, error) {
	anchor, domain, err := windowAnchor(ctx, tx, key, through)
	if err != nil || anchor == nil {
		return nil, err
	}
	judgeable, err := activities.ShareableAudienceTx(ctx, tx, "activity")
	if err != nil {
		return nil, err
	}
	// The remainder is measured in the same statement that cuts the body:
	// asked for afterwards it would be a second read of a row that may have
	// changed, and the number would then describe a different message from the
	// one in the prompt.
	rows, err := tx.Query(ctx, `
		SELECT id, coalesce(side, ''), coalesce(subject, ''),
		       coalesce(left(body, $1), ''),
		       coalesce(substring(body FROM $1 + 1), ''), occurred_at, NOT complete, machine, coalesce(calendar_method, '')
		  FROM (SELECT id, `+activities.WriterSideSQL("activity", "true")+` AS side, subject, body, occurred_at, calendar_method,
		               (sender_is_machine OR bulk_mail_attested) AS machine,
		               `+provenance.MailBodyCompleteSQL("activity")+` AS complete
		          FROM activity
		         WHERE thread_key = $2 AND kind = 'email' AND archived_at IS NULL
		           -- The audience, tested HERE and not only in the pass that
		           -- offered this conversation. dueThreads runs in its own
		           -- transaction and this window is read in a later one, so a
		           -- thread cleared as open can be limited in between — by a
		           -- human, or by a verdict — and under read-committed this
		           -- statement is the first to see it. A window that trusted the
		           -- earlier query would then send the limited body to the model.
		           --
		           -- It cuts the MESSAGE, not the thread: the offer already
		           -- refuses a conversation any of whose messages is limited, so
		           -- this arm only ever fires on a narrowing that landed inside
		           -- the pass, and a short window is the right answer to it.
		           AND `+judgeable+`
		           AND (id = $7 OR EXISTS (SELECT 1 FROM activity window_anchor
		                 WHERE window_anchor.id = $7 AND `+activities.SameCorrespondenceSQL("activity", "window_anchor", "$8::text", "")+`))
		           -- Null means no bound: the newest window, which is the
		           -- ordinary case and the one a thread starts from.
		           --
		           -- A TUPLE, not a timestamp. Mail imported in bulk shares an
		           -- occurred_at routinely, so comparing the instant alone would
		           -- drop the rest of that group unread — or, made inclusive,
		           -- re-read it every pass and never get past it.
		           AND ($4::timestamptz IS NULL
		                OR (occurred_at, id) < ($4, $5::uuid) OR id = $6::uuid)
		         ORDER BY occurred_at DESC, id DESC
		         LIMIT $3) tail
		 ORDER BY occurred_at, id`, extractBodyLimit, key, extractThreadMessages,
		olderThan, olderThanID, through, *anchor, domain)
	if err != nil {
		return nil, fmt.Errorf("read the conversation: %w", err)
	}
	defer rows.Close()
	var out []threadMessage
	for rows.Next() {
		var message threadMessage
		var remainder, method string
		if err := rows.Scan(&message.ID, &message.Direction, &message.Subject,
			&message.Body, &remainder, &message.At, &message.Incomplete, &message.Machine, &method); err != nil {
			return nil, err
		}
		// The cursor needs the envelope, but no reading or replay may quote a
		// generated notice as a promise. Leave human calendar replies intact.
		if calendarmethod.IsInvitation(method) || mailcopy.IsMeetingReminder(message.Subject, textlang.MessageOpening(message.Body, 128)) {
			message.Machine, message.Subject, message.Body, remainder = true, "", "", ""
		}
		message.UnreadRunes = utf8.RuneCountInString(remainder)
		message.QuotedRemainder = quotedRemainder(message.Body, remainder)
		out = append(out, message)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// windowAnchor is the message a window's correspondence is bound to, and that
// correspondence's company domain. It is through when set, else the
// thread's newest proven message, else its newest. Nil when none is readable.
func windowAnchor(ctx context.Context, tx pgx.Tx, key string, through *ids.UUID) (*ids.UUID, string, error) {
	judgeable, err := activities.ShareableAudienceTx(ctx, tx, "activity")
	if err != nil {
		return nil, "", err
	}
	var anchor ids.UUID
	var counterparty string
	err = tx.QueryRow(ctx, `
		SELECT id, coalesce(counterparty_email, '') FROM activity
		 WHERE thread_key = $1 AND kind = 'email' AND archived_at IS NULL
		   AND `+judgeable+` AND ($2::uuid IS NULL OR id = $2)
		 ORDER BY `+correspondence.ProvenSQL("activity")+` DESC, occurred_at DESC, id DESC
		 LIMIT 1`, key, through).Scan(&anchor, &counterparty)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("read the conversation's anchor: %w", err)
	}
	own, err := capture.TrustedOwnDomainsTx(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	consumer, err := capture.MatcherTx(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	domain, err := activities.CorrespondenceDomainTx(ctx, tx, counterparty, consumer, own.Domains())
	return &anchor, domain, err
}

func (m threadMessage) emptyNotice() bool {
	return m.Machine && m.Subject == "" && m.Body == ""
}

func quotedRemainder(head, tail string) bool {
	if tail == "" {
		return true
	}
	// Include the start of the cut line: a mid-line cut must not hide its quote marker.
	lastLine := head[strings.LastIndexByte(head, '\n')+1:]
	for line := range strings.SplitSeq(lastLine+tail, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, ">") {
			return false
		}
	}
	return true
}

// finishThreadWindow records where the window started and reports what the
// body limit cut, once the window is settled.
//
// After the fallback and not inside the read, because both are about the
// messages that actually reach the prompt: a cursor set from a window that was
// then discarded would move the reading backwards past text nobody saw.
func finishThreadWindow(ctx context.Context, thread *settledThread, out []threadMessage) []threadMessage {
	if len(out) > 0 {
		// The window's own lower end, so the mark can lower the cursor to it.
		// Rows come back oldest first, so it is the first — and both halves of
		// the pair travel, because either alone is not a boundary.
		oldest, oldestID := out[0].At, out[0].ID
		thread.ReadFromNow, thread.ReadFromIDNow = &oldest, &oldestID
	}
	unread, cut := 0, 0
	for _, message := range out {
		if message.UnreadRunes > 0 {
			unread += message.UnreadRunes
			cut++
		}
	}
	if cut > 0 {
		// Said once per conversation rather than once per message: what a
		// reader needs is how much of THIS exchange the reading was drawn
		// from, and a line per body would bury that under the long threads it
		// is most true of.
		slog.WarnContext(ctx, "part of this conversation was not read; the events extracted from it are drawn from the head of each mail and anything stated below the cut is absent rather than judged",
			"thread_key", thread.Key, "messages_cut", cut, "messages_read", len(out),
			"body_limit", extractBodyLimit, "unread_runes", unread)
	}
	return out
}

const extractContextMessages = 2 * extractThreadMessages

// withCurrentThreadContext keeps the history cursor separate from the recent evidence used to judge it.
func withCurrentThreadContext(ctx context.Context, tx pgx.Tx, key string, messages []threadMessage) ([]threadMessage, error) {
	newest, err := threadWindow(ctx, tx, key, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	seen := make(map[ids.UUID]bool, len(messages))
	for _, message := range messages {
		seen[message.ID] = true
	}
	for _, message := range newest {
		if !seen[message.ID] {
			messages = append(messages, message)
		}
	}
	inTimeOrder(messages)
	return messages, nil
}
