// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

// Whether the model lanes are answering, per rung.
//
// The failure this exists for: a classifier that stopped answering and one that
// is working and merely cautious look identical from every other surface. Under
// the capture posture a thread stays held either way, so nobody notices an
// outage until somebody asks why a thread never opened — and by then the answer
// is a week of held mail.
//
// Read from ai_call, which already records every attempt with its tier, its
// latency and its sentinel. Nothing new is written for this: a health surface
// that needed its own bookkeeping would be a second account of what happened,
// free to disagree with the first.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HealthWindow is how far back a rung's health is read.
//
// An hour, because the question is "is it answering NOW" and a day-long window
// would report a lane that died forty minutes ago as healthy on the strength of
// this morning. Long enough that a lane nobody happened to call in the last ten
// minutes does not read as broken.
const HealthWindow = time.Hour

// RungHealth is one model tier and what it has been doing.
type RungHealth struct {
	// Tier is the rung's name — local_small, cloud_large and the rest.
	Tier string
	// Calls and Failures count this rung's own attempts in the window —
	// RungHealthReport's query states which attempts those are.
	Calls    int
	Failures int
	// LastOutcomeFailed is what actually decides health: whether the MOST
	// RECENT attempt on this rung carried an error.
	//
	// A count cannot answer it. A lane with a single success at the top of the
	// hour that has failed every call since still has more successes than zero,
	// and a rule reading "any success in the window" calls that healthy — which
	// is precisely the lane this endpoint exists to catch, reported as fine.
	LastOutcomeFailed bool
	// LastSentinel is the most recent error this rung reported, empty when it
	// reported none. It is the operator's first clue: a budget refusal and an
	// unreachable model are both "not answering" and want different fixes.
	LastSentinel string
	// LastCallAt is when this rung last answered anything at all.
	LastCallAt *time.Time
	// MedianLatencyMs is the window's middle latency, which distinguishes a
	// lane that is slow from one that is down.
	MedianLatencyMs int
}

// Healthy reports that this rung's most recent attempt answered.
//
// The LATEST outcome, not a ratio over the window. A lane whose last success
// was at the top of the hour and has failed everything since is down now, and that is the
// only tense this question has — an operator reads this page to decide whether
// to act, and "it worked 59 minutes ago" is not a reason not to.
//
// A rung with no calls at all is not healthy and not unhealthy; it is silent,
// and Calls == 0 is what says so. Reporting silence as either would make an
// unused installation look broken or a dead one look fine.
//
// Decided here rather than left to each reader: two clients deciding what an
// all-failed rung means is how one surface calls an outage while the other does
// not.
func (r RungHealth) Healthy() bool { return r.Calls > 0 && !r.LastOutcomeFailed }

// RungHealthReport reads what every model tier has been doing for the last
// hour. On each tier in bound it counts only attempts by a currently bound model.
//
// Admin-gated through the automation-config write grant, the same door
// UsageReport uses and for the same reason: the closed RBAC object set carries
// no AI-runtime entry, and this is operational configuration rather than
// anybody's own data.
func (m *Meter) RungHealthReport(ctx context.Context, bound map[Tier][]ModelRef) ([]RungHealth, error) {
	return m.rungHealthOver(ctx, bound, HealthWindow)
}

// answerWindow is how far back LastAnswer looks. A week spans a quiet weekend.
const answerWindow = 7 * 24 * time.Hour

// LastAnswer is when a model bound now last answered, and zero when none has in
// answerWindow. A tier counts only while it is bound and its latest attempt
// answered, so a removed tier or one that has failed since adds nothing.
func (m *Meter) LastAnswer(ctx context.Context, bound map[Tier][]ModelRef) (time.Time, error) {
	rungs, err := m.rungHealthOver(ctx, bound, answerWindow)
	if err != nil {
		return time.Time{}, err
	}
	var last time.Time
	for _, rung := range rungs {
		if _, inUse := bound[Tier(rung.Tier)]; !inUse {
			continue
		}
		if rung.Healthy() && rung.LastCallAt != nil && rung.LastCallAt.After(last) {
			last = *rung.LastCallAt
		}
	}
	return last, nil
}

