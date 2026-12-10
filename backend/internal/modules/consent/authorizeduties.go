// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// stagedDuties is what the staging set says about the advertising footer of
// the body that was composed against it.
type stagedDuties struct {
	claimed  commsauthz.Category
	owed     bool
	recorded bool
}

// stagedAdvertisingDuties reads the newest staging set of a delivery. A body
// under a marketing claim always carries the footer; under any other claim it
// carries it exactly when that set owed it (DecisionSet.OwesAdvertisingDuties).
func stagedAdvertisingDuties(ctx context.Context, tx pgx.Tx, deliveryID ids.UUID) (stagedDuties, error) {
	rows, err := tx.Query(ctx, `
		SELECT coalesce(subject_kind, ''), coalesce(requested_category, ''), resolved_category,
		       verdict, coalesce(reason_code, ''), coalesce(mode, '')
		  FROM communication_decision
		 WHERE delivery_id = $1 AND phase = 'staging'
		   AND decision_set_id = (
		       SELECT decision_set_id FROM communication_decision
		        WHERE delivery_id = $1 AND phase = 'staging'
		        ORDER BY decided_at DESC, decision_set_id DESC
		        LIMIT 1)`, deliveryID)
	if err != nil {
		return stagedDuties{}, fmt.Errorf("consent: read the footer this delivery was staged with: %w", err)
	}
	defer rows.Close()
	var set commsauthz.DecisionSet
	var out stagedDuties
	for rows.Next() {
		var d commsauthz.Decision
		var requested, resolved, verdict, mode string
		if err := rows.Scan(&d.SubjectKind, &requested, &resolved, &verdict, &d.ReasonCode, &mode); err != nil {
			return stagedDuties{}, fmt.Errorf("consent: read the footer this delivery was staged with: %w", err)
		}
		d.Requested, d.Resolved = commsauthz.Category(requested), commsauthz.Category(resolved)
		d.Verdict, d.Mode = commsauthz.Verdict(verdict), commsauthz.Mode(mode)
		out.claimed, out.recorded = d.Requested, true
		set.Decisions = append(set.Decisions, d)
	}
	if err := rows.Err(); err != nil {
		return stagedDuties{}, fmt.Errorf("consent: read the footer this delivery was staged with: %w", err)
	}
	out.owed = set.OwesAdvertisingDuties(out.claimed)
	return out, nil
}

// errFooterOwedSinceStaging names a transmit refusal no recorded decision can
// answer: the body must be composed again with the footer.
var errFooterOwedSinceStaging = errors.New("a recipient now receives this message as marketing, " +
	"but it was composed without the unsubscribe footer; compose it again to send it")

// footerOwedSinceStaging reports whether the recipients as decided now owe the
// advertising footer that the staged body was composed without.
func footerOwedSinceStaging(ctx context.Context, tx pgx.Tx, deliveryID ids.UUID, now commsauthz.DecisionSet) (bool, error) {
	staged, err := stagedAdvertisingDuties(ctx, tx, deliveryID)
	if err != nil || !staged.recorded || staged.claimed == commsauthz.CategoryMarketing || staged.owed {
		return false, err
	}
	return now.OwesAdvertisingDuties(staged.claimed), nil
}
