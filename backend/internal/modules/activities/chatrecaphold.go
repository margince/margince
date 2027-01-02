// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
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

// A held recap is a chat summary note whose audience is `selected` and whose
// reason is auth.RecapHeldReason. The audience gates refuse it to every
// reader, so only a release, which is a human act, opens it again. The hold
// audit row records the audience and reason the note had, and the member rows
// stay, so a release restores what was there.

// HoldChatSummaryTx holds the recap a hook asked to hold. It does nothing for a
// recap already held, and answers the version it then has, 0 when it wrote
// nothing. The unit that asked is named in the audit row.
func (s *Store) HoldChatSummaryTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, unit string) (int64, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	var stored, storedReason string
	var version int64
	err := tx.QueryRow(ctx, `
		SELECT audience, coalesce(audience_reason, ''), version FROM activity a
		 WHERE a.id = $1 AND `+chatSummarySourceSQL()+` AND a.kind = 'note'
		   AND a.audience_reason IS DISTINCT FROM $2 AND a.archived_at IS NULL AND a.restricted_at IS NULL FOR NO KEY UPDATE`,
		id, auth.RecapHeldReason).Scan(&stored, &storedReason, &version)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("activities: reading the recap to hold: %w", err)
	}
	before := map[string]any{auditFieldAudience: stored, auditFieldAudienceReason: storedReason}
	after := map[string]any{auditFieldAudience: audienceSelected, auditFieldAudienceReason: auth.RecapHeldReason}
	held, err := moveRecapAudienceTx(ctx, tx, id, version, after)
	if err != nil {
		return 0, err
	}
	changedBefore, changedAfter := storekit.ChangedColumns(before, after)
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "hold", "activity", id.UUID, changedBefore, changedAfter, map[string]any{
		"held_by_extension": unit, "prior_audience": stored, "prior_audience_reason": storedReason,
	})
	if err != nil {
		return 0, err
	}
	return held, emitRecapAudienceEventTx(ctx, tx, auditID, id, audienceSelected)
}

// ReleaseHeldChatSummary opens a held recap to the audience it had before the
// hold. Only a signed-in member who may change capture settings does it, never
// an agent. A recap that is not held answers not found, so a repeat writes nothing.
func (s *Store) ReleaseHeldChatSummary(ctx context.Context, id ids.ActivityID) error {
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	if err := auth.Require(ctx, "capture_settings", principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var stored string
		var version int64
		err := tx.QueryRow(ctx, `
			SELECT audience, version FROM activity a
			 WHERE a.id = $1 AND a.audience_reason = $2 AND a.archived_at IS NULL AND a.restricted_at IS NULL
			   FOR NO KEY UPDATE`, id, auth.RecapHeldReason).Scan(&stored, &version)
		if err == pgx.ErrNoRows {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("activities: reading the held recap to release: %w", err)
		}
		prior, priorReason, err := priorRecapAudienceTx(ctx, tx, id)
		if err != nil {
			return err
		}
		before := map[string]any{auditFieldAudience: stored, auditFieldAudienceReason: auth.RecapHeldReason}
		after := map[string]any{auditFieldAudience: prior, auditFieldAudienceReason: priorReason}
		if _, err := moveRecapAudienceTx(ctx, tx, id, version, after); err != nil {
			return err
		}
		changedBefore, changedAfter := storekit.ChangedColumns(before, after)
		auditID, err := storekit.AuditWithEvidence(ctx, tx, "release", "activity", id.UUID, changedBefore, changedAfter, nil)
		if err != nil {
			return err
		}
		return emitRecapAudienceEventTx(ctx, tx, auditID, id, prior)
	})
}

// priorRecapAudienceTx reads the audience a recap had when its latest hold was
// written. With no such record it refuses, because guessing would widen access.
func priorRecapAudienceTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (audience, reason string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT coalesce(evidence->>'prior_audience', ''), coalesce(evidence->>'prior_audience_reason', '')
		  FROM audit_log WHERE entity_type = 'activity' AND entity_id = $1 AND action = 'hold'
		 ORDER BY occurred_at DESC, id DESC LIMIT 1`, id.UUID).Scan(&audience, &reason)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", "", fmt.Errorf("activities: reading the audience before the hold: %w", err)
	}
	if err != nil || audience == "" || (audience == audienceSelected && reason == auth.RecapHeldReason) {
		return "", "", fmt.Errorf("the held recap %s has no record of the audience it had before its hold: %w", id.UUID, apperrors.ErrConflict)
	}
	return audience, reason, nil
}

// moveRecapAudienceTx writes the audience and reason of a recap the caller has
// locked and read at version, and answers the version it then has.
func moveRecapAudienceTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, version int64, after map[string]any) (int64, error) {
	var now int64
	err := tx.QueryRow(ctx, `
		UPDATE activity SET audience = $2, audience_reason = NULLIF($3, '')
		 WHERE id = $1 AND version = $4 AND archived_at IS NULL RETURNING version`,
		id, after[auditFieldAudience], after[auditFieldAudienceReason], version).Scan(&now)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperrors.ErrConflict
	}
	if err != nil {
		return 0, fmt.Errorf("activities: moving a recap to %v: %w", after[auditFieldAudience], err)
	}
	return now, nil
}

func emitRecapAudienceEventTx(ctx context.Context, tx pgx.Tx, auditID ids.UUID, id ids.ActivityID, to string) error {
	audience := eventsapi.PublicEventActivityChangedFieldsAudience(to)
	return storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{Audience: &audience},
	})
}

// HeldChatSummary is what the release list says of a held recap: the channel it
// came from and when its latest hold was written. It never shows its title or text.
type HeldChatSummary struct {
	ID          ids.UUID
	Provider    string
	ChannelName string
	HeldAt      time.Time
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
			SELECT a.id, coalesce(a.raw->>'provider', ''), coalesce(a.raw->>'channel_name', ''), coalesce(h.occurred_at, a.updated_at)
			  FROM activity a
			  LEFT JOIN LATERAL (SELECT occurred_at FROM audit_log
			        WHERE entity_type = 'activity' AND entity_id = a.id AND action = 'hold'
			        ORDER BY occurred_at DESC, id DESC LIMIT 1) h ON true
			 WHERE a.audience = 'selected' AND a.audience_reason = $1 AND a.archived_at IS NULL AND a.restricted_at IS NULL
			 ORDER BY coalesce(h.occurred_at, a.updated_at) DESC, a.id DESC`, auth.RecapHeldReason)
		if err != nil {
			return fmt.Errorf("activities: listing held recaps: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (HeldChatSummary, error) {
			var h HeldChatSummary
			return h, row.Scan(&h.ID, &h.Provider, &h.ChannelName, &h.HeldAt)
		})
		return err
	})
	return out, err
}
