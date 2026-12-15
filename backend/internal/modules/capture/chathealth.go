// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ChatHealth separates receipt from filing so accepted events are not mistaken for delivered History.
type ChatHealth struct {
	CaptureEnabled  bool
	LastReceivedAt  *time.Time
	LastProcessedAt *time.Time
	LastErrorClass  *string
	// FailedEvents reports work that failed since capture last resumed: what
	// Retry failed events replays. A class alone cannot say so, because a
	// refused credential outranks the failed work and an error its job still
	// retries has none.
	FailedEvents bool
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
		&h.CaptureEnabled, &h.LastReceivedAt, &h.LastProcessedAt, &h.LastErrorClass, &h.FailedEvents,
		&h.RefusedDeliveries, &h.RefusedSince, &h.LastRefusedAt,
		&h.FailedMediaDownloads, &h.FailedMediaSince, &h.LastFailedMedia,
	}
}

var chatHealthColumns = `, capture_enabled,
 (SELECT last_delivery_at FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 (SELECT last_success_at FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 CASE WHEN ` + chatErrorNeedsAdminSQL(seatErrorClassSQL) + ` THEN ` + seatErrorClassSQL + `
 WHEN ` + retainedChatWorkSQL + ` THEN 'retained_events' WHEN ` + pendingChatWorkSQL + ` THEN ` + seatErrorClassSQL + ` END,
 ` + retainedChatWorkSQL + `,
 coalesce((SELECT refused_deliveries FROM capture_sync_state WHERE connection_id = channel_connection.seat_id), 0),
 (SELECT refused_since FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 (SELECT last_refused_at FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 coalesce((SELECT failed_media_downloads FROM capture_sync_state WHERE connection_id = channel_connection.seat_id), 0),
 (SELECT failed_media_since FROM capture_sync_state WHERE connection_id = channel_connection.seat_id),
 (SELECT last_failed_media_activity_id FROM capture_sync_state WHERE connection_id = channel_connection.seat_id)`

const seatErrorClassSQL = `(SELECT last_error_class FROM capture_sync_state WHERE connection_id = channel_connection.seat_id)`

// credentialChatConcerns are the failures only an admin ends, a refused
// credential or permission, each with the System health concern it counts
// under. The work's own job retries every other failure, and once its tries
// run out the failed work is the fault to report.
var credentialChatConcerns = map[errorClass]string{
	classAuth:      MessagingTokenRefused,
	classForbidden: MessagingPermissionMissing,
}

// CredentialChatClasses lists the classes of credentialChatConcerns, sorted, for
// the browser's mirror of them to be checked against.
func CredentialChatClasses() []string {
	out := make([]string, 0, len(credentialChatConcerns))
	for c := range credentialChatConcerns {
		out = append(out, string(c))
	}
	slices.Sort(out)
	return out
}

// chatErrorNeedsAdminSQL holds when class names a fault an admin fixes.
func chatErrorNeedsAdminSQL(class string) string {
	return class + ` IN ('` + strings.Join(CredentialChatClasses(), `', '`) + `')`
}

// retainedChatWorkSQL reports work of a channel_connection row that failed
// since its capture last resumed: what Retry failed events replays. A bot's own
// work leaves out its linked business accounts', which each count on their row.
// A question counts once its own retries ran out; one sent in doubt keeps its
// claim, and Retry never sends it again.
var retainedChatWorkSQL = chatWorkSQL(` = 'discarded'`, `>= `+strconv.Itoa(clarifyMaxAttempts))

// pendingChatWorkSQL reports work of the same row that its own job or question
// still retries. A failure recorded on the seat means something only while it
// holds: once the job is gone or capture resumed, nothing retries it.
var pendingChatWorkSQL = chatWorkSQL(` IN ('available', 'pending', 'retryable', 'running', 'scheduled')`,
	`BETWEEN 1 AND `+strconv.Itoa(clarifyMaxAttempts-1))

// failedQuestionSQL holds while a question of the same row to a colleague has
// failed and is not sent yet, retried or retained.
var failedQuestionSQL = chatQuestionSQL(`>= 1`)

// chatWorkSQL matches the row's ingest jobs in jobState and its questions to
// colleagues whose sends so far meet askAttempts, both since capture resumed.
func chatWorkSQL(jobState, askAttempts string) string {
	return `(EXISTS (
 SELECT 1 FROM river_job j JOIN raw_capture r ON r.id=(j.args->>'raw_capture_id')::uuid
 WHERE j.state` + jobState + ` AND r.chat_capture_epoch IS NOT DISTINCT FROM channel_connection.capture_resumed_at
 AND j.kind=CASE WHEN channel_connection.provider='telegram_business' THEN 'telegram_ingest' ELSE channel_connection.provider || '_ingest' END
 AND j.args->>'connection_id'=coalesce(channel_connection.parent_connection_id, channel_connection.id)::text
 AND (channel_connection.provider<>'telegram_business' OR j.args->>'business_link_id'=channel_connection.id::text)
 AND (channel_connection.provider<>'` + ProviderTelegram + `' OR coalesce(j.args->>'business_link_id', '')='')
 ) OR ` + chatQuestionSQL(askAttempts) + `)`
}

