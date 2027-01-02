// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// MarkReviewDates sets ReviewAt on each open finding somebody deferred, in one
// read for the list. The caller has already scoped the findings.
func MarkReviewDates(ctx context.Context, tx pgx.Tx, found []Exception) error {
	if err := auth.Require(ctx, "forecast", principal.ActionRead); err != nil {
		return err
	}
	if len(found) == 0 {
		return nil
	}
	findings := make([]ids.UUID, 0, len(found))
	for _, e := range found {
		findings = append(findings, e.ID)
	}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (r.exception_id) r.exception_id, `+LiveRemindAtSQL("r", "$3")+`
		  FROM assurance_resolution r
		 WHERE r.exception_id = ANY($1) AND r.outcome = $2
		 ORDER BY r.exception_id, r.created_at DESC, r.id DESC`,
		findings, OutcomeRemindLater, MaxSuppressionDays())
	if err != nil {
		return fmt.Errorf("assurance: reading the review dates: %w", err)
	}
	defer rows.Close()
	dates := map[ids.UUID]time.Time{}
	for rows.Next() {
		var finding ids.UUID
		var at time.Time
		if err := rows.Scan(&finding, &at); err != nil {
			return fmt.Errorf("assurance: reading the review dates: %w", err)
		}
		dates[finding] = at
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("assurance: reading the review dates: %w", err)
	}
	for i := range found {
		if at, ok := dates[found[i].ID]; ok {
			found[i].ReviewAt = &at
		}
	}
	return nil
}
