// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The core's half of extension.Subscription: which consumer group one unit's
// listener gets, and what happens when an event lands on it.
//
// The consuming machinery is the product's own (a consumer group per listener,
// XREADGROUP, the reclaim pass, dedupe around the handler), so nothing here
// re-implements delivery. What this file owns is the translation: an envelope
// becomes a published Delivery, and the context it runs on is bound to an
// invocation that has nobody behind it.

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/extdelivery"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/instrument"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// systemActor is the actor id a bus delivery runs under — the same spelling
// every other system-driven pass in this layer writes, because the audit rows
// they produce are read together.
const systemActor = "system"

// ComposedSubscription is one registered listener: the declaration, plus the
// identity of the unit that declared it.
//
// The unit's name and version travel WITH the subscription because a delivery
// is attributed like every other extension-carried write — the ledger row a
// handler writes names the unit, its version, and the surface the work arrived
// on, which for a delivery is this subscription. The declaration alone cannot
// say any of that.
type ComposedSubscription struct {
	Unit    extension.Name
	Version extension.Version
	Sub     extension.Subscription
	// composed is the composition the listener was declared in, whose runtime
	// binding each delivery's Runtime is built over.
	composed *Extensions
}

// GroupName is the consumer group this listener consumes on:
// `cg:ext-<unit>-<subscription>`. One group per subscription, not per unit, so
// a handler that keeps failing cannot hold up an unrelated sibling.
// Renaming a subscription starts a fresh group that re-reads retained history.
func (c ComposedSubscription) GroupName() string {
	return kevents.ExtensionGroupPrefix + string(c.Unit) + "-" + c.Sub.Name
}

// Group is the consumer group to run this listener on: its name, its declared
// event types, and the distinct streams they route to.
//
// Deriving the streams from the TYPES is what keeps a unit off streams it did
// not ask for. A listener that names one activity event consumes the activity
// stream and nothing else, so the events it never asked about are not even
// read, let alone filtered in process.
func (c ComposedSubscription) Group() (kevents.Group, error) {
	streams := make([]string, 0, len(c.Sub.Events))
	for _, eventType := range c.Sub.Events {
		stream, err := kevents.StreamFor(eventType)
		if err != nil {
			return kevents.Group{}, fmt.Errorf("compose: extension %q, subscription %q: %w", c.Unit, c.Sub.Name, err)
		}
		if !slices.Contains(streams, stream) {
			streams = append(streams, stream)
		}
	}
	slices.Sort(streams)
	return kevents.Group{Name: c.GroupName(), Streams: streams, Types: kevents.NewTypeSet(c.Sub.Events...)}, nil
}

// Handler is the bus consumer for this listener: it filters to the declared
// types, binds the delivery's authority, and runs the unit's handler under a
// Runtime that lives exactly as long as the delivery.
//
// A delivery runs as the unit's service member when it has a live one that
// holds the unit's secret. Without one the actor is the system principal and
// the core port refuses, because auth.Require does not check that principal.
//
// The correlation id CARRIES THROUGH from the triggering event and the event
// itself becomes the causation, so a fact, the reaction to it, and whatever the
// reaction publishes read as one story rather than three unrelated ones.
func (c ComposedSubscription) Handler(pool *pgxpool.Pool, log *slog.Logger) func(context.Context, kevents.Envelope) error {
	return c.handlerOver(InstallationDB(pool), log)
}

