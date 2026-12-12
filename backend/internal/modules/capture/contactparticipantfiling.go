// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// ContactParticipantFiling reuses capture's filing policy after a contact resolves.
// The caller holds the activity locks and audits the links it returns.
type ContactParticipantFiling struct{ Authority authz.Resolver }

// FileTx attaches eligible captured participants within the contact transaction.
func (f ContactParticipantFiling) FileTx(ctx context.Context, tx pgx.Tx, held []ids.UUID, contact ids.ContactID) ([]ids.UUID, error) {
	var linked []ids.UUID
	for _, id := range held {
		changed, err := f.file(ctx, tx, ids.From[ids.ActivityKind](id), contact)
		if err != nil {
			return nil, err
		}
		if changed {
			linked = append(linked, id)
		}
	}
	return linked, nil
}

func (f ContactParticipantFiling) file(ctx context.Context, tx pgx.Tx, activity ids.ActivityID, contact ids.ContactID) (bool, error) {
	var capturedBy string
	var filed int
	err := tx.QueryRow(ctx, `SELECT a.captured_by,
        (SELECT count(*) FROM activity_link l WHERE l.activity_id = a.id)
        FROM activity a WHERE a.id = @activity AND a.kind = 'email'
          AND a.captured_by LIKE 'connector:%' AND a.archived_at IS NULL AND a.restricted_at IS NULL
          AND a.audience_reason IS DISTINCT FROM 'no_record'
          AND NOT EXISTS (SELECT 1 FROM capture_trace t
              WHERE t.source_system = a.source_system AND t.source_id = a.source_id
                AND t.stage = 'tier_ladder' AND t.outcome = 'suppressed')`,
		pgx.NamedArgs{capturedActivityObject: activity}).Scan(&capturedBy, &filed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("capture: reading resolved contact mail: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT user_id FROM capture_import
        WHERE activity_id = @activity AND user_id IS NOT NULL ORDER BY user_id`, pgx.NamedArgs{capturedActivityObject: activity})
	if err != nil {
		return false, fmt.Errorf("capture: reading importing mailboxes: %w", err)
	}
	seats, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return false, fmt.Errorf("capture: reading importing mailboxes: %w", err)
	}
	for _, seat := range seats {
		acting, err := connectorActing(ctx, f.Authority, strings.TrimPrefix(capturedBy, "connector:"), ids.From[ids.UserKind](seat))
		if errors.Is(err, apperrors.ErrNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		count, err := fileUnderParticipants(tx, activity, participantFiling{
			decider: acting, budget: max(maxDerivedMeetingLinks-filed, 0),
			wants: func(record participantRecord) bool {
				return record.entity == datasource.EntityContact && record.id == contact.UUID
			},
			write: insertParticipantLink(ctx, tx, activity),
		})
		if err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}
