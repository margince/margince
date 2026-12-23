// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// claimed takes back the offer a website post made to its team once somebody
// owns the record, or nobody can claim it any more. It reads the owner the
// record has now, so a late or repeated event cannot bring the offer back.
type claimed struct{ db *database.DB }

// ClaimedWorkflow is the handler that ends a team's offer.
//
//nolint:ireturn // Workflow registration accepts handlers.
func ClaimedWorkflow(db *database.DB) workflow.Handler { return claimed{db: db} }

func (claimed) Spec() workflow.Spec {
	return workflow.Spec{
		Name: "website_lead_claimed",
		Trigger: workflow.Trigger{
			EventType:            "lead.updated",
			AdditionalEventTypes: []string{"lead.disqualified", "lead.promoted", "lead.merged", "contact.updated", "contact.archived", "contact.merged"},
		},
		Tier: mcp.TierAutoExecute,
		// A second pass matches only offers still standing, and the first left none.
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
	err = w.db.Tx(ctx, func(tx pgx.Tx) error {
		store := notices.NewStore(w.db)
		if to != from {
			if changed, err = store.MoveWebsiteLeadClaims(ctx, tx, from, to); err != nil {
				return err
			}
		}
		if owner == nil && !gone {
			return nil
		}
		taken, err := store.RetractWebsiteLeadClaims(ctx, tx, to, owner)
		changed += taken
		return err
	})
	if err != nil || changed == 0 {
		return workflow.RunResult{}, err
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

func (claimed) IdempotencyKey(ev workflow.Event) string {
	return "website_lead_claimed:" + ev.ID.String()
}

// offeredRecord is the record an offer names, and the one that holds the
// visitor's post now. They differ only after a merge, whose survivor the team
// can still claim.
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