// handlerOver is Handler over an already-resolved handle: the seam a suite
// uses to run a delivery with no pool behind it.
func (c ComposedSubscription) handlerOver(db *database.DB, log *slog.Logger) func(context.Context, kevents.Envelope) error {
	return func(ctx context.Context, env kevents.Envelope) (err error) {
		// Installed FIRST, so it covers the whole delivery rather than the
		// handler alone: a panic anywhere under this frame — the unit's code,
		// or the core's own on its behalf — becomes a failed delivery. There is
		// nothing above it but the subscriber's goroutine, so an unrecovered
		// one takes the entire worker down: the relay, the job runner, every
		// other unit's lane. The entry is then un-acked, so the restarted
		// worker is handed the same event and dies again — one bad delivery
		// would be an installation-wide crash loop. The job seam recovers its
		// tick for a weaker version of the same reason (extjobsrun.go).
		//
		// It becomes an error rather than an ack, deliberately: the entry stays
		// pending and re-delivers, which is right for a panic a retry can clear
		// and merely repetitive for one it cannot. Acking would silently drop a
		// fact somebody's unit was written to react to. The log names the unit
		// and the subscription, which the bus entry cannot.
		reported := false
		defer func() {
			if r := recover(); r != nil {
				if !reported {
					// A panic outside the work (before it, or in the
					// instruments' own frames) has not been reported yet.
					instrument.Panic(ctx, r, debug.Stack())
				}
				log.Error("extension subscription delivery panicked",
					"unit", string(c.Unit), "subscription", c.Sub.Name,
					"event", env.EventID.String(), "type", env.Type, "panic", r)
				err = fmt.Errorf("compose: extension %q subscription %q panicked: %v", c.Unit, c.Sub.Name, r)
			}
		}()
		if !slices.Contains(c.Sub.Events, env.Type) {
			// The group's streams carry more than this listener asked for —
			// one activity event means the whole activity stream — so the
			// filter is ordinary, not a defence. Acked, because a delivery
			// nobody wants is delivered successfully.
			return nil
		}
		// The envelope carries no tenant (ADR-0091 §6); the installation's
		// handle names it, exactly as every other consumer resolves it.
		_, err = db.Workspace(ctx)
		if err != nil {
			return err
		}
		ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: systemActor})
		ctx = principal.WithCorrelationID(ctx, env.Trace.CorrelationID)
		ctx = principal.WithCausationEvent(ctx, env.EventID)

		deps := c.composed.binding()
		seat, hasSeat, err := extdelivery.ServiceMember(ctx, deps.pool, string(c.Unit), func(ctx context.Context, tx pgx.Tx, unit string, member ids.UUID) (bool, error) {
			return memberConnectedTx(ctx, tx, c.composed, unit, member)
		}, liveMemberPrincipal)
		if err != nil {
			return err
		}
		if hasSeat {
			ctx = principal.WithActor(ctx, seat)
		}
		rt := deliveryRuntimeFor(ctx, string(c.Unit), string(c.Version), "subscription/"+c.Sub.Name, deps)
		rt.actsAsSeat = hasSeat
		defer rt.release()
		return instrument.Work(ctx, extension.Work{Kind: extension.WorkSubscription, Name: c.Sub.Name, Unit: string(c.Unit)},
			func(ctx context.Context) error {
				// Reported inside the Work hooks, so a unit's Work context
				// reaches Panic. Then re-raised for the recovery above. That
				// converts it to an error and logs it once.
				defer func() {
					if r := recover(); r != nil {
						reported = true
						instrument.Panic(ctx, r, debug.Stack())
						panic(r)
					}
				}()
				binding := extension.HomeBinding{Kind: "subscription", Name: c.Sub.Name}
				return c.composed.runHomeHandler(ctx, rt, binding, 0, log.With("event_id", env.EventID.String()), func() error { return c.Sub.Handle(ctx, rt, deliveryOf(env)) })
			})
	}
}

// deliveryOf renders an envelope as the published Delivery.
//
// Ids become strings because the published surface exports no id type, and the
// entity ref is passed through as it arrived — including empty, for the core's
// entity-less pipeline events, which Delivery.Entity says a handler must check
// for rather than have invented a zero UUID here to hide.
func deliveryOf(env kevents.Envelope) extension.Delivery {
	d := extension.Delivery{
		EventID:    env.EventID.String(),
		Type:       env.Type,
		OccurredAt: env.OccurredAt,
		Payload:    env.Payload,
	}
	if env.Entity.Type != "" && !env.Entity.ID.IsZero() {
		d.Entity = extension.EntityRef{Type: env.Entity.Type, ID: env.Entity.ID.String()}
	}
	return d
}