// rungHealthOver reads every tier over one window.
//
// A tier's row reads as "the model bound here". After a rebind, the attempts of
// the model it was bound to before are not this tier's any more. Counted, they
// would show a healthy model as failing, or a broken one as fine once the
// old failures aged out. A tier absent from bound keeps every attempt, since
// nothing says which model it serves now.
func (m *Meter) rungHealthOver(ctx context.Context, bound map[Tier][]ModelRef, window time.Duration) ([]RungHealth, error) {
	if err := auth.Require(ctx, "ai_diagnostics", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{m.now().Add(-window), answeredSentinels}
	failed := failedAttemptSQL("ac", len(args))
	// A canceled attempt says nothing of the tier: its caller left. It is no
	// failure, and it must not stand as the tier's latest outcome either.
	args = append(args, sentinelCanceled)
	notCanceled := fmt.Sprintf("ac.error_sentinel IS DISTINCT FROM $%d", len(args))
	tiers, providers, models := boundColumns(bound)
	args = append(args, tiers, providers, models)
	madeByBound := madeByBoundModelSQL("ac", len(args)-2)
	var out []RungHealth
	err := m.db.Tx(ctx, func(tx pgx.Tx) error {
		// Every attempt counts once, on the tier that made it: a call that
		// walked three rungs is one call on each. An attempt with an error
		// sentinel is a failure on its own tier whether or not a later rung
		// or retry answered the caller — a tier that fails over on every call
		// is failing, and read off terminal attempts alone it would show
		// "N calls, 0 failed" while the rung above did its work. One rule for
		// every tier, the decision lane's included.
		//
		// A same-tier retry is another attempt and counts again. A schema
		// retry's first attempt carries no sentinel — the provider answered
		// and the task's validator refused the text — so it is an answered
		// call: this surface asks whether the tier responds, not whether its
		// answers pass a task's check. None of this raises a false alarm,
		// because Healthy reads the tier's LATEST attempt, not the ratio.
		//
		// Cache hits are excluded: one never reached the provider, so it says
		// nothing about whether the provider is answering, and counting one
		// as a success is how a dead lane reports healthy. An empty tier is a
		// call refused before any rung was chosen, which is no rung's attempt.
		//
		// `metering_failed` is a SUCCESS here. It marks a call the model
		// answered where only the usage-meter write failed (callstore.go), and
		// callstats.go already treats it as served for exactly that reason.
		// `output_withheld` and `output_rejected` are outcomes: a model was
		// reached and decided. `request_rejected` is the provider answering that
		// the request was malformed. Counting any of them would report a
		// responding lane as down (answeredSentinels).
		//
		// Latest is ordered by occurred_at, then attempt, then id: every
		// attempt of one logical call is written in one transaction and shares
		// occurred_at, so within a call the higher attempt is the later one;
		// two calls committed together can tie on both, and neither is later,
		// so the id settles it: arbitrary between them, but the same on every
		// read, so the badge cannot flicker.
		rows, err := tx.Query(ctx, `
			WITH attempts AS (
			  SELECT tier, occurred_at, attempt, id, latency_ms,
			         `+failed+` AS failed,
			         coalesce(error_sentinel, '') AS sentinel
			    FROM ai_call ac
			   WHERE occurred_at >= $1
			     AND `+notCanceled+`
			     AND NOT cache_hit
			     AND tier <> ''
			     AND `+madeByBound+`
			)
			SELECT tier,
			       count(*)                                   AS calls,
			       count(*) FILTER (WHERE failed)             AS failures,
			       coalesce((array_agg(sentinel ORDER BY occurred_at DESC, attempt DESC, id DESC)
			                 FILTER (WHERE failed))[1], '')   AS last_sentinel,
			       max(occurred_at)                           AS last_call_at,
			       coalesce(percentile_disc(0.5) WITHIN GROUP (ORDER BY latency_ms), 0) AS median_latency,
			       -- The LATEST attempt's own outcome, which is what decides
			       -- health. array_agg over the same ordering the sentinel
			       -- uses, so both describe the same most-recent row.
			       coalesce((array_agg(failed ORDER BY occurred_at DESC, attempt DESC, id DESC))[1], false) AS last_failed
			  FROM attempts
			 GROUP BY tier
			 ORDER BY tier`, args...)
		if err != nil {
			return fmt.Errorf("ai: reading rung health: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var h RungHealth
			var median int64
			if err := rows.Scan(&h.Tier, &h.Calls, &h.Failures,
				&h.LastSentinel, &h.LastCallAt, &median, &h.LastOutcomeFailed); err != nil {
				return fmt.Errorf("ai: reading rung health: %w", err)
			}
			h.MedianLatencyMs = int(median)
			out = append(out, h)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// boundColumns spreads bound into three parallel columns for unnest. Never nil:
// a nil slice binds as NULL, and `tier = ANY(NULL)` would drop every attempt
// rather than keep them all.
func boundColumns(bound map[Tier][]ModelRef) (tiers, providers, models []string) {
	tiers = make([]string, 0, len(bound))
	providers = make([]string, 0, len(bound))
	models = make([]string, 0, len(bound))
	for tier, refs := range bound {
		for _, ref := range refs {
			tiers = append(tiers, string(tier))
			providers = append(providers, ref.Provider)
			models = append(models, ref.Model)
		}
	}
	return tiers, providers, models
}

// madeByBoundModelSQL tests whether the ai_call row aliased alias came from
// one of its current models, or from a tier the binding does not name. The
// three columns boundColumns returns are bound from firstArg on.
func madeByBoundModelSQL(alias string, firstArg int) string {
	return fmt.Sprintf(`(NOT %[1]s.tier = ANY($%[2]d::text[])
	  OR (%[1]s.tier, %[1]s.provider, %[1]s.model_id) IN (
	       SELECT * FROM unnest($%[2]d::text[], $%[3]d::text[], $%[4]d::text[])))`,
		alias, firstArg, firstArg+1, firstArg+2)
}
