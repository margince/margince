// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// claimed keeps everybody who was told of a website post up to date on who has
// the record, and tells a colleague who was given it. It reads the owner the
// record has now, so a late or repeated event says nothing out of date.
type claimed struct {
	db       *database.DB
	announce *Announcer
}

// ClaimedWorkflow is the handler that follows a website lead's owner.
//
//nolint:ireturn // Workflow registration accepts handlers.
func ClaimedWorkflow(db *database.DB, announce *Announcer) workflow.Handler {
	return claimed{db: db, announce: announce}
}

func (claimed) Spec() workflow.Spec {
	return workflow.Spec{
		Name: "website_lead_claimed",
		Trigger: workflow.Trigger{
			EventType:            "lead.updated",
			AdditionalEventTypes: []string{"lead.disqualified", "lead.promoted", "lead.merged", "contact.updated", "contact.archived", "contact.merged"},
		},
		Tier: mcp.TierAutoExecute,
		// A second pass finds every line already worded for the owner it reads.
		RedrivableWithoutDuplicating: true,
		ReplaysAfterFailedApply:      true,
	}
}

// Match declines an update that changed no owner. Every other trigger ends the
// record itself.
func (claimed) Match(_ context.Context, ev workflow.Event) (bool, error) {
	switch ev.Type {
	case "lead.updated", "contact.updated":
		return activities.NamesTheOwner(ev.Payload), nil
	}
	return true, nil
}

func (claimed) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{Kind: workflow.ActionUpdateRecord, Target: ev.Entity}}}, nil
}

func (w claimed) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	ctx = principal.SystemActing(ctx, "system:website-lead-claimed")
	from, to, err := offeredRecord(ev)
	if err != nil {
		return workflow.RunResult{}, err
	}
	owner, err := recordOwner(ctx, w.db, to)
	gone := recordGone(err)
	if err != nil && !gone {
		return workflow.RunResult{}, fmt.Errorf("website lead claimed: reading the owner: %w", err)
	}
	var changed int64
	err = database.WithWriteTx(ctx, w.db.Pool(), func(bound context.Context) error {
		if err := w.db.Tx(bound, func(tx pgx.Tx) (err error) {
			store := notices.NewStore(w.db)
			if to != from {
				if changed, err = store.MoveWebsiteLeadLines(bound, tx, from, to); err != nil {
					return err
				}
			}
			if gone {
				taken, err := store.RetractWebsiteLeadLines(bound, tx, to, ids.Nil, nil)
				changed += taken
				return err
			}
			return nil
		}); err != nil || gone {
			return err
		}
		told, err := w.announce.FollowOwner(bound, to, owner, assignment{by: gaveIt(ev, owner), at: ev.OccurredAt})
		changed += told
		return err
	})
	if err != nil || changed == 0 {
		return workflow.RunResult{}, err
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

// gaveIt is the colleague whose update gave the record to the owner it has now.
// It is nil for a merge, which gives nobody anything, and for an event that a
// later change has overtaken.
func gaveIt(ev workflow.Event, owner *ids.UUID) ids.UUID {
	if owner == nil || (ev.Type != "lead.updated" && ev.Type != "contact.updated") {
		return ids.Nil
	}
	type change struct {
		Owner *ids.UUID `json:"owner_id"`
	}
	var update struct {
		Changed struct {
			change
			Delta change `json:"delta"`
		} `json:"changed_fields"`
	}
	if err := json.Unmarshal(ev.Payload, &update); err != nil {
		return ids.Nil
	}
	if !sameSeat(update.Changed.Owner, owner) && !sameSeat(update.Changed.Delta.Owner, owner) {
		return ids.Nil
	}
	return humanBehind(ev.Actor)
}

// humanBehind is the colleague whose act an event reports, or nil for the
// product's own. An automation acts for whoever set it up, who did nothing now.
func humanBehind(actor kevents.Actor) ids.UUID {
	if actor.Type == string(principal.PrincipalSystem) {
		return ids.Nil
	}
	if actor.OnBehalfOf != nil {
		return *actor.OnBehalfOf
	}
	text, human := strings.CutPrefix(actor.ID, "human:")
	id, err := ids.Parse(text)
	if !human || err != nil {
		return ids.Nil
	}
	return id
}

func (claimed) IdempotencyKey(ev workflow.Event) string {
	return "website_lead_claimed:" + ev.ID.String()
}

// offeredRecord is the record an offer names, and the one that holds the
// visitor's post now. They differ only after a merge, whose survivor the team
// can still take.
func offeredRecord(ev workflow.Event) (from, to notices.Target, err error) {
	from = notices.Target{Type: leadType, ID: ev.Entity.ID}
	if ev.Entity.Type == datasource.EntityContact {
		from.Type = "contact"
	}
	if ev.Type != "lead.merged" && ev.Type != "contact.merged" {
		return from, from, nil
	}
	var merge struct {
		From ids.UUID `json:"merged_from_id"`
		Into ids.UUID `json:"merged_into_id"`
	}
	if err := json.Unmarshal(ev.Payload, &merge); err != nil {
		return from, from, fmt.Errorf("website lead claimed: reading the merge: %w", err)
	}
	from.ID = merge.From
	to = from
	to.ID = merge.Into
	return from, to, nil
}
