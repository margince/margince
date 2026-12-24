// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/stateddeadline"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// RecordZone is the installation's zone, read inside the caller's transaction.
type RecordZone func(ctx context.Context, tx pgx.Tx) (*time.Location, error)

// WithRecordZone wires the installation zone: where a stated deadline day ends
// and which date is today. Unbound, an automatic reminder stays undated, and an
// instant is refused a move to a day rather than dated in a guessed zone.
func (s *Store) WithRecordZone(zone RecordZone) *Store {
	s.recordZone = zone
	return s
}

// WithRecordZone wires the installation zone for this transport's store.
func (h Handlers) WithRecordZone(zone RecordZone) Handlers {
	h.store = h.store.WithRecordZone(zone)
	return h
}

// WithRecordZone wires the installation zone for the tool surface's store.
func (p *Provider) WithRecordZone(zone RecordZone) *Provider {
	p.store = p.store.WithRecordZone(zone)
	return p
}

// statedRequestDue is the moment the request's own words ask to be answered
// by. A day ends at 23:59:59. "Next week" is the start of the seat's hours on
// its first working day. The sent day and the moment are read in that seat's
// zone. A moment already over when the mail was sent is not kept. One that
// passed since is kept, so the reader sees it late. Only the current message
// is read, because quoted history states another deadline.
func (s *Store) statedRequestDue(ctx context.Context, tx pgx.Tx, source commonapi.Activity, seat ids.UserID) (stated statedDue, ok bool, err error) {
	text := ""
	if source.Subject != nil {
		text = *source.Subject
	}
	if source.Body != nil {
		text += "\n" + textlang.CurrentMessage(*source.Body)
	}
	return s.statedDueIn(ctx, tx, text, source.OccurredAt, seat)
}

// statedDueIn is statedRequestDue over the words of the ask alone.
// A request read out of a call passes the buyer's sentence.
// It does not pass the transcript, so another line cannot state its deadline.
func (s *Store) statedDueIn(ctx context.Context, tx pgx.Tx, text string, sentAt time.Time, seat ids.UserID) (stated statedDue, ok bool, err error) {
	if s.recordZone == nil {
		return statedDue{}, false, nil
	}
	if _, err := s.recordZone(ctx, tx); err != nil {
		return statedDue{}, false, err
	}
	hours := s.hoursOf(ctx, seat)
	window, ok := stateddeadline.Request(text, stateddeadline.SentDay(sentAt, hours.Location),
		stateddeadline.Hours{StartMinute: hours.StartMinute, Workdays: hours.Days})
	if !ok {
		return statedDue{}, false, nil
	}
	due := time.Date(window.Day.Year, window.Day.Month, window.Day.Day, 23, 59, 59, 0, hours.Location)
	if window.Timed {
		due = time.Date(window.Day.Year, window.Day.Month, window.Day.Day, 0, window.Minute, 0, 0, hours.Location)
	}
	return statedDue{at: due, timed: window.Timed}, !deadline.Passed(&due, sentAt), nil
}

// statedDue is a request's stated moment, and whether the request named a time of day.
type statedDue struct {
	at    time.Time
	timed bool
}
