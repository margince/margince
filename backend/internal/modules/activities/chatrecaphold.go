// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A held recap is a chat summary note whose audience is `selected` with no
// member and whose reason is auth.RecapHeldReason. The audience gates refuse it
// to every person, so only a release, which is a human act, opens it again.

// HoldChatSummaryTx holds the recap a hook asked to hold. It does nothing for a
// recap already held. The unit that asked is named in the audit row.
func (s *Store) HoldChatSummaryTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, unit string) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	var stored string
	err := tx.QueryRow(ctx, `
		SELECT audience FROM activity a
		 WHERE a.id = $1 AND `+chatSummarySourceSQL()+` AND a.kind = 'note'
		   AND a.audience_reason IS DISTINCT FROM $2 AND a.restricted_at IS NULL FOR NO KEY UPDATE`,
		id, auth.RecapHeldReason).Scan(&stored)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("activities: reading the recap to hold: %w", err)
	}
	before := map[string]any{"audience": stored, "audience_reason": ""}
	after := map[string]any{"audience": "selected", "audience_reason": auth.RecapHeldReason}
	if err := moveRecapAudienceTx(ctx, tx, id, "hold", before, after, map[string]any{"held_by_extension": unit}); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM activity_audience_member WHERE activity_id = $1`, id)
	return err
}

// ReleaseHeldChatSummary opens a held recap to the record's readers. Only a
// signed-in member who may change capture settings does it, never an agent.
// A recap that is not held answers not found, so a repeat writes nothing.
func (s *Store) ReleaseHeldChatSummary(ctx context.Context, id ids.ActivityID) error {
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	if err := auth.Require(ctx, "capture_settings", principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var stored string
		err := tx.QueryRow(ctx, `
			SELECT audience FROM activity a
			 WHERE a.id = $1 AND a.audience_reason = $2 AND a.archived_at IS NULL AND a.restricted_at IS NULL
			   FOR NO KEY UPDATE`, id, auth.RecapHeldReason).Scan(&stored)
		if err == pgx.ErrNoRows {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("activities: reading the held recap to release: %w", err)
		}
		before := map[string]any{"audience": stored, "audience_reason": auth.RecapHeldReason}
		after := map[string]any{"audience": "workspace", "audience_reason": ""}
		return moveRecapAudienceTx(ctx, tx, id, "release", before, after, nil)
	})
}

// moveRecapAudienceTx writes the audience image after with the audit row and
// event every audience change carries.
func moveRecapAudienceTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, action string, before, after map[string]any, evidence map[string]any) error {
	if _, err := tx.Exec(ctx, `UPDATE activity SET audience = $2, audience_reason = NULLIF($3, '') WHERE id = $1`, id, after["audience"], after["audience_reason"]); err != nil {
		return fmt.Errorf("activities: moving a recap to %v: %w", after["audience"], err)
	}
	changedBefore, changedAfter := storekit.ChangedColumns(before, after)
	auditID, err := storekit.AuditWithEvidence(ctx, tx, action, "activity", id.UUID, changedBefore, changedAfter, evidence)
	if err != nil {
		return err
	}
	audience := eventsapi.PublicEventActivityChangedFieldsAudience(fmt.Sprint(after["audience"]))
	return storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{Audience: &audience},
	})
}

// HeldChatSummary is what the release list says of a held recap: its title and
// the record it is filed under, never its text.
type HeldChatSummary struct {
	ID         ids.UUID
	Title      string
	RecordType string
	RecordID   ids.UUID
	HeldAt     time.Time
}

// ListHeldChatSummaries lists the recaps a hook held, newest first, for the
// member who may release them.
func (s *Store) ListHeldChatSummaries(ctx context.Context) ([]HeldChatSummary, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "capture_settings", principal.ActionUpdate); err != nil {
		return nil, err
	}
	var out []HeldChatSummary
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT a.id, coalesce(a.subject, ''), l.entity_type, coalesce(l.deal_id, l.project_id, l.company_id, l.contact_id, '00000000-0000-0000-0000-000000000000'::uuid), a.updated_at
			  FROM activity a
			  JOIN LATERAL (SELECT * FROM activity_link k WHERE k.activity_id = a.id ORDER BY k.entity_type LIMIT 1) l ON true
			 WHERE a.audience_reason = $1 AND a.archived_at IS NULL AND a.restricted_at IS NULL
			 ORDER BY a.updated_at DESC, a.id DESC LIMIT 200`, auth.RecapHeldReason)
		if err != nil {
			return fmt.Errorf("activities: listing held recaps: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (HeldChatSummary, error) {
			var h HeldChatSummary
			return h, row.Scan(&h.ID, &h.Title, &h.RecordType, &h.RecordID, &h.HeldAt)
		})
		return err
	})
	return out, err
}
