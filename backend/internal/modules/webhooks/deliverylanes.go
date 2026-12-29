// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	// firstAttemptLanes is how many first attempts one process makes at once.
	firstAttemptLanes = 16
	// maxWaitingPerSubscription is how many deliveries of one subscription wait
	// for their first attempt. A receiver that answers within firstAttemptWait
	// over this many keeps up.
	maxWaitingPerSubscription = 32
	// maxWaitingFirstAttempts bounds all of them, and with them their bodies.
	maxWaitingFirstAttempts = 1024
	// firstAttemptWait is how long a delivery may wait. After it, too little of
	// the lease is left to send under, and the retry sweep takes the row.
	firstAttemptWait = claimLease - deliveryTimeout
	// slowAttempt is how long one attempt may hold up the bus consumer while
	// its subscription's queue is full. A longer one marks its receiver as slow.
	slowAttempt = time.Second
	// maxHeldUp is how long one subscription may hold up the consumer in all
	// before its queue is empty again.
	maxHeldUp = 10 * time.Second
	// slowLanes is how many lanes the slow receivers may use together, and
	// maxWaitingSlow how many deliveries wait for each. More could not be sent
	// within firstAttemptWait.
	slowLanes      = firstAttemptLanes / 2
	maxWaitingSlow = int(firstAttemptWait / slowAttempt)
)

// firstAttempts makes first attempts beside the bus consumer, so a receiver
// that answers slowly delays the others for maxHeldUp at most. A subscription
// has one attempt running at a time, which also keeps its events in order.
//
// It may drop any attempt: the row is stored as pending, and the retry sweep
// claims it once its lease ends.
type firstAttempts struct {
	attempt func(context.Context, attemptTarget)
	log     *slog.Logger

	mu    sync.Mutex
	lanes int
	// busy says since when each subscription's running attempt has run.
	busy    map[ids.UUID]time.Time
	waiting []waitingAttempt
	// slow holds the subscriptions whose last attempt was slow, and heldUp how
	// long each full queue has held up the consumer.
	slow   map[ids.UUID]bool
	heldUp map[ids.UUID]time.Duration
	// taken is closed, and replaced, each time an attempt leaves the queue.
	taken chan struct{}
}

type waitingAttempt struct {
	// ctx is the consumer's, so stopping the consumer stops its attempts.
	ctx    context.Context
	target attemptTarget
	since  time.Time
}

func newFirstAttempts(attempt func(context.Context, attemptTarget), log *slog.Logger) *firstAttempts {
	return &firstAttempts{
		attempt: attempt, log: log, busy: map[ids.UUID]time.Time{},
		slow: map[ids.UUID]bool{}, heldUp: map[ids.UUID]time.Duration{}, taken: make(chan struct{}),
	}
}

// submit queues one attempt and reports whether it did. With the queue full it
// waits for a receiver that answers in time, so a burst is sent rather than
// left to the retry sweep. It does not wait for one that is slow.
func (f *firstAttempts) submit(ctx context.Context, t attemptTarget) bool {
	for {
		queued, taken, patience := f.enqueue(ctx, t)
		if queued || patience <= 0 {
			return queued
		}
		began := time.Now()
		select {
		case <-taken:
		case <-time.After(patience):
		case <-ctx.Done():
			return false
		}
		f.mu.Lock()
		f.heldUp[t.subID] += time.Since(began)
		f.mu.Unlock()
	}
}

// enqueue queues the attempt if there is room. If not, it says what to wait
// for and how long.
func (f *firstAttempts) enqueue(ctx context.Context, t attemptTarget) (queued bool, taken <-chan struct{}, patience time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	same := 0
	for _, w := range f.waiting {
		if w.target.subID == t.subID {
			same++
		}
	}
	started, busy := f.busy[t.subID]
	most := maxWaitingPerSubscription
	if f.slow[t.subID] {
		most = maxWaitingSlow
	}
	if same >= most || len(f.waiting) >= maxWaitingFirstAttempts {
		if !busy {
			return false, nil, 0
		}
		return false, f.taken, min(slowAttempt-time.Since(started), maxHeldUp-f.heldUp[t.subID])
	}
	next := waitingAttempt{ctx: ctx, target: t, since: time.Now()}
	if f.lanes < firstAttemptLanes && same == 0 && f.mayRun(t.subID) {
		f.lanes++
		f.busy[t.subID] = next.since
		go f.runLane(next)
		return true, nil, 0
	}
	f.waiting = append(f.waiting, next)
	return true, nil, 0
}

// runLane makes this attempt and then others until none is ready. One that
// waits for a busy subscription is taken by the lane that is busy with it.
func (f *firstAttempts) runLane(next waitingAttempt) {
	for more := true; more; next, more = f.takeAfter(next.target.subID) {
		if time.Since(next.since) >= firstAttemptWait {
			f.log.Warn("webhooks: a first attempt waited too long; it is left to the retry sweep",
				"delivery", next.target.deliveryID, "subscription", next.target.subID)
			continue
		}
		began := time.Now()
		f.attempt(next.ctx, next.target)
		f.mu.Lock()
		if time.Since(began) >= slowAttempt {
			f.slow[next.target.subID] = true
		} else {
			delete(f.slow, next.target.subID)
		}
		f.mu.Unlock()
	}
}

// mayRun reports whether a subscription's next attempt can start. None of its
// own may be running, and a slow receiver also needs one of the slowLanes.
func (f *firstAttempts) mayRun(sub ids.UUID) bool {
	if _, busy := f.busy[sub]; busy {
		return false
	}
	if !f.slow[sub] {
		return true
	}
	running := 0
	for other := range f.busy {
		if f.slow[other] {
			running++
		}
	}
	return running < slowLanes
}

// takeAfter frees the subscription a lane was busy with, then removes the
// oldest attempt that may run and marks its subscription busy. With none, it
// ends the lane. A running lane takes what still waits.
func (f *firstAttempts) takeAfter(done ids.UUID) (waitingAttempt, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.busy, done)
	if !slices.ContainsFunc(f.waiting, func(w waitingAttempt) bool { return w.target.subID == done }) {
		delete(f.heldUp, done)
	}
	for i, w := range f.waiting {
		if f.mayRun(w.target.subID) {
			f.busy[w.target.subID] = time.Now()
			f.waiting = slices.Delete(f.waiting, i, i+1)
			close(f.taken)
			f.taken = make(chan struct{})
			return w, true
		}
	}
	f.lanes--
	return waitingAttempt{}, false
}
