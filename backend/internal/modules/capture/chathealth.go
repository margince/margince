// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ChatHealth separates receipt from filing so accepted events are not mistaken for delivered History.
type ChatHealth struct {
	CaptureEnabled  bool
	LastReceivedAt  *time.Time
	LastProcessedAt *time.Time
	LastErrorClass  *string
	// RefusedDeliveries counts deliveries naming the account that no saved secret
	// signed, since RefusedSince. A stored delivery sets it back to zero.
	RefusedDeliveries int
	RefusedSince      *time.Time
	LastRefusedAt     *time.Time
	// FailedMediaDownloads counts the files of filed messages that could not be
	// downloaded, since FailedMediaSince. A message whose files were all kept
	// sets it back to zero.
	FailedMediaDownloads int
	FailedMediaSince     *time.Time
	LastFailedMedia      *ids.UUID
}

// scanTargets lines up with chatHealthColumns, column for column.
func (h *ChatHealth) scanTargets() []any {
	return []any{
		&h.CaptureEnabled, &h.LastReceivedAt, &h.LastProcessedAt, &h.LastErrorClass,
		&h.RefusedDeliveries, &h.RefusedSince, &h.LastRefusedAt,
		&h.FailedMediaDownloads, &h.FailedMediaSince, &h.LastFailedMedia,
	}
}

var chatHealthColumns = `, capture_enabled,
 (SELECT last_delivery_at FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 (SELECT last_success_at FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 coalesce((SELECT last_error_class FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 CASE WHEN EXISTS (
 SELECT 1 FROM river_job j JOIN raw_capture r ON r.id=(j.args->>'raw_capture_id')::uuid
 WHERE j.state='discarded' AND r.chat_capture_epoch IS NOT DISTINCT FROM channel_connection.capture_resumed_at
 AND j.kind=CASE WHEN channel_connection.provider='telegram_business' THEN 'telegram_ingest' ELSE channel_connection.provider || '_ingest' END
 AND j.args->>'connection_id'=coalesce(channel_connection.parent_connection_id, channel_connection.id)::text
 AND (channel_connection.provider<>'telegram_business' OR j.args->>'business_link_id'=channel_connection.id::text)
 ) OR EXISTS (
 SELECT 1 FROM raw_capture r JOIN activity a ON a.raw_capture_id=r.id
 WHERE r.held_connection=channel_connection.id AND r.ask_attempts>0 AND r.ask_sent_at IS NULL
 AND ` + auth.ActivityAvailableClause("a") + ` AND ` + pendingforward.Predicate("a") + `
 ) THEN 'retained_events' END),
 coalesce((SELECT refused_deliveries FROM capture_sync_state WHERE connection_id = channel_connection.seat_id), 0),
 (SELECT refused_since FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 (SELECT last_refused_at FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 coalesce((SELECT failed_media_downloads FROM capture_sync_state WHERE connection_id = channel_connection.seat_id), 0),
 (SELECT failed_media_since FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 (SELECT last_failed_media_activity_id FROM capture_sync_state WHERE connection_id = channel_connection.seat_id)`

// RecordChatDeliveryTx records receipt independently of filing; queued work can still fail.
func RecordChatDeliveryTx(ctx context.Context, tx pgx.Tx, connection ids.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, last_delivery_at)
 SELECT seat_id, now() FROM channel_connection WHERE id=@id AND seat_id IS NOT NULL AND archived_at IS NULL
 ON CONFLICT (connection_id) DO UPDATE SET last_delivery_at=EXCLUDED.last_delivery_at,
 refused_deliveries=0, refused_since=NULL`, pgx.NamedArgs{"id": connection})
	return err
}

// ChatAccountKey is how a delivery names an account: the account id and the
// channel it sits under, such as a number and its business account.
type ChatAccountKey struct{ Account, Channel string }

// RecordChatRefusalsTx counts one delivery that no saved secret signed on each
// live account of provider that keys name. The body is not trusted, so only the
// count and its times are kept, on the one state row of the account's seat.
// Rows are written in seat order, so two refusals cannot deadlock. now() is when
// each transaction began, so overlapping refusals keep the earliest and latest.
func RecordChatRefusalsTx(ctx context.Context, tx pgx.Tx, provider string, keys []ChatAccountKey) error {
	accounts, channels := make([]string, len(keys)), make([]string, len(keys))
	for i, key := range keys {
		accounts[i], channels[i] = key.Account, key.Channel
	}
	_, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, refused_deliveries, refused_since, last_refused_at)
 SELECT seat_id, 1, now(), now() FROM channel_connection
 WHERE `+liveChatEndpointRow+` AND seat_id IS NOT NULL
 AND (account_id, channel_id) IN (SELECT * FROM unnest($4::text[], $5::text[]))
 ORDER BY seat_id
 ON CONFLICT (connection_id) DO UPDATE SET refused_deliveries=least(capture_sync_state.refused_deliveries, 2147483646)+1,
 refused_since=least(capture_sync_state.refused_since, EXCLUDED.refused_since),
 last_refused_at=greatest(capture_sync_state.last_refused_at, EXCLUDED.last_refused_at)`,
		provider, channelStatusConnected, channelStatusReauthRequired, accounts, channels)
	return err
}

