// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package dealstanding queues the recompute of an open deal's stored standing
// when something the standing rests on changes.
package dealstanding

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// backlogWindow skips replayed history: a new consumer group starts at the
// stream's beginning, and the backfill job covers old rows.
const backlogWindow = 7 * 24 * time.Hour

// actor is the principal the lookups run as.
const actor = "system:deal-standing"

// Enqueue queues one recompute of the deal, in the transaction it is given.
type Enqueue func(ctx context.Context, tx pgx.Tx, deal ids.UUID) error

// Lookups answers which open deals a record an event names belongs to. The
// deals store implements it.
type Lookups interface {
	OpenDealsOfActivityTx(ctx context.Context, tx pgx.Tx, activity ids.UUID) ([]ids.UUID, error)
	OpenDealsOfContractTx(ctx context.Context, tx pgx.Tx, contract ids.UUID) ([]ids.UUID, error)
	OpenDealsOfSignalTx(ctx context.Context, tx pgx.Tx, signal ids.UUID) ([]ids.UUID, error)
	OpenDealsOfCompanyTx(ctx context.Context, tx pgx.Tx, company ids.UUID) ([]ids.UUID, error)
	OpenDealsOfOwnerTx(ctx context.Context, tx pgx.Tx, owner ids.UUID) ([]ids.UUID, error)
	OpenDealsOfContactTx(ctx context.Context, tx pgx.Tx, contact ids.UUID) ([]ids.UUID, error)
	OpenDealsSharingActivityTx(ctx context.Context, tx pgx.Tx, deals []ids.UUID) ([]ids.UUID, error)
	OpenDealsRelinkedAwayTx(ctx context.Context, tx pgx.Tx, audit ids.UUID) ([]ids.UUID, error)
}

// Trigger is the cg:deal-standing consumer: one recompute for each deal an
// event can move.
type Trigger struct {
	pool    *pgxpool.Pool
	lookups Lookups
	enqueue Enqueue
	log     *slog.Logger
	now     func() time.Time
}

// New builds the consumer.
func New(pool *pgxpool.Pool, lookups Lookups, enqueue Enqueue, log *slog.Logger) *Trigger {
	return &Trigger{pool: pool, lookups: lookups, enqueue: enqueue, log: log, now: time.Now}
}

// WithClock sets the clock the backlog window is read against.
func (t *Trigger) WithClock(now func() time.Time) *Trigger {
	withClock := *t
	withClock.now = now
	return &withClock
}

// HandleEvent queues a recompute for each deal the event can move.
func (t *Trigger) HandleEvent(ctx context.Context, env events.Envelope) error {
	if !events.DealStandingTypes.Has(env.Type) || t.now().Sub(env.OccurredAt) > backlogWindow {
		return nil
	}
	ctx = principal.SystemActing(ctx, actor)
	return pgx.BeginFunc(ctx, t.pool, func(tx pgx.Tx) error {
		dealIDs, err := t.dealsOf(ctx, tx, env)
		if err != nil {
			return err
		}
		for _, deal := range dealIDs {
			if err := t.enqueue(ctx, tx, deal); err != nil {
				return err
			}
		}
		return nil
	})
}

// DealsOf names the open deals an event moves, in the caller's transaction, for
// a consumer of its own that reacts to the same changes. It decides nothing
// about whether the type counts.
func (t *Trigger) DealsOf(ctx context.Context, tx pgx.Tx, env events.Envelope) ([]ids.UUID, error) {
	return t.dealsOf(principal.SystemActing(ctx, actor), tx, env)
}

// dealsOf names the deals an event moves, by the family its type belongs to.
// A deal event names its own deal even when the deal has closed, because the
// recompute then clears the stored standing.
func (t *Trigger) dealsOf(ctx context.Context, tx pgx.Tx, env events.Envelope) ([]ids.UUID, error) {
	family, _, _ := strings.Cut(env.Type, ".")
	switch family {
	case "activity":
		return t.dealsOfActivity(ctx, tx, env)
	case "retention":
		return t.dealsOfRetention(ctx, tx, env)
	case "user_timezone":
		return t.lookups.OpenDealsOfOwnerTx(ctx, tx, env.Entity.ID)
	case "user", "role", "team":
		return t.dealsOfMember(ctx, tx, env)
	case "contract":
		return t.lookups.OpenDealsOfContractTx(ctx, tx, env.Entity.ID)
	case "signal":
		return t.lookups.OpenDealsOfSignalTx(ctx, tx, env.Entity.ID)
	case "company":
		if !t.changesOwner(ctx, env) {
			return nil, nil
		}
		return t.lookups.OpenDealsOfCompanyTx(ctx, tx, env.Entity.ID)
	case "deal":
		return t.dealsOfDeal(ctx, tx, env)
	}
	return t.namedDeal(ctx, env), nil
}

