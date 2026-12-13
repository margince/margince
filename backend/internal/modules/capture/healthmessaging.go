// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The messaging account concerns System health counts, most urgent first. An
// account counts once, under the first that holds. Each is fixed on the
// account's row under Integrations, by an admin.
const (
	MessagingTokenRefused      = "token_refused"
	MessagingStopped           = "stopped"
	MessagingDeliveriesRefused = "deliveries_refused"
	MessagingFilingFailed      = "filing_failed"
	MessagingAwaitingApproval  = "awaiting_approval"
	MessagingPollingStopped    = "polling_stopped"
)

// MessagingConcernKinds orders the concerns as System health lists them.
var MessagingConcernKinds = []string{
	MessagingTokenRefused, MessagingStopped, MessagingDeliveriesRefused,
	MessagingFilingFailed, MessagingAwaitingApproval, MessagingPollingStopped,
}

// messagingConcernSQL names the first concern of a channel_connection row, as
// its row on the Messaging accounts page shows it, or NULL for a healthy row.
var messagingConcernSQL = `CASE
 WHEN channel_connection.status = '` + channelStatusReauthRequired + `' THEN '` + MessagingTokenRefused + `'
 WHEN channel_connection.status = '` + channelStatusError + `' THEN '` + MessagingStopped + `'
 WHEN coalesce(sync.refused_deliveries, 0) > 0 THEN '` + MessagingDeliveriesRefused + `'
 WHEN sync.last_error_class IS NOT NULL OR ` + retainedChatWorkSQL + ` THEN '` + MessagingFilingFailed + `'
 WHEN channel_connection.status = '` + channelStatusPendingApproval + `' THEN '` + MessagingAwaitingApproval + `'
 WHEN channel_connection.provider = '` + ProviderTelegram + `' AND channel_connection.status = '` + channelStatusConnected + `'
  AND coalesce(channel_connection.last_polled_at, channel_connection.updated_at) < @stale_before THEN '` + MessagingPollingStopped + `'
 END`

// MessagingConcernsTx counts the live messaging accounts that wait for an
// admin, by concern. It reads account state only, never a message.
func MessagingConcernsTx(ctx context.Context, tx pgx.Tx, now time.Time) (map[string]int, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		return nil, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "job_health", principal.ActionRead); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT concern, count(*) FROM (
 SELECT `+messagingConcernSQL+` AS concern FROM channel_connection
 LEFT JOIN capture_sync_state sync ON sync.connection_id = channel_connection.seat_id
 WHERE channel_connection.archived_at IS NULL AND channel_connection.status <> '`+channelStatusDisconnected+`') accounts
 WHERE concern IS NOT NULL GROUP BY concern`,
		pgx.StrictNamedArgs{"stale_before": now.Add(-pollStoppedAfter)})
	if err != nil {
		return nil, fmt.Errorf("capture: reading messaging account health: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var concern string
		var n int
		if err := rows.Scan(&concern, &n); err != nil {
			return nil, fmt.Errorf("capture: reading messaging account health: %w", err)
		}
		counts[concern] = n
	}
	return counts, rows.Err()
}
