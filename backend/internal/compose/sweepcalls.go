// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What the batched sweeps share about paying for model calls. One bound on the
// calls a pass makes, and one answer to "did the models decline this message".

import (
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/modules/ai"
)

// A declined batch can cost an extra call per message, so a row cap alone cannot bound spend.
type sweepCalls struct{ left int }

// newSweepCalls allows each batch the verdict cap needs one call of its own and
// one re-ask on average, and one call more so a small cap still makes progress.
func newSweepCalls(maxVerdicts, batchSize int) *sweepCalls {
	return &sweepCalls{left: 2*(maxVerdicts/batchSize) + 1}
}

// take spends one call, reporting false once the pass has none left.
func (c *sweepCalls) take() bool {
	if c.left <= 0 {
		return false
	}
	c.left--
	return true
}

// remain reports whether the pass may make another call.
func (c *sweepCalls) remain() bool { return c.left > 0 }

// declinedByTheModels reports whether every rung declined to answer about the
// message itself, which is that message's outcome and recorded as such. The
// offline stand-in is excluded: it declines every message because no provider
// is bound, and recording that would strand the whole backlog for the day one
// is.
func declinedByTheModels(err error) bool {
	return ai.ModelDeclined(err) && !errors.Is(err, ai.ErrUnconfiguredModel)
}

// sweepPaused reports whether err ends a pass cleanly rather than failing it:
// a deferral (the budget band or a blocked provider), or no provider bound at all.
// Either way what is committed stands and the rest waits for a later cycle.
func sweepPaused(err error) bool {
	return ai.IsDeferral(err) || errors.Is(err, ai.ErrUnconfiguredModel)
}

// verdictRetryBackoff spaces a verdict row that failed for a reason it may
// outlive (a provider blip, a malformed reply, a validator rejection).
const verdictRetryBackoff = 30 * time.Minute

// deferralBackoff is how long a deferred row waits before it is due again. A
// blocked provider names its own next probe and the row honours it exactly;
// a budget stop keeps the fixed spacing, because its window boundary is a
// month away and one pass must not park work that long.
func deferralBackoff(err error) time.Duration {
	if down, ok := errors.AsType[*ai.ProviderDownError](err); ok {
		return max(time.Until(down.RetryAfter), 0)
	}
	return verdictRetryBackoff
}

type sweepMessage interface {
	unlabeledMessage | owedCandidate
}

func sweepEach[M sweepMessage](calls *sweepCalls, messages []M, ask func(M) (bool, error)) (int, error) {
	settled := 0
	for _, msg := range messages {
		if !calls.take() {
			break
		}
		applied, err := ask(msg)
		if err != nil {
			return settled, err
		}
		if applied {
			settled++
		}
	}
	return settled, nil
}

type sweepVerdict interface {
	batchAnswer
	confident() bool
}

// Resolve by ID because a model can reorder answers. Missing answers need
// the same solo assessment as weak ones or they can starve the backlog.
func settleBatch[M sweepMessage, V sweepVerdict](calls *sweepCalls, batch []M, verdicts []V,
	id func(M) string, accept func(M, V) (bool, error), solo func(M) (bool, error),
) (int, error) {
	pending := make(map[string]M, len(batch))
	for _, m := range batch {
		pending[id(m)] = m
	}
	settled := 0
	var retry []M
	for _, v := range verdicts {
		key := v.answeredID()
		msg, ok := pending[key]
		if !ok {
			continue
		}
		delete(pending, key)
		if !v.confident() {
			retry = append(retry, msg)
			continue
		}
		applied, err := accept(msg, v)
		if err != nil {
			return settled, err
		}
		if applied {
			settled++
		}
	}
	for _, m := range batch {
		if _, ok := pending[id(m)]; ok {
			retry = append(retry, m)
		}
	}
	n, err := sweepEach(calls, retry, solo)
	return settled + n, err
}
