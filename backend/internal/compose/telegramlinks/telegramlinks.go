// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package telegramlinks recovers Telegram Business links whose
// business_connection update the poller never read. Telegram sends that update
// once, so without it every message on the link names an id no row has.
package telegramlinks

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// lookupInterval is how long a bot waits before it asks Telegram about the
// same link id again. A link that stays unknown after an answer, one switched off
// or gone, would otherwise cost a provider call for every message it carries.
const lookupInterval = 10 * time.Minute

// lookupsPerBatch caps the provider calls one poll makes before its batch
// commits, so a burst of unknown links cannot hold the poll.
const lookupsPerBatch = 5

// Recoverer asks Telegram about the links a batch names that a bot has no row for.
type Recoverer struct {
	// Unknown answers which of the named link ids the bot has no live row for.
	Unknown func(ctx context.Context, bot ids.UUID, named []string) ([]string, error)
	API     telegram.API
	Log     *slog.Logger
	Now     func() time.Time
	asked   lookups
}

// Recover runs before the batch's transaction opens, so a slow answer holds no
// lock. A refused ask is logged, and its messages stay refused. A throttle, an
// outage or a cancelled poll is no answer, so it is returned and the batch comes
// back. The batch it returns stops below every link the cap left unasked.
func (r *Recoverer) Recover(ctx context.Context, bot ids.UUID, token string, batch []json.RawMessage) (
	[]telegram.BusinessConnection, []json.RawMessage, error,
) {
	unknown, err := r.Unknown(ctx, bot, unannouncedLinks(batch))
	if err != nil {
		return nil, nil, err
	}
	var found []telegram.BusinessConnection
	var unasked []string
	asked := 0
	for _, id := range unknown {
		key := bot.String() + "/" + id
		if link, answered := r.asked.answer(key, r.Now()); answered {
			// A batch whose transaction failed comes back; it records the answer it already had.
			if link != nil {
				found = append(found, *link)
			}
			continue
		}
		if asked == lookupsPerBatch {
			unasked = append(unasked, id)
			continue
		}
		asked++
		bc, err := r.API.GetBusinessConnection(ctx, token, id)
		if noAnswer(ctx, err) {
			// Telegram's interval or River's retry governs the next poll; the link stays unasked for it.
			return nil, nil, errors.Join(err, ctx.Err())
		}
		if err != nil {
			r.asked.remember(key, r.Now(), nil)
			r.Log.WarnContext(ctx, "telegram_poll: could not read a business link a message named; its messages stay refused",
				"connection", bot.String(), "business_connection", id, "error", err.Error())
			continue
		}
		r.asked.remember(key, r.Now(), &bc)
		found = append(found, bc)
	}
	return found, batchBefore(batch, unasked), nil
}

// noAnswer reports a failed ask in which Telegram said nothing about the link: a
// throttle, an outage, or a poll cancelled before the answer came.
func noAnswer(ctx context.Context, err error) bool {
	_, limited := errors.AsType[*connector.RateLimitedError](err)
	return limited || errors.Is(err, telegram.ErrUnreachable) || (err != nil && ctx.Err() != nil)
}

// batchBefore keeps the updates numbered below every update that names one of
// links. The poll acknowledges the highest number it keeps, so a kept update
// numbered above a withheld one would acknowledge it, whatever the batch order.
func batchBefore(batch []json.RawMessage, links []string) []json.RawMessage {
	if len(links) == 0 {
		return batch
	}
	first := int64(math.MaxInt64)
	for _, raw := range batch {
		delivery, business, err := telegram.BusinessDeliveryOf(raw)
		if number, numbered := telegram.UpdateIDOf(raw); numbered && err == nil && business && slices.Contains(links, delivery.ConnectionID) {
			first = min(first, number)
		}
	}
	return slices.DeleteFunc(slices.Clone(batch), func(raw json.RawMessage) bool {
		number, numbered := telegram.UpdateIDOf(raw)
		return numbered && number >= first
	})
}

// New asks api about the links a batch names that pool holds no row for.
func New(pool *pgxpool.Pool, api telegram.API, log *slog.Logger) *Recoverer {
	return &Recoverer{API: api, Log: log, Now: time.Now, Unknown: func(ctx context.Context, bot ids.UUID, named []string) ([]string, error) {
		return capture.UnknownTelegramBusinessLinks(ctx, pool, bot, named)
	}}
}

// lookups remembers, per bot and link id, when Telegram was last asked and what
// it answered; a nil link is a refused ask.
type lookups struct {
	mu    sync.Mutex
	asked map[string]lookup
}

type lookup struct {
	at   time.Time
	link *telegram.BusinessConnection
}

// answer returns what Telegram said about key inside the interval, and whether it was asked.
func (l *lookups) answer(key string, now time.Time) (*telegram.BusinessConnection, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	last, ok := l.asked[key]
	if !ok || now.Sub(last.at) >= lookupInterval {
		return nil, false
	}
	return last.link, true
}

// remember stores Telegram's answer about key and forgets the answers past the interval.
func (l *lookups) remember(key string, now time.Time, link *telegram.BusinessConnection) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.asked == nil {
		l.asked = map[string]lookup{}
	}
	for asked, last := range l.asked {
		if now.Sub(last.at) >= lookupInterval {
			delete(l.asked, asked)
		}
	}
	l.asked[key] = lookup{at: now, link: link}
}

// unannouncedLinks is each link id a business update in the batch names that no
// business_connection update in the same batch announces, in batch order.
func unannouncedLinks(batch []json.RawMessage) []string {
	announced := map[string]bool{}
	for _, raw := range batch {
		if bc, isLink, err := telegram.ParseBusinessConnection(raw); isLink && err == nil {
			announced[bc.ID] = true
		}
	}
	var named []string
	for _, raw := range batch {
		delivery, business, err := telegram.BusinessDeliveryOf(raw)
		id := delivery.ConnectionID
		if err != nil || !business || id == "" || announced[id] || slices.Contains(named, id) {
			continue
		}
		named = append(named, id)
	}
	return named
}
