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

// A restore is audited per thread, on one of its messages, so it covers all mail
// stored by then. Mail created in this transaction is still arriving.
var hideJoinedMailSQL = `UPDATE activity n SET hidden_at = h.hidden_at, hidden_by = NULL
	  FROM (SELECT k.key, min(s.hidden_at) AS hidden_at,
	               (SELECT max(r.occurred_at) FROM activity f
	                  JOIN audit_log r ON r.entity_type = 'activity' AND r.entity_id = f.id
	                 WHERE f.thread_key = k.key AND r.action = 'restore' AND r.evidence->>'hidden' = 'false') AS restored_at
	          FROM unnest(@keys::text[]) AS k(key)
	          JOIN activity s ON s.thread_key = ANY(@keys::text[]) AND s.thread_key <> k.key
	         WHERE s.kind = 'email' AND s.hidden_at IS NOT NULL
	           AND (s.hidden_by = @seat OR ` + mailOwnerSQL("s", "@seat") + `)
	         GROUP BY k.key) h
	 WHERE n.thread_key = h.key AND n.kind = 'email' AND n.archived_at IS NULL AND n.hidden_at IS NULL
	   AND n.created_at <> now() AND (h.restored_at IS NULL OR n.created_at > h.restored_at)
	   AND ` + mailOwnerSQL("n", "@seat") + `
	RETURNING n.thread_key, n.id`

// HideJoinedMailTx hides the seat's stored mail that joins a thread it hid. It
// runs before the merge, while the thread keys still tell the sides apart.
func HideJoinedMailTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, keys []string, into string) error {
	first, count, err := scanChanged(ctx, tx, hideJoinedMailSQL, []any{pgx.NamedArgs{"keys": keys, "seat": seat}})
	if err != nil {
		return fmt.Errorf("activities: hiding the mail that joins a hidden thread: %w", err)
	}
	for key, id := range first {
		evidence := map[string]any{"thread_key": key, "merged_into": into, "messages": count[key], "hidden": true}
		if _, err := storekit.AuditEventWithEvidence(ctx, tx, auditUpdate, linkEntityActivity, id,
			map[string]any{"hidden": true}, evidence); err != nil {
			return fmt.Errorf("activities: auditing the mail that joins a hidden thread: %w", err)
		}
	}
	return nil
}
