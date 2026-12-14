// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// leadLeftWithOutcome says the recorded answer closed or promoted its lead.
func leadLeftWithOutcome(body string) bool {
	status, err := stringAt(body, "lead.status")
	return err == nil && (status == string(crmcontracts.LeadStatusDisqualified) || status == string(crmcontracts.LeadStatusPromoted))
}

// anonymizedLeadName is the name an erasure or a retention sweep leaves on a lead row.
const anonymizedLeadName = "Anonymized Lead"

// ensureLeadStillAsClosed lets a replay name the lead its outcome archived, but only
// while the lead is still as that outcome left it. A reopened and closed lead, an
// anonymized lead and a lead under legal hold are refused as not found.
func ensureLeadStillAsClosed(ctx context.Context, tx pgx.Tx, id ids.UUID, body string) error {
	if err := auth.Require(ctx, "lead", principal.ActionRead); err != nil {
		return err
	}
	if err := auth.EnsureVisible(ctx, tx, "lead", id); err != nil {
		return err
	}
	status, err := stringAt(body, "lead.status")
	if err != nil {
		return err
	}
	closedAt, err := stringAt(body, "lead.archived_at")
	if err != nil {
		return err
	}
	recorded, err := time.Parse(time.RFC3339Nano, closedAt)
	if err != nil {
		return apperrors.ErrNotFound
	}
	var now string
	var archived *time.Time
	var anonymized, held bool
	if err := tx.QueryRow(ctx,
		`SELECT status, archived_at, full_name = $2, legal_hold FROM lead WHERE id = $1`, id, anonymizedLeadName,
	).Scan(&now, &archived, &anonymized, &held); err != nil {
		return apperrors.ErrNotFound
	}
	if now != status || archived == nil || anonymized || held || !archived.Truncate(time.Microsecond).Equal(recorded.Truncate(time.Microsecond)) {
		return apperrors.ErrNotFound
	}
	return nil
}
