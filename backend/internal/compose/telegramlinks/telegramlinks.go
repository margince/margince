// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package telegramlinks recovers Telegram Business links whose
// business_connection update the poller never read. Telegram sends that update
// once, so without it every message on the link names an id no row has.
package telegramlinks

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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
// lock. A failed ask is logged and skipped: the message is refused as before,
// and a later one asks again.
func (r *Recoverer) Recover(ctx context.Context, bot ids.UUID, token string, batch []json.RawMessage) ([]telegram.BusinessConnection, error) {
	unknown, err := r.Unknown(ctx, bot, unannouncedLinks(batch))
	if err != nil {
		return nil, err
	}
	var found []telegram.BusinessConnection
	asked := 0
	for _, id := range unknown {
		if asked == lookupsPerBatch || !r.asked.due(bot.String()+"/"+id, r.Now()) {
			continue
		}
		asked++
		bc, err := r.API.GetBusinessConnection(ctx, token, id)
		if err != nil {
			r.Log.WarnContext(ctx, "telegram_poll: could not read a business link a message named; its messages stay refused",
				"connection", bot.String(), "business_connection", id, "error", err.Error())
			continue
		}
		found = append(found, bc)
	}
	return found, nil
}

// New asks api about the links a batch names that pool holds no row for.
func New(pool *pgxpool.Pool, api telegram.API, log *slog.Logger) *Recoverer {
	return &Recoverer{API: api, Log: log, Now: time.Now, Unknown: func(ctx context.Context, bot ids.UUID, named []string) ([]string, error) {
		return capture.UnknownTelegramBusinessLinks(ctx, pool, bot, named)
	}}
}

// lookups remembers when each bot last asked about each link id.
type lookups struct {
	mu    sync.Mutex
	asked map[string]time.Time
}

// due reports whether key may be asked at now, and marks it asked when it may.
func (l *lookups) due(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.asked[key]; ok && now.Sub(last) < lookupInterval {
		return false
	}
	if l.asked == nil {
		l.asked = map[string]time.Time{}
	}
	for asked, at := range l.asked {
		if now.Sub(at) >= lookupInterval {
			delete(l.asked, asked)
		}
	}
	l.asked[key] = now
	return true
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
		id, _, business, err := telegram.BusinessDeliveryOf(raw)
		if err != nil || !business || id == "" || announced[id] || slices.Contains(named, id) {
			continue
		}
		named = append(named, id)
	}
	return named
}