func chatQuestionSQL(askAttempts string) string {
	return `EXISTS (
 SELECT 1 FROM raw_capture r JOIN activity a ON a.raw_capture_id=r.id
 WHERE r.held_connection=channel_connection.id AND r.ask_attempts ` + askAttempts + `
 AND r.ask_sent_at IS NULL AND r.ask_claimed_at IS NULL
 AND ` + auth.ActivityAvailableClause("a") + ` AND ` + pendingforward.Predicate("a") + `
 )`
}

// ChatEcho is the newest reply staff wrote in the provider's own app that the
// provider sent back and the account filed. It proves the provider sends them.
type ChatEcho struct {
	// LastEchoAt is when that reply was sent. Nil until one is filed.
	LastEchoAt *time.Time
}

func (h *ChatHealth) chatHealth() *ChatHealth { return h }

// hideUnseenFailedMedia keeps an account's last message that lost a file only
// for a caller who may read that message, as the link opens it. Discovery is
// too weak: a held message with no links is discoverable by every admin. The
// content clause checks scope and audience, not the activity read grant, so
// that grant is checked first. The counts stay either way.
func hideUnseenFailedMedia(ctx context.Context, tx pgx.Tx, healths ...*ChatHealth) error {
	var named []ids.UUID
	for _, h := range healths {
		if h.LastFailedMedia != nil {
			named = append(named, *h.LastFailedMedia)
		}
	}
	if len(named) == 0 {
		return nil
	}
	if !auth.Allows(ctx, "activity", principal.ActionRead) {
		for _, h := range healths {
			h.LastFailedMedia = nil
		}
		return nil
	}
	var args []any
	arg := func(v any) int {
		args = append(args, v)
		return len(args)
	}
	namedAt := arg(named)
	readable, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT a.id FROM activity a WHERE a.id = ANY($`+strconv.Itoa(namedAt)+`::uuid[]) AND `+readable, args...)
	if err != nil {
		return fmt.Errorf("capture: reading which failed-download messages the caller may see: %w", err)
	}
	visible, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return fmt.Errorf("capture: reading which failed-download messages the caller may see: %w", err)
	}
	for _, h := range healths {
		if h.LastFailedMedia != nil && !slices.Contains(visible, *h.LastFailedMedia) {
			h.LastFailedMedia = nil
		}
	}
	return nil
}

// chatEchoColumn reads ChatEcho after chatHealthColumns.
const chatEchoColumn = `,
 (SELECT last_echo_at FROM capture_sync_state WHERE connection_id = channel_connection.seat_id)`

// recordChatEchoTx keeps the send time of a reply the capture just filed into
// a company account's customer chat. Only the capture sink files there.
// A reply sent from Margince is already filed, so its copy replays onto it and
// never reaches here. A reply filed late never moves the time back.
func recordChatEchoTx(ctx context.Context, tx pgx.Tx, fields ActivityFields) error {
	if fields.businessChatLink.IsZero() || fields.Direction != connector.DirectionOutbound {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, last_echo_at)
 SELECT seat_id, @at FROM channel_connection WHERE id=@id AND seat_id IS NOT NULL AND archived_at IS NULL
 ON CONFLICT (connection_id) DO UPDATE SET last_echo_at=greatest(capture_sync_state.last_echo_at, EXCLUDED.last_echo_at)`,
		pgx.NamedArgs{"id": fields.businessChatLink, "at": fields.OccurredAt})
	if err != nil {
		return fmt.Errorf("capture: keeping when an app reply was filed: %w", err)
	}
	return nil
}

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

