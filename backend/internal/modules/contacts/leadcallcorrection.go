// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Following a call that was corrected or deleted after its lead had read it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

const activityArchivedEvent = "activity.archived"

// leadCallCorrection keeps a lead's first response true to its calls. A call
// corrected to one that reached somebody answers the lead. A call that no longer
// did, or that was deleted, takes back the stamp it wrote.
type leadCallCorrection struct{ store *Store }

func (leadCallCorrection) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    "lead_call_correction",
		Trigger: workflow.Trigger{EventType: "activity.updated", AdditionalEventTypes: []string{activityArchivedEvent}},
		Tier:    mcp.TierAutoExecute,
		// Every pass reads the call and the lead as they stand, so a second one
		// finds the stamp already where the calls put it.
		RedrivableWithoutDuplicating: true,
	}
}

// Match admits a deleted activity and an update that touched a call's outcome.
// A deletion does not say what kind it deleted, so Apply asks.
func (leadCallCorrection) Match(_ context.Context, ev workflow.Event) (bool, error) {
	if ev.Type == activityArchivedEvent {
		return true, nil
	}
	if len(ev.Payload) == 0 {
		return false, nil
	}
	var updated eventsapi.PublicEventActivityUpdated
	if err := json.Unmarshal(ev.Payload, &updated); err != nil {
		return false, fmt.Errorf("contacts: decoding the updated activity: %w", err)
	}
	return updated.ChangedFields.CallOutcome != nil || updated.ChangedFields.CallOutcomeCleared != nil, nil
}

func (leadCallCorrection) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionUpdateRecord, Target: ev.Entity,
	}}}, nil
}

func (w leadCallCorrection) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, token *workflow.ApprovalToken) (workflow.RunResult, error) {
	released, err := w.store.releaseCallStamps(ctx, ids.From[ids.ActivityKind](ev.Entity.ID))
	if err != nil {
		return workflow.RunResult{}, err
	}
	// A corrected call is then read as a new one is. A deleted one reads as no touch.
	applied := released
	for _, read := range []workflow.Handler{leadFirstResponse(w), leadStatusLadder(w)} {
		result, err := read.Apply(ctx, ev, eff, token)
		if err != nil {
			return workflow.RunResult{}, err
		}
		applied = applied || len(result.Applied) > 0
	}
	if !applied {
		return workflow.RunResult{}, nil
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

func (leadCallCorrection) IdempotencyKey(ev workflow.Event) string {
	return "lead_call_correction:" + ev.ID.String()
}

// releaseCallStamps takes back the first response this call wrote on each lead
// it is filed on, unless the call still answers. It says whether any stamp moved.
func (s *Store) releaseCallStamps(ctx context.Context, call ids.ActivityID) (bool, error) {
	released := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT l.lead_id FROM activity_link l JOIN activity a ON a.id = l.activity_id
			WHERE a.id = $1 AND a.kind = '`+touchCall+`' AND a.restricted_at IS NULL AND l.lead_id IS NOT NULL ORDER BY l.lead_id`, call)
		if err != nil {
			return fmt.Errorf("read the leads a call is filed on: %w", err)
		}
		leads, err := pgx.CollectRows(rows, pgx.RowTo[ids.LeadID])
		if err != nil {
			return fmt.Errorf("read the leads a call is filed on: %w", err)
		}
		for _, lead := range leads {
			moved, err := releaseCallStampTx(ctx, tx, lead, call, slaNow(ctx))
			if err != nil {
				return fmt.Errorf("release a call's first response, lead %s: %w", lead, err)
			}
			released = released || moved
		}
		return nil
	})
	return released, err
}

func releaseCallStampTx(ctx context.Context, tx pgx.Tx, leadID ids.LeadID, call ids.ActivityID, now time.Time) (bool, error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionUpdate); err != nil {
		return false, err
	}
	if err := auth.EnsureWritableLive(ctx, tx, leadEntity, leadID.UUID); errors.Is(err, apperrors.ErrNotFound) {
		return false, nil // closed or gone: it owes no reply
	} else if err != nil {
		return false, err
	}
	lock, err := storekit.LockRow(ctx, tx, leadEntity, leadID.UUID, storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var wrote bool
	if err := tx.QueryRow(ctx, `SELECT coalesce(first_response_marked_by IS NULL AND first_response_at IN (`+callStampsSQL+`), false)
		FROM lead WHERE id = $1`, leadID, call).Scan(&wrote); err != nil {
		return false, fmt.Errorf("read whether the call wrote the stamp: %w", err)
	}
	if !wrote {
		return false, nil
	}
	return restampFromTouchesTx(ctx, tx, lock, leadID, now)
}

// callStampsSQL are the stamps the call $2 can have written on lead. There is one
// for the time it holds and one for each time it held before an edit.
var callStampsSQL = `SELECT ` + firstResponseAtSQL("lead", occurredday.ProvenSQL("held")) + ` FROM (
	SELECT occurred_at, occurred_precision FROM activity WHERE id = $2 AND restricted_at IS NULL
	UNION ALL
	SELECT coalesce(CAST(past.before->>'occurred_at' AS timestamptz), a.occurred_at),
	       coalesce(past.before->>'occurred_precision', a.occurred_precision)
	  FROM audit_log past JOIN activity a ON a.id = past.entity_id
	 WHERE past.entity_type = 'activity' AND past.entity_id = $2 AND a.restricted_at IS NULL AND past.before ?| ARRAY['occurred_at', 'occurred_precision']
	) held`
