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
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// claimed tells everybody who heard of a website post who has the record now, and
// a colleague that it was given to them. An event only says that something
// changed. The owner and who gave them the record are read as they are now. So
// late, repeated and reordered events all end in the same lines.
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

// Match declines an update that changed no owner and gave a lead no first reply.
// Every other trigger ends the record itself.
func (claimed) Match(_ context.Context, ev workflow.Event) (bool, error) {
	switch ev.Type {
	case "lead.updated", "contact.updated":
		return activities.NamesTheOwner(ev.Payload) || activities.NamesField(ev.Payload, "first_response_at"), nil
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
	var changed int64
	err = database.WithWriteTx(ctx, w.db.Pool(), func(bound context.Context) error {
		var gone bool
		var owner *ids.UUID
		if err := w.db.Tx(bound, func(tx pgx.Tx) (err error) {
			// One event at a time, so the last to run words the lines for the
			// owner as they stand then.
			if err := storekit.LockWriteIdentity(bound, tx, notices.KindWebsiteLead, to.ID.String()); err != nil {
				return err
			}
			if owner, err = recordOwner(bound, w.db, to); recordGone(err) {
				gone = true
			} else if err != nil {
				return fmt.Errorf("website lead claimed: reading the owner: %w", err)
			}
			store := notices.NewStore(w.db)
			if to != from {
				if changed, err = store.MoveWebsiteLeadLines(bound, tx, from, to); err != nil {
					return err
				}
			}
			if !gone {
				return nil
			}
			taken, err := store.RetractWebsiteLeadLines(bound, tx, to, ids.Nil, nil)
			changed += taken
			return err
		}); err != nil || gone {
			return err
		}
		told, err := w.announce.FollowOwner(bound, to, owner)
		changed += told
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
