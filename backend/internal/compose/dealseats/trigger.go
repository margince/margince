// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package dealseats seats on a deal the contacts and colleagues its own records name.
//
// Their side is a contact at the deal's company who took part in an activity
// filed on the deal. It is also such a contact whose whole name the deal's
// description or such an activity carries. Our side is a colleague who took part in such an activity, or whom
// one names. A chat channel's summary note names who spoke, so a channel linked
// to the deal seats the colleagues who talk there.
//
// Margince writes the seat directly, marked with Source, and never creates a
// contact. A seat someone removed is never written again.
package dealseats

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	eventActivityCaptured = "activity.captured"
	eventActivityUpdated  = "activity.updated"
	eventDealCreated      = "deal.created"
	eventDealStageChanged = "deal.stage_changed"
	eventDealUpdated      = "deal.updated"
)

// actor is the principal every seat is written as.
var actor = principal.Principal{
	Type: principal.PrincipalSystem, ID: "system:" + Source,
	Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
}

// Trigger is the cg:deal-seats consumer.
type Trigger struct {
	pool     *pgxpool.Pool
	contacts *contacts.Store
	log      *slog.Logger
}

// New builds the consumer.
func New(pool *pgxpool.Pool, store *contacts.Store, log *slog.Logger) *Trigger {
	return &Trigger{pool: pool, contacts: store, log: log}
}

// HandleEvent fills the seats of every deal the event touches. An event that
// cannot change who a deal names answers nil.
func (t *Trigger) HandleEvent(ctx context.Context, env events.Envelope) error {
	if !events.DealSeatsTypes.Has(env.Type) {
		return nil
	}
	if env.Entity.ID == ids.Nil || !t.names(ctx, env) {
		return nil
	}
	ctx = principal.WithCorrelationID(principal.WithActor(ctx, actor), env.Trace.CorrelationID)
	deals, fired := []ids.UUID{env.Entity.ID}, ids.Nil
	if env.Entity.Type == "activity" {
		fired = env.Entity.ID
		var err error
		if deals, err = t.dealsOf(ctx, env.Entity.ID); err != nil {
			return err
		}
	}
	for _, deal := range deals {
		if err := database.WithTx(ctx, t.pool, func(tx pgx.Tx) error { return t.seat(ctx, tx, deal, fired) }); err != nil {
			return fmt.Errorf("dealseats: seating deal %s: %w", deal, err)
		}
	}
	return nil
}

// names reports whether the event can change who a deal names. A new deal or
// activity can, and so can a stage move, which may reopen a deal. A deal edit
// counts when its description or company changed. An activity edit counts when
// its text, audience, assignee, deal or attendees changed, or when it came back.
func (t *Trigger) names(ctx context.Context, env events.Envelope) bool {
	switch env.Type {
	case eventActivityCaptured, eventDealCreated, eventDealStageChanged:
		return true
	case eventDealUpdated:
		var payload crmcontracts.PublicEventDealUpdated
		if !t.read(ctx, env, &payload) {
			return false
		}
		_, described := payload.ChangedFields["description"]
		_, moved := payload.ChangedFields["company_id"]
		return described || moved
	case eventActivityUpdated:
		var payload crmcontracts.PublicEventActivityUpdated
		if !t.read(ctx, env, &payload) {
			return false
		}
		changed := payload.ChangedFields
		return changed.Body != nil || changed.Subject != nil || changed.Audience != nil ||
			changed.AssigneeId != nil || changed.Relinked != nil || changed.Restored != nil ||
			changed.ParticipantsChanged != nil
	}
	return false
}

//craft:ignore naked-any the destination is json.Unmarshal's, and each caller passes a different generated payload struct
func (t *Trigger) read(ctx context.Context, env events.Envelope, into any) bool {
	if err := json.Unmarshal(env.Payload, into); err != nil {
		t.log.WarnContext(ctx, "deal seats: unreadable payload", "event", env.EventID.String(), "type", env.Type, "err", err)
		return false
	}
	return true
}

func (t *Trigger) dealsOf(ctx context.Context, activity ids.UUID) ([]ids.UUID, error) {
	var deals []ids.UUID
	err := database.WithTx(ctx, t.pool, func(tx pgx.Tx) error {
		var err error
		deals, err = idList(ctx, tx, `SELECT DISTINCT deal_id FROM activity_link
			WHERE activity_id = $1 AND entity_type = 'deal'`, activity)
		return err
	})
	return deals, err
}
