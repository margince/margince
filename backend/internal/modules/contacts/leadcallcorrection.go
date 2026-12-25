// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Following a call that changed after its lead had read it.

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
// corrected to one that reached somebody answers the lead, and so does one whose
// deletion was undone. A call that no longer did, that was deleted or that was
// filed on another lead takes back the stamp it wrote.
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

// Match admits a deletion and each update that can change what a call answers.
// That is its outcome, its time, its lead or an undone deletion. Most of these
// do not say that the activity is a call, so Apply asks.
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
	changed := updated.ChangedFields
	return changed.CallOutcome != nil || changed.CallOutcomeCleared != nil ||
		changed.OccurredAt != nil || changed.OccurredPrecision != nil || changed.Restored != nil ||
		(changed.Relinked != nil && changed.Relinked.EntityType == leadEntity), nil
}

func (leadCallCorrection) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionUpdateRecord, Target: ev.Entity,
	}}}, nil
}

func (w leadCallCorrection) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, token *workflow.ApprovalToken) (workflow.RunResult, error) {
	isCall, released, err := w.store.releaseCallStamps(ctx, ids.From[ids.ActivityKind](ev.Entity.ID))
	if err != nil || !isCall {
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
// it is or was filed on, unless the call still answers there. It says whether
// the activity is a call, and whether any stamp moved.
func (s *Store) releaseCallStamps(ctx context.Context, call ids.ActivityID) (isCall, released bool, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity WHERE id = $1 AND kind = '`+touchCall+`' AND restricted_at IS NULL)`,
			call).Scan(&isCall); err != nil {
			return fmt.Errorf("read whether an activity is a call: %w", err)
		}
		if !isCall {
			return nil
		}
		leads, err := leadsACallWasFiledOn(ctx, tx, call)
		if err != nil {
			return err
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
	return isCall, released, err
}

// leadsACallWasFiledOn are the leads the call is linked to and those it was
// moved away from. A lead merged since then stands for its survivor, which
// carries its stamp.
func leadsACallWasFiledOn(ctx context.Context, tx pgx.Tx, call ids.ActivityID) ([]ids.LeadID, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT coalesce(l.merged_into_id, l.id) AS lead FROM lead l WHERE l.id IN (
			SELECT lead_id FROM activity_link WHERE activity_id = $1 AND lead_id IS NOT NULL
			UNION ALL
			SELECT CAST(past.after->>'entity_id' AS uuid) FROM audit_log past
			 WHERE past.entity_type = 'activity' AND past.entity_id = $1 AND past.action = 'activity_relink' AND past.after->>'entity_type' = 'lead'
			UNION ALL
			SELECT CAST(jsonb_array_elements_text(past.before->'entity_ids') AS uuid) FROM audit_log past
			 WHERE past.entity_type = 'activity' AND past.entity_id = $1 AND past.action = 'activity_relink' AND past.before->>'entity_type' = 'lead')
		ORDER BY lead`, call)
	if err != nil {
		return nil, fmt.Errorf("read the leads a call was filed on: %w", err)
	}
	leads, err := pgx.CollectRows(rows, pgx.RowTo[ids.LeadID])
	if err != nil {
		return nil, fmt.Errorf("read the leads a call was filed on: %w", err)
	}
	return leads, nil
}

func releaseCallStampTx(ctx context.Context, tx pgx.Tx, leadID ids.LeadID, call ids.ActivityID, now time.Time) (bool, error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionUpdate); err != nil {
		return false, err
	}
	if err := auth.EnsureWritableLive(ctx, tx, leadEntity, leadID.UUID); errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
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
// for each time it holds or held before an edit, against each age the lead had.
var callStampsSQL = `SELECT ` + firstResponseAtSQL("aged", occurredday.ProvenSQL("held")) + ` FROM (
	SELECT occurred_at, occurred_precision FROM activity WHERE id = $2 AND restricted_at IS NULL
	UNION ALL
	SELECT coalesce(CAST(past.before->>'occurred_at' AS timestamptz), a.occurred_at),
	       coalesce(past.before->>'occurred_precision', a.occurred_precision)
	  FROM audit_log past JOIN activity a ON a.id = past.entity_id
	 WHERE past.entity_type = 'activity' AND past.entity_id = $2 AND a.restricted_at IS NULL AND past.before ?| ARRAY['occurred_at', 'occurred_precision']
	) held CROSS JOIN (
	SELECT own.created_at FROM lead own WHERE own.id IN (` + foldedLeadsSQL + `)
	UNION
	SELECT CAST(was.before->>'created_at' AS timestamptz) FROM audit_log was
	 WHERE was.entity_type = 'lead' AND was.entity_id IN (` + foldedLeadsSQL + `) AND was.before->>'created_at' IS NOT NULL
	) aged`

// foldedLeadsSQL are the lead $1 and every lead merged into it. A stamp written
// on one of them came along, clamped to the age that lead had.
const foldedLeadsSQL = `WITH RECURSIVE folded AS (
	SELECT CAST($1 AS uuid) AS id
	UNION
	SELECT source.id FROM lead source JOIN folded ON source.merged_into_id = folded.id
	) SELECT id FROM folded`
