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

// setupMarkWait is how long a webhook answer waits for its mark. Zalo gives its
// webhook two seconds, and a stalled Redis must not spend them.
const setupMarkWait = 300 * time.Millisecond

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

// SetupMarkSlot holds the mark store for the routes that read it. compose may
// fill it before or after it composes them, so their checks read it per call.
type SetupMarkSlot struct{ marks SetupMarks }

// Use sets the store every check of the slot reads from then on.
func (s *SetupMarkSlot) Use(marks SetupMarks) { s.marks = marks }

// Checks answers the setup checks over the slot's store, on the wall clock.
func (s *SetupMarkSlot) Checks(log *slog.Logger) SetupChecks {
	return NewSetupChecks(func() SetupMarks { return s.marks }, time.Now, log)
}

// NewSetupChecks reads marks per call, so the store may be composed later.
func NewSetupChecks(marks func() SetupMarks, now func() time.Time, log *slog.Logger) SetupChecks {
	if log == nil {
		log = slog.Default()
	}
	return SetupChecks{marks: marks, now: now, log: log}
}

// setupMarkWrite bounds the wait for a connection to write a mark. The bus client
// ends a write already on the socket by its own timeouts, so a mark may land later.
const setupMarkWrite = 5 * time.Second

// mark never fails or holds up the webhook answer it rides on: the provider's
// check succeeded whether or not the moment could be kept. A write still
// running after setupMarkWait goes on, and the answer goes out without it.
func (c SetupChecks) mark(ctx context.Context, key string) {
	if c.marks == nil {
		return
	}
	store := c.marks()
	if store == nil {
		return
	}
	write, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), setupMarkWrite)
	wait, cancelWait := context.WithTimeout(ctx, setupMarkWait)
	defer cancelWait()
	at := c.now()
	recorded := make(chan struct{})
	go func() {
		defer close(recorded)
		defer cancelWrite()
		if err := store.Mark(write, key, at, setupMarkTTL); err != nil {
			c.log.WarnContext(write, "capture: a setup check could not be recorded", "mark", key, "err", err)
		}
	}()
	select {
	case <-recorded:
	case <-wait.Done():
	}
}

// lastOf answers nil for no mark, and for every key when the marks could not be
// read. read is false only then. A role with no store holds no mark at all.
func (c SetupChecks) lastOf(ctx context.Context, keys []string) (moments []*time.Time, read bool) {
	moments = make([]*time.Time, len(keys))
	if c.marks == nil || len(keys) == 0 {
		return moments, true
	}
	store := c.marks()
	if store == nil {
		return moments, true
	}
	// The bus client ignores a context's deadline once a reply is awaited, so the
	// wait is bounded here, as mark bounds its write.
	reading, cancel := context.WithTimeout(ctx, setupMarkWait)
	defer cancel()
	type answer struct {
		held []time.Time
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		held, err := store.LastOf(reading, keys)
		answered <- answer{held, err}
	}()
	var got answer
	select {
	case got = <-answered:
	case <-reading.Done():
		got.err = reading.Err()
	}
	held := got.held
	if got.err != nil || len(held) != len(keys) {
		c.log.WarnContext(ctx, "capture: the setup checks could not be read", "marks", len(keys), "err", got.err)
		return moments, false
	}
	for i, at := range held {
		if !at.IsZero() {
			moments[i] = &at
		}
	}
	return moments, true
}

// zaloReached is the installation's one Zalo mark, and whether it could be read.
func (c SetupChecks) zaloReached(ctx context.Context) (*time.Time, bool) {
	moments, read := c.lastOf(ctx, []string{zaloReachedKey})
	return moments[0], read
}
