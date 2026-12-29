// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package handsent states when a captured mail is a copy its author sent by
// hand of a message Margince still has waiting.
package handsent

import (
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The bookkeeping keys a scheduled message's payload may carry.
const (
	// CopySeenKey is when a copy its author has not answered yet was sent.
	CopySeenKey = "sent_by_hand_at"
	// ReviewedKey is when the author last released the message despite a copy.
	ReviewedKey = "sent_by_hand_reviewed_at"
)

// Copy is a mail captured from its author's own mailbox.
type Copy struct {
	Seat, Connection  ids.UUID
	Activity          ids.ActivityID
	Provider, Subject string
	To, Cc, Bcc       []string
	SentAt            time.Time
}

// Args binds the copy for RepeatsSQL, with the seat, mailbox and time a caller
// narrows its own rows by.
func (c Copy) Args() (pgx.NamedArgs, error) {
	args := pgx.NamedArgs{
		"copy_seat": c.Seat, "copy_connection": c.Connection, "copy_provider": c.Provider,
		"copy_activity": c.Activity, "copy_sent_at": c.SentAt, "copy_subject": c.Subject,
	}
	for name, addresses := range map[string][]string{"copy_to": c.To, "copy_cc": c.Cc, "copy_bcc": c.Bcc} {
		encoded, err := json.Marshal(append([]string{}, addresses...))
		if err != nil {
			return nil, err
		}
		args[name] = encoded
	}
	return args, nil
}

// Message names the SQL expressions that hold a waiting message's subject and
// its To, Cc and Bcc addresses as jsonb.
type Message struct{ Subject, To, Cc, Bcc string }

// RepeatsSQL holds when the copy bound by Args repeats the message and
// Margince did not send that copy itself.
func (m Message) RepeatsSQL() string {
	return `lower(btrim(` + m.Subject + `)) = lower(btrim(@copy_subject))
 AND ` + addressSetSQL(m.To) + ` = ` + addressSetSQL("@copy_to::jsonb") + `
 AND ` + addressSetSQL(m.Cc) + ` = ` + addressSetSQL("@copy_cc::jsonb") + `
 AND ` + addressSetSQL(m.Bcc) + ` = ` + addressSetSQL("@copy_bcc::jsonb") + `
 AND NOT EXISTS (SELECT 1 FROM comms_outbound own WHERE own.activity_id = @copy_activity)`
}

// A list that is absent or not an array reads as empty, so one malformed row
// cannot fail the capture of a mail.
func addressSetSQL(list string) string {
	return `ARRAY(SELECT DISTINCT lower(btrim(value)) FROM jsonb_array_elements_text(
 CASE jsonb_typeof(` + list + `) WHEN 'array' THEN ` + list + ` ELSE '[]'::jsonb END) ORDER BY 1)`
}

// SinceSQL is the moment after which a copy counts against the scheduled_send
// row under alias: when it was scheduled, or last released despite a copy.
func SinceSQL(alias string) string {
	return `coalesce((` + alias + `.payload->>'` + ReviewedKey + `')::timestamptz, ` + alias + `.created_at)`
}

// ReleasedPayloadSQL is the row's payload once its author releases it. The
// copy's clock may run ahead of ours, so the later of the two moments counts.
func ReleasedPayloadSQL(released string) string {
	return `jsonb_set(payload - '` + CopySeenKey + `', '{` + ReviewedKey + `}',
 to_jsonb(greatest(` + released + `, (payload->>'` + CopySeenKey + `')::timestamptz)))`
}
