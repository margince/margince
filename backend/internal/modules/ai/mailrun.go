// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/decision"
)

// MailRun is one capped replay. A lost run cannot be resumed against a fresh allowance.
type MailRun struct {
	mu        sync.Mutex
	available int64
	attempts  map[MailAttemptKey]mailCharge
	rates     map[string]ModelRate
}

// MailAttemptKey distinguishes a permitted retry from a duplicate delivery.
type MailAttemptKey struct {
	Digest, Stage string
	Number        int
}
type mailCharge struct {
	Reserved, Charged int64
	Known             bool
	Finish            string
	Usage             Usage
}

// MailSpend keeps unknown reservations separate from confirmed charges.
type MailSpend struct {
	Calls, Unknown, Retries                  int
	Input, Output, Reasoning, CacheReads     int
	KnownMicros, HeldMicros, RemainingMicros int64
	Finishes                                 map[string]int
}

// NewMailRun freezes the available rates and allowance for one replay.
func NewMailRun(allowanceMicros int64, asOf time.Time, sheet []ModelRate) *MailRun {
	r := &MailRun{available: max(allowanceMicros, 0), attempts: map[MailAttemptKey]mailCharge{}, rates: map[string]ModelRate{}}
	for _, rate := range sheet {
		if rate.EffectiveDate.IsZero() || rate.EffectiveDate.After(asOf) {
			continue
		}
		key := rate.Provider + "/" + rate.ModelID
		if rate.EffectiveDate.After(r.rates[key].EffectiveDate) {
			r.rates[key] = rate
		}
	}
	return r
}

// Spend returns a consistent snapshot even while another attempt finishes.
func (r *MailRun) Spend() MailSpend {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := MailSpend{RemainingMicros: r.available, Finishes: map[string]int{}}
	for key, a := range r.attempts {
		s.Calls++
		if key.Number > 0 {
			s.Retries++
		}
		s.Finishes[a.Finish]++
		if !a.Known {
			s.Unknown++
			s.HeldMicros += a.Reserved
			continue
		}
		s.KnownMicros += a.Charged
		s.Input += a.Usage.TokensIn
		s.Output += a.Usage.TokensOut
		s.Reasoning += a.Usage.ReasoningTokens
		s.CacheReads += a.Usage.CachedTokens
	}
	return s
}

// MailReservation holds the maximum charge until usage is known.
type MailReservation struct {
	run           *MailRun
	key           MailAttemptKey
	rate          ModelRate
	input, output int
}

// Reserve locks one attempt and its worst-case spend before any provider can receive text.
func (r *MailRun) Reserve(k MailAttemptKey, provider, modelID string, input, output int) (MailReservation, bool) {
	if k.Digest == "" || k.Number < 0 || k.Number > 1 || input < 1 || input > 100000 || output < 0 || output > 4096 {
		return MailReservation{}, false
	}
	rate, ok := r.rates[provider+"/"+modelID]
	if !ok || !rate.supportsMail(k.Stage, output) {
		return MailReservation{}, false
	}
	limit := PriceCall(Usage{TokensIn: input, TokensOut: output}, rate) + 1
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.attempts[k]; exists || limit <= 0 || limit > r.available {
		return MailReservation{}, false
	}
	r.available -= limit
	r.attempts[k] = mailCharge{Reserved: limit, Finish: "pending"}
	return MailReservation{run: r, key: k, rate: rate, input: input, output: output}, true
}

func (r ModelRate) supportsMail(stage string, output int) bool {
	const maxRate = 1_000_000_000
	if r.InputPerMTokMicroUSD <= 0 || r.InputPerMTokMicroUSD > maxRate || r.OutputPerMTokMicroUSD > maxRate || r.LongContext != nil ||
		r.CacheReadPerMTokMicroUSD > r.InputPerMTokMicroUSD || r.CacheWritePerMTokMicroUSD > r.InputPerMTokMicroUSD ||
		r.CacheReadPerMTokMicroUSD < 0 || r.CacheWritePerMTokMicroUSD < 0 {
		return false
	}
	switch stage {
	case callKindDecision:
		return r.Lane == LaneDecisions && output == 0 && r.OutputPerMTokMicroUSD == 0
	case "strong":
		return r.Lane == LaneChat && output > 0 && r.OutputPerMTokMicroUSD > 0
	}
	return false
}

// Finish returns false when the charge cannot be settled safely.
func (h MailReservation) Finish(reason string, u Usage) bool {
	r := h.run
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.attempts[h.key]
	if a.Finish != "pending" {
		return false
	}
	switch reason {
	case "accepted", "uncertain", "malformed", "length", "transport", "timeout", "refused":
		a.Finish = reason
	default:
		a.Finish = "unknown"
	}
	a.Known = u.TokensIn > 0 && u.TokensIn <= h.input && u.TokensOut >= 0 && u.TokensOut <= h.output &&
		u.ReasoningTokens >= 0 && u.ReasoningTokens <= u.TokensOut && u.CachedTokens >= 0 && u.CacheWriteTokens >= 0 &&
		u.CachedTokens <= u.TokensIn && u.CacheWriteTokens <= u.TokensIn-u.CachedTokens
	if a.Known {
		a.Usage = u
		a.Charged = PriceCall(u, h.rate)
		r.available += a.Reserved - a.Charged
	}
	r.attempts[h.key] = a
	return a.Known
}

// MailVote checks each named answer through the single-question decision gate.
func MailVote(request decision.Request, response decision.Response, name string, floor float64) (decision.Answer, DecisionVerdict) {
	question, ok := request.Questions[name]
	if !ok || len(response.Answers) != len(request.Questions) || !(floor > 0 && floor <= 1) {
		return decision.Answer{}, DecisionOffEnum
	}
	request.Questions = map[string]decision.Question{name: question}
	return readDecision(request, response, func(a decision.Answer) DecisionVerdict {
		if !(a.Confidence >= 0 && a.Confidence <= 1) {
			return DecisionOffEnum
		}
		if a.Confidence < floor || a.Choice == "uncertain" {
			return DecisionBelowFloor
		}
		return DecisionAccepted
	})
}

// GeminiMailReviewModel is the review model the offline mail grader replays
// saved answers of. Live mail reviews on its task's own tier.
const GeminiMailReviewModel = geminiHydrogen

// MailStageSupported limits replay to the exact provider and model under evaluation.
func MailStageSupported(provider, modelID, stage string) bool {
	switch stage {
	case "strong":
		return provider == providerGemini && modelID == GeminiMailReviewModel
	case callKindDecision:
		return (provider == providerGeminiDecision && modelID == geminiDecisionTwo) || provider == providerJev && modelID == "jev-1.13.0" || provider == providerJevCompatible && modelID == "typesafe/jev-1.13"
	}
	return false
}