// ChatMediaResult is what became of the files of one filed message: how many
// were kept, and how many could not be downloaded.
type ChatMediaResult struct {
	Kept, Failed int
	// Message is the activity the message was filed as, if any.
	Message ids.UUID
}

// RecordChatMediaTx counts a filed message's failed downloads on the account's
// one state row and names the message. A message whose files were all kept
// sets the count back to zero, as the cause has passed. A message with no
// files says nothing about downloads and writes nothing.
func RecordChatMediaTx(ctx context.Context, tx pgx.Tx, connection ids.UUID, result ChatMediaResult) error {
	if result.Kept == 0 && result.Failed == 0 {
		return nil
	}
	var message *ids.UUID
	if result.Failed > 0 && !result.Message.IsZero() {
		message = &result.Message
	}
	_, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, failed_media_downloads, failed_media_since, last_failed_media_activity_id)
 SELECT seat_id, @failed::int, CASE WHEN @failed::int > 0 THEN now() END, @message::uuid
 FROM channel_connection WHERE id=@id AND seat_id IS NOT NULL AND archived_at IS NULL
 ON CONFLICT (connection_id) DO UPDATE SET
 failed_media_downloads=CASE WHEN @failed::int > 0 THEN least(capture_sync_state.failed_media_downloads, 2147483647 - @failed::int) + @failed::int ELSE 0 END,
 failed_media_since=CASE WHEN @failed::int > 0 THEN coalesce(capture_sync_state.failed_media_since, now()) END,
 last_failed_media_activity_id=CASE WHEN @failed::int > 0 THEN EXCLUDED.last_failed_media_activity_id
 ELSE capture_sync_state.last_failed_media_activity_id END`,
		pgx.NamedArgs{"id": connection, "failed": result.Failed, "message": message})
	return err
}

// RecordChatResultTx retains the last successful filing while failures remain visible.
func RecordChatResultTx(ctx context.Context, tx pgx.Tx, connection ids.UUID, failure error) error {
	var class *string
	if failure != nil {
		value := string(classifySyncError(failure))
		class = &value
	}
	_, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, last_success_at, last_synced_at, last_error_class, failing_since)
 SELECT seat_id, CASE WHEN @class::text IS NULL THEN now() END, now(), @class,
        CASE WHEN @class::text IS NOT NULL THEN now() END
 FROM channel_connection WHERE id=@id AND seat_id IS NOT NULL AND archived_at IS NULL
 ON CONFLICT (connection_id) DO UPDATE SET
 last_synced_at=EXCLUDED.last_synced_at,
 last_success_at=coalesce(EXCLUDED.last_success_at, capture_sync_state.last_success_at),
 last_error_class=CASE WHEN EXCLUDED.last_error_class IS NULL AND capture_sync_state.last_error_class='forbidden'
 THEN capture_sync_state.last_error_class ELSE EXCLUDED.last_error_class END,
 failing_since=CASE WHEN EXCLUDED.last_error_class IS NULL AND capture_sync_state.last_error_class IS DISTINCT FROM 'forbidden' THEN NULL ELSE coalesce(capture_sync_state.failing_since, EXCLUDED.failing_since) END`,
		pgx.NamedArgs{"id": connection, "class": class})
	if err != nil {
		return err
	}
	if errors.Is(failure, connector.ErrAuthRejected) {
		return markChatCredentialRejectedTx(ctx, tx, connection)
	}
	return nil
}

func markChatCredentialRejectedTx(ctx context.Context, tx pgx.Tx, connection ids.UUID) error {
	var provider, status string
	err := tx.QueryRow(ctx, `SELECT provider, status FROM channel_connection WHERE id=@id AND archived_at IS NULL FOR UPDATE`, pgx.NamedArgs{"id": connection}).Scan(&provider, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || status == channelStatusReauthRequired {
		return err
	}
	// Zalo renewal decides whether its refresh grant is unusable. Telegram
	// credential health belongs to the parent bot poller.
	if provider != whatsapp.Provider {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE channel_connection SET status=@status WHERE id=@id`, pgx.NamedArgs{"id": connection, columnStatus: channelStatusReauthRequired}); err != nil {
		return err
	}
	return auditLifecycle(ctx, tx, "update", channelConnectionObject, connection,
		map[string]any{detailProvider: provider, columnStatus: status}, map[string]any{detailProvider: provider, columnStatus: channelStatusReauthRequired})
}
