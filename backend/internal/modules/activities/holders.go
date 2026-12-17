// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Holder is an importing mailbox whose import still asks for a message to be
// held back from the audience. It is one member's mailbox or a shared mailbox.
type Holder struct {
	// Seat is the member whose mailbox it is, or nil for a shared mailbox.
	Seat *ids.UUID
	// Mailbox is the shared mailbox's connection, nil for a member's mailbox.
	Mailbox    *ids.UUID
	Audience   string
	ImportedAt time.Time
}

// HoldersTx lists each mailbox whose import still holds any of the messages,
// strictest ask first and then the mailbox that received it first. It reads the
// rows the audience derivation reads, so "who holds this" has one answer.
func HoldersTx(ctx context.Context, tx pgx.Tx, messages []ids.UUID) ([]Holder, error) {
	if len(messages) == 0 {
		return nil, nil
	}
	rows, err := importRowsTx(ctx, tx, messages)
	if err != nil {
		return nil, err
	}
	var out []Holder
	for _, row := range rows {
		if row.Audience == audienceWorkspace {
			continue
		}
		at := slices.IndexFunc(out, func(held Holder) bool { return sameMailbox(held, row) })
		if at < 0 {
			out = append(out, Holder{Seat: row.User, Mailbox: row.Connection, Audience: row.Audience, ImportedAt: row.ImportedAt})
			continue
		}
		if audienceRank[row.Audience] > audienceRank[out[at].Audience] {
			out[at].Audience = row.Audience
		}
		if row.ImportedAt.Before(out[at].ImportedAt) {
			out[at].ImportedAt = row.ImportedAt
		}
	}
	slices.SortStableFunc(out, func(a, b Holder) int {
		if byAsk := audienceRank[b.Audience] - audienceRank[a.Audience]; byAsk != 0 {
			return byAsk
		}
		if byTime := a.ImportedAt.Compare(b.ImportedAt); byTime != 0 {
			return byTime
		}
		return cmp.Compare(holderKey(a), holderKey(b))
	})
	return out, nil
}

func sameMailbox(held Holder, row importRow) bool {
	if held.Seat != nil || row.User != nil {
		return held.Seat != nil && row.User != nil && *held.Seat == *row.User
	}
	return held.Mailbox != nil && row.Connection != nil && *held.Mailbox == *row.Connection
}

func holderKey(h Holder) string {
	switch {
	case h.Seat != nil:
		return h.Seat.String()
	case h.Mailbox != nil:
		return h.Mailbox.String()
	}
	return ""
}

// ConversationAnchorTx names the oldest live message of the message's
// conversation that seat imported, or false when seat imported none of it. It
// is how every colleague asking about one conversation reaches one request.
// The conversation is read from the activity row itself, never from a caller's
// thread key, which a sender controls.
func ConversationAnchorTx(ctx context.Context, tx pgx.Tx, message, seat ids.UUID) (ids.UUID, bool, error) {
	var anchor ids.UUID
	err := tx.QueryRow(ctx, `
		SELECT a.id FROM activity a, activity m
		 WHERE m.id = $1 AND `+storekit.ThreadImportedByClause("a", "$2")+`
		   AND (a.id = m.id OR (m.thread_key <> '' AND a.thread_key = m.thread_key))
		 ORDER BY a.occurred_at, a.id LIMIT 1`, message, seat).Scan(&anchor)
	if err == pgx.ErrNoRows {
		return ids.Nil, false, nil
	}
	if err != nil {
		return ids.Nil, false, fmt.Errorf("activities: finding the conversation anchor of a message: %w", err)
	}
	return anchor, true, nil
}

// HolderConversationTx names the conversation a question to holder is about,
// and says whether holder imported it. A mailbox seat's conversation is its
// ConversationAnchorTx. For the colleague who works a shared mailbox it is the
// oldest message of the conversation that a shared mailbox imported, since
// that colleague imported nothing. A mail with no thread is its own.
func HolderConversationTx(ctx context.Context, tx pgx.Tx, message, holder ids.UUID) (anchor ids.UUID, imported bool, err error) {
	anchor, imported, err = ConversationAnchorTx(ctx, tx, message, holder)
	if err != nil || imported {
		return anchor, imported, err
	}
	err = tx.QueryRow(ctx, `
		SELECT a.id FROM activity a, activity m
		 WHERE m.id = $1 AND a.archived_at IS NULL AND a.restricted_at IS NULL
		   AND EXISTS (SELECT 1 FROM capture_import i WHERE i.activity_id = a.id AND i.user_id IS NULL)
		   AND (a.id = m.id OR (m.thread_key <> '' AND a.thread_key = m.thread_key))
		 ORDER BY a.occurred_at, a.id LIMIT 1`, message).Scan(&anchor)
	if err == pgx.ErrNoRows {
		return message, false, nil
	}
	if err != nil {
		return ids.Nil, false, fmt.Errorf("activities: finding the conversation of a shared mailbox's message: %w", err)
	}
	return anchor, false, nil
}
