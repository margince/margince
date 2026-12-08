// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SetupMarks keeps when a provider's setup check last reached a webhook route.
// compose backs it with the shared Redis, so every replica answers the same moment.
type SetupMarks interface {
	Mark(ctx context.Context, key string, at time.Time, ttl time.Duration) error
	// LastOf reads every key in one round trip, so a list costs one read. It
	// answers the zero time for a key that holds no mark.
	LastOf(ctx context.Context, keys []string) ([]time.Time, error)
}

// setupMarkTTL covers one sitting of an admin's setup steps.
const setupMarkTTL = 24 * time.Hour

// zaloReachedKey is one mark for the installation, as Zalo's webhook URL is.
const zaloReachedKey = "zalo-reached"

func whatsappVerifiedKey(connection ids.UUID) string {
	return "whatsapp-verified|" + connection.String()
}

// SetupChecks records and answers the setup marks. Its zero value records
// nothing and answers no moment, for a role that composes no Redis.
type SetupChecks struct {
	marks func() SetupMarks
	now   func() time.Time
	log   *slog.Logger
}

// NewSetupChecks reads marks per call, so the store may be composed later.
func NewSetupChecks(marks func() SetupMarks, now func() time.Time, log *slog.Logger) SetupChecks {
	if log == nil {
		log = slog.Default()
	}
	return SetupChecks{marks: marks, now: now, log: log}
}

func (c SetupChecks) store() SetupMarks {
	if c.marks == nil {
		return nil
	}
	return c.marks()
}

// mark never fails the webhook answer it rides on: the provider's check
// succeeded whether or not the moment could be kept.
func (c SetupChecks) mark(ctx context.Context, key string) {
	store := c.store()
	if store == nil {
		return
	}
	if err := store.Mark(ctx, key, c.now(), setupMarkTTL); err != nil {
		c.log.WarnContext(ctx, "capture: a setup check could not be recorded", "mark", key, "err", err)
	}
}

// lastOf answers nil for no mark and, for every key, when the marks could not
// be read. The step then waits as if the check had not come yet.
func (c SetupChecks) lastOf(ctx context.Context, keys []string) []*time.Time {
	moments := make([]*time.Time, len(keys))
	store := c.store()
	if store == nil || len(keys) == 0 {
		return moments
	}
	held, err := store.LastOf(ctx, keys)
	if err != nil || len(held) != len(keys) {
		c.log.WarnContext(ctx, "capture: the setup checks could not be read", "marks", len(keys), "err", err)
		return moments
	}
	for i, at := range held {
		if !at.IsZero() {
			moments[i] = &at
		}
	}
	return moments
}

func (c SetupChecks) last(ctx context.Context, key string) *time.Time {
	return c.lastOf(ctx, []string{key})[0]
}