// recordChatDownloadsTx counts the failed downloads of a chat message the
// capture just filed on its account's one state row, and names the message. A
// message that kept every file sets the count back to zero, as the cause has
// passed. One whose files a bound refused proves neither and writes nothing.
// A replay files nothing, so a message counts once.
func recordChatDownloadsTx(ctx context.Context, tx pgx.Tx, fields ActivityFields, message ids.UUID) error {
	downloads, connection := fields.downloads, fields.through.connection
	if downloads == nil || connection.IsZero() || (downloads.Failed == 0 && !downloads.AllKept) {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, failed_media_downloads, failed_media_since, last_failed_media_activity_id)
 SELECT seat_id, @failed::int, CASE WHEN @failed::int > 0 THEN now() END, CASE WHEN @failed::int > 0 THEN @message::uuid END
 FROM channel_connection WHERE id=@id AND seat_id IS NOT NULL AND archived_at IS NULL
 ON CONFLICT (connection_id) DO UPDATE SET
 failed_media_downloads=CASE WHEN @failed::int > 0 THEN least(capture_sync_state.failed_media_downloads, 2147483647 - @failed::int) + @failed::int ELSE 0 END,
 failed_media_since=CASE WHEN @failed::int > 0 THEN coalesce(capture_sync_state.failed_media_since, now()) END,
 last_failed_media_activity_id=coalesce(EXCLUDED.last_failed_media_activity_id, capture_sync_state.last_failed_media_activity_id)`,
		pgx.NamedArgs{"id": connection, "failed": downloads.Failed, "message": message})
	if err != nil {
		return fmt.Errorf("capture: counting a message's failed downloads: %w", err)
	}
	return nil
}

// RecordChatResultTx retains the last successful filing while failures remain
// visible. A filing that waits for another writer is neither, so it records nothing.
// A success ends a refused permission unless a question of the row still fails
// on it, because filing proves nothing about messaging a colleague.
func RecordChatResultTx(ctx context.Context, tx pgx.Tx, connection ids.UUID, failure error) error {
	if waitsForAnotherWriter(failure) {
		return nil
	}
	// The link is locked before its seat's sync state, the order approval takes.
	if errors.Is(failure, connector.ErrAuthRejected) {
		if err := markChatCredentialRejectedTx(ctx, tx, connection); err != nil {
			return err
		}
	}
	var class *string
	if failure != nil {
		value := string(classifySyncError(failure))
		class = &value
	}
	_, err := tx.Exec(ctx, `WITH link AS (
 SELECT seat_id, `+failedQuestionSQL+` AS question_failing
 FROM channel_connection WHERE id=@id AND seat_id IS NOT NULL AND archived_at IS NULL)
INSERT INTO capture_sync_state (connection_id, last_success_at, last_synced_at, last_error_class, failing_since)
 SELECT seat_id, CASE WHEN @class::text IS NULL THEN now() END, now(), @class,
        CASE WHEN @class::text IS NOT NULL THEN now() END
 FROM link
 ON CONFLICT (connection_id) DO UPDATE SET
 last_synced_at=EXCLUDED.last_synced_at,
 last_success_at=coalesce(EXCLUDED.last_success_at, capture_sync_state.last_success_at),
 last_error_class=CASE WHEN EXCLUDED.last_error_class IS NULL AND capture_sync_state.last_error_class IS NOT DISTINCT FROM 'forbidden' AND (SELECT question_failing FROM link)
 THEN capture_sync_state.last_error_class ELSE EXCLUDED.last_error_class END,
 failing_since=CASE WHEN EXCLUDED.last_error_class IS NULL AND NOT (capture_sync_state.last_error_class IS NOT DISTINCT FROM 'forbidden' AND (SELECT question_failing FROM link))
 THEN NULL ELSE coalesce(capture_sync_state.failing_since, EXCLUDED.failing_since) END`,
		pgx.NamedArgs{"id": connection, "class": class})
	return err
}

// forgetCredentialFailureTx clears classes from the seats that read through
// connection, its own and its business links', once the provider took the
// credential. A refused permission stays while a question of its row still
// fails, as it does after a success in RecordChatResultTx.
func forgetCredentialFailureTx(ctx context.Context, tx pgx.Tx, connection ids.UUID, classes ...errorClass) error {
	return forgetCredentialFailureAtTx(ctx, tx, connection, nil, classes...)
}

// forgetCredentialFailureAtTx is forgetCredentialFailureTx for a check that read
// the credential at version: a credential replaced since then keeps its verdict.
func forgetCredentialFailureAtTx(ctx context.Context, tx pgx.Tx, connection ids.UUID, version *int64, classes ...errorClass) error {
	names := make([]string, len(classes))
	for i, class := range classes {
		names[i] = string(class)
	}
	_, err := tx.Exec(ctx, `UPDATE capture_sync_state SET last_error_class=NULL, failing_since=NULL
 FROM channel_connection
 WHERE capture_sync_state.connection_id = channel_connection.seat_id
 AND (channel_connection.id=@id OR channel_connection.parent_connection_id=@id) AND channel_connection.archived_at IS NULL
 AND capture_sync_state.last_error_class = ANY(@classes)
 AND (capture_sync_state.last_error_class <> '`+string(classForbidden)+`' OR NOT `+failedQuestionSQL+`)
 AND (@version::bigint IS NULL OR EXISTS (SELECT 1 FROM channel_connection checked WHERE checked.id=@id AND checked.version=@version))`,
		pgx.NamedArgs{"id": connection, "classes": names, sqlArgVersion: version})
	if err != nil {
		return fmt.Errorf("capture: clearing the refused credential of channel connection %s: %w", connection, err)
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
