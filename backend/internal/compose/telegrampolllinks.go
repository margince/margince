// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
)

// linkLookupInterval is how long a bot waits before it asks Telegram about the
// same link id again. A link that stays unknown after an answer, one switched off
// or gone, would otherwise cost a provider call for every message it carries.
const linkLookupInterval = 10 * time.Minute

// linkLookupsPerBatch caps the provider calls one poll makes before its batch
// commits, so a burst of unknown links cannot hold the poll.
const linkLookupsPerBatch = 5

// linkLookups remembers when each bot last asked about each link id.
type linkLookups struct {
	mu    sync.Mutex
	asked map[string]time.Time
}

// due reports whether key may be asked at now, and marks it asked when it may.
func (l *linkLookups) due(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.asked[key]; ok && now.Sub(last) < linkLookupInterval {
		return false
	}
	if l.asked == nil {
		l.asked = map[string]time.Time{}
	}
	for asked, at := range l.asked {
		if now.Sub(at) >= linkLookupInterval {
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

// recoverUnknownLinks asks Telegram about each link a business message names that
// this bot has no row for. It runs before the batch's transaction opens, so a
// slow answer holds no lock. A failed ask is logged and skipped: the message is
// refused as before, and a later one asks again.
func (w *telegramPollWorker) recoverUnknownLinks(
	ctx context.Context, target capture.ChannelPollTarget, token string, batch []json.RawMessage,
) ([]telegram.BusinessConnection, error) {
	unknown, err := capture.UnknownTelegramBusinessLinks(ctx, w.pool, target.ID, unannouncedLinks(batch))
	if err != nil {
		return nil, err
	}
	var found []telegram.BusinessConnection
	asked := 0
	for _, id := range unknown {
		if asked == linkLookupsPerBatch || !w.lookups.due(target.ID.String()+"/"+id, w.now()) {
			continue
		}
		asked++
		bc, err := w.api.GetBusinessConnection(ctx, token, id)
		if err != nil {
			w.log.WarnContext(ctx, "telegram_poll: could not read a business link a message named; its messages stay refused",
				"connection", target.ID.String(), "business_connection", id, "error", err.Error())
			continue
		}
		found = append(found, bc)
	}
	return found, nil
}
