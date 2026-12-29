// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Retiring a lead: the one path that enforces "disqualified ⇒ archived".
//
// Split from lead.go for size, along the seam that was already there — that
// file creates, reads and lists leads, and this one closes them.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/recordarchive"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

const leadMemberships = "entity_type = 'lead' AND entity_id = @record"

// DisqualifyLeadInput is why the lead is closed. Fields are optional on
// the wire so the governed agent path still works; the UI always sends a
// reason. Disqualifying is the one path enforcing "disqualified ⇒ archived"
// (DELETE /leads/{id} in the contract).
type DisqualifyLeadInput struct {
	DormantVersion *int64    `json:"dormant_version,omitempty"`
	ReasonID       *ids.UUID `json:"reason_id"`
	Note           *string   `json:"note"`
}

// ensureDisqualifyReasonIfNamed checks a reason the caller supplied and stands
// down for one they did not: the field is optional, and an absent reason is a
// disqualification nobody explained rather than one naming a retired code.
func ensureDisqualifyReasonIfNamed(ctx context.Context, tx pgx.Tx, reasonID *ids.UUID) error {
	if reasonID == nil {
		return nil
	}
	return ensureActiveDisqualifyReason(ctx, tx, *reasonID)
}

// DisqualifyLead retires a lead in place: the status, the reason and the
// archive instant, with the row surviving so it stays fetchable by id.
//
// An optional precondition refuses the write when a human has touched the lead
// since a caller-named instant; untouchedguard.go says why it is asked inside
// this transaction.
func (s *Store) DisqualifyLead(
	ctx context.Context, id ids.LeadID, in DisqualifyLeadInput, opts ...WriteOption,
) (commonapi.Lead, error) {
	options := collectWriteOptions(opts)
	if err := auth.Require(ctx, entityLead, principal.ActionDelete); err != nil {
		return commonapi.Lead{}, err
	}
	return s.leadWrite(ctx, id,
		func(tx pgx.Tx, active []fieldcatalog.Column) (commonapi.Lead, error) {
			var out commonapi.Lead
			// A retired lead answers itself and writes nothing, before any
			// version check: a retry carries the version the first one moved past.
			// The lock first, so an overlapping disqualify reads this one's commit.
			if _, err := storekit.LockRow(ctx, tx, entityLead, id.UUID, storekit.IncludeArchived); err != nil {
				return out, err
			}
			if archived, err := auth.ArchivedAlready(ctx, tx, entityLead, id.UUID); err != nil || archived {
				if err != nil {
					return out, err
				}
				if in.DormantVersion != nil {
					return out, apperrors.ErrVersionSkew
				}
				return readLead(ctx, tx, id, storekit.IncludeArchived, active)
			}
			current, err := readDisqualifiableLead(ctx, tx, id, in, options, active)
			if err != nil {
				return out, err
			}
			setBy, err := statusSetByFor(ctx)
			if err != nil {
				return out, err
			}
			if _, err := tx.Exec(ctx,
				`UPDATE lead SET status = 'disqualified', status_set_by = $4, archived_at = now(), disqualify_reason_id = $2, disqualify_note = $3,
					source_id = CASE WHEN $5 THEN NULL ELSE source_id END, `+
					firstResponseSet+` WHERE id = $1 AND archived_at IS NULL`,
				id, in.ReasonID, in.Note, setBy, options.releaseSourceKey); err != nil {
				return out, err
			}
			// A retired record carries no tags, the same rule the company and contact
			// archive paths hold. It matters here because an import files what it
			// creates under one word: an undone run archives the lead, and a lead
			// left tagged still answers a filter for the batch that was reversed.
			var dropped storekit.ArchiveCascade
			if err := recordarchive.DropTags(ctx, tx, &dropped, leadMemberships, id.UUID); err != nil {
				return out, fmt.Errorf("drop the lead's tags: %w", err)
			}
			// The lead leaves its Shortlists as any archived record does, and each
			// removal is logged on the list.
			if err := recordarchive.DropMemberships(ctx, tx, &dropped, leadMemberships, id.UUID); err != nil {
				return out, fmt.Errorf("drop the lead's list memberships: %w", err)
			}
			patch := disqualifyLeadPatch(current, in)
			after := patch.After()
			if options.releaseSourceKey {
				after["source_id"] = nil
			}
			auditID, err := storekit.AuditWithEvidence(ctx, tx, "archive", entityLead, id.UUID,
				patch.Before(), after, dropped.Evidence())
			if err != nil {
				return out, err
			}
			if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventLeadDisqualified{}); err != nil {
				return out, err
			}
			return readLead(ctx, tx, id, storekit.IncludeArchived, active)
		})
}
