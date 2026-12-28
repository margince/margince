// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// colleagueLeadFilingReason is the evidence every colleague-lead unlink records.
const colleagueLeadFilingReason = "colleague_address_lead"

// colleagueLeadFilingsSQL lists the meetings and mail filed under the lead
// whose participants include the lead's own address. Only those were filed
// because of the address.
var colleagueLeadFilingsSQL = `
	SELECT a.id FROM activity_link l
	  JOIN lead ld ON ld.id = l.lead_id
	  JOIN activity a ON a.id = l.activity_id
	 WHERE l.lead_id = $1 AND a.kind IN ('meeting', 'email') AND a.archived_at IS NULL
	   AND EXISTS (SELECT 1 FROM activity_participant ap
	                WHERE ap.activity_id = a.id AND ap.address IS NOT NULL
	                  AND ` + storekit.LeadEmailMatchClause("ld", "ap.address") + `)
	 ORDER BY a.id`

// RetractColleagueLeadFilingsTx takes the machine-made links off a lead whose
// address is a colleague's. Those are the meetings and mail filed by that
// address, and the tasks read out of them. A link a user made stays.
// Each removal writes an audit row naming the lead and the activity, so it can
// be put back. It answers how many links came off.
func RetractColleagueLeadFilingsTx(ctx context.Context, tx pgx.Tx, lead ids.UUID) (int, error) {
	evidence := map[string]any{evidenceReason: colleagueLeadFilingReason}
	filed, err := activityIDs(ctx, tx, colleagueLeadFilingsSQL, lead)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, id := range filed {
		taken, err := RetractMachineLeadTx(ctx, tx, id, lead, evidence)
		if err != nil {
			return 0, err
		}
		if taken {
			removed++
		}
	}
	if len(filed) == 0 {
		return removed, nil
	}
	tasks, err := activityIDs(ctx, tx, `
		SELECT t.id FROM activity t
		  JOIN activity_link l ON l.activity_id = t.id AND l.lead_id = $1
		 WHERE t.kind = 'task' AND t.archived_at IS NULL AND t.source_activity_id = ANY($2)
		 ORDER BY t.id`, lead, uuids(filed))
	if err != nil {
		return 0, err
	}
	for _, id := range tasks {
		taken, err := RetractMachineLeadTx(ctx, tx, id, lead, evidence)
		if err != nil {
			return 0, err
		}
		if taken {
			removed++
		}
	}
	return removed, nil
}

func activityIDs(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]ids.ActivityID, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading what a colleague's lead was filed with: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("activities: reading what a colleague's lead was filed with: %w", err)
	}
	out := make([]ids.ActivityID, len(found))
	for i, id := range found {
		out[i] = ids.From[ids.ActivityKind](id)
	}
	return out, nil
}