// dealsOfActivity is the open deals the activity is filed on now.
// A relink also names the deals it took the activity off.
// Only its audit row holds them, as the links it removed.
// The event carries that row's id.
func (t *Trigger) dealsOfActivity(ctx context.Context, tx pgx.Tx, env events.Envelope) ([]ids.UUID, error) {
	out, err := t.lookups.OpenDealsOfActivityTx(ctx, tx, env.Entity.ID)
	if err != nil || env.Type != "activity.updated" || env.Trace.AuditLogID == ids.Nil {
		return out, err
	}
	away, err := t.lookups.OpenDealsRelinkedAwayTx(ctx, tx, env.Trace.AuditLogID)
	return append(out, away...), err
}

// dealsOfRetention maps a restriction or an erasure to the deals it can move.
// A restriction names its activity in the payload. An erasure names its record
// as the event's entity, and only an activity or a contact reaches a deal.
func (t *Trigger) dealsOfRetention(ctx context.Context, tx pgx.Tx, env events.Envelope) ([]ids.UUID, error) {
	if env.Type == "retention.restricted" {
		var restricted struct {
			Activity ids.UUID `json:"activity_id"`
		}
		if !t.read(ctx, env, &restricted) || restricted.Activity == ids.Nil {
			return nil, nil
		}
		return t.lookups.OpenDealsOfActivityTx(ctx, tx, restricted.Activity)
	}
	switch env.Entity.Type {
	case "activity":
		return t.lookups.OpenDealsOfActivityTx(ctx, tx, env.Entity.ID)
	case "contact":
		return t.lookups.OpenDealsOfContactTx(ctx, tx, env.Entity.ID)
	}
	return nil, nil
}

// dealsOfMember is the open deals owned by the member whose access an event
// changes. A team event that moves no member names none.
func (t *Trigger) dealsOfMember(ctx context.Context, tx pgx.Tx, env events.Envelope) ([]ids.UUID, error) {
	var changed struct {
		User ids.UUID `json:"user_id"`
	}
	if !t.read(ctx, env, &changed) || changed.User == ids.Nil {
		return nil, nil
	}
	return t.lookups.OpenDealsOfOwnerTx(ctx, tx, changed.User)
}

// dealsOfDeal is the deal itself and the open deals that share an activity with
// it. A deal that opens, closes or merges changes what a shared message counts for.
func (t *Trigger) dealsOfDeal(ctx context.Context, tx pgx.Tx, env events.Envelope) ([]ids.UUID, error) {
	own := t.dealEvent(ctx, env)
	sharing, err := t.lookups.OpenDealsSharingActivityTx(ctx, tx, own)
	return append(own, sharing...), err
}

// dealEvent is the deal itself, and for a merge the survivor too.
func (t *Trigger) dealEvent(ctx context.Context, env events.Envelope) []ids.UUID {
	out := []ids.UUID{env.Entity.ID}
	if env.Type == "deal.merged" {
		var merged struct {
			Into ids.UUID `json:"merged_into_id"`
		}
		if t.read(ctx, env, &merged) && merged.Into != ids.Nil {
			out = append(out, merged.Into)
		}
	}
	return out
}

// namedDeal reads the deal an offer or deal room event carries.
func (t *Trigger) namedDeal(ctx context.Context, env events.Envelope) []ids.UUID {
	var named struct {
		Deal ids.UUID `json:"deal_id"`
	}
	if !t.read(ctx, env, &named) || named.Deal == ids.Nil {
		return nil
	}
	return []ids.UUID{named.Deal}
}

// changesOwner says whether a company update moved its owner, which decides
// who the deal signals of that company belong to.
func (t *Trigger) changesOwner(ctx context.Context, env events.Envelope) bool {
	var updated struct {
		Changed map[string]json.RawMessage `json:"changed_fields"`
	}
	if !t.read(ctx, env, &updated) {
		return false
	}
	_, moved := updated.Changed["owner_id"]
	return moved
}

//craft:ignore naked-any the destination is json.Unmarshal's, and each caller passes its own payload shape
func (t *Trigger) read(ctx context.Context, env events.Envelope, into any) bool {
	if err := json.Unmarshal(env.Payload, into); err != nil {
		t.log.WarnContext(ctx, "deal standing trigger: unreadable payload", "event", env.EventID.String(), "type", env.Type, "err", err)
		return false
	}
	return true
}
