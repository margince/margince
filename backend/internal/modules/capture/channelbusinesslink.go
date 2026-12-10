// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// AdmitTelegramUpdateTx is the poller's admission check for an update it is about
// to store. A message to the bot itself answers ("", true).
//
// A business_message answers true with its link's row id only when it names an
// approved link of this bot. Otherwise the caller stores nothing, not even the
// update, for an account no admin has accepted.
func AdmitTelegramUpdateTx(ctx context.Context, tx pgx.Tx, bot ids.UUID, update []byte) (string, *time.Time, bool, error) {
	delivery, isBusiness, err := telegram.BusinessDeliveryOf(update)
	connectionID, occurredAt := delivery.ConnectionID, delivery.At
	if err != nil {
		return "", nil, false, err
	}
	if !isBusiness {
		return "", nil, true, nil
	}
	if connectionID == "" {
		return "", nil, false, nil
	}
	var linkID ids.UUID
	var window ChatCaptureWindow
	err = tx.QueryRow(ctx, `
		SELECT id, capture_resumed_at FROM channel_connection
		 WHERE provider=@provider AND channel_id=@channel AND parent_connection_id=@bot
		   AND `+connectedChatAccount+` AND capture_enabled`,
		pgx.NamedArgs{sqlArgProvider: telegram.BusinessProvider, sqlArgChannel: connectionID, "bot": bot}).
		Scan(&linkID, &window.ResumedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if delivery.NewMessage {
			return "", nil, false, countHeldForApprovalTx(ctx, tx, bot, connectionID)
		}
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, fmt.Errorf("capture: resolving the business link of a message: %w", err)
	}
	if !window.Allows(occurredAt) {
		return "", nil, false, nil
	}
	if err := RecordChatDeliveryTx(ctx, tx, linkID); err != nil {
		return "", nil, false, err
	}
	return linkID.String(), window.ResumedAt, true, nil
}

// countHeldForApprovalTx counts a new message refused because its link waits for
// approval again, on the link's own seat. A link never approved has no seat and
// counts nothing. A counted wait always has its row, so a missing row or NULL
// is a wait from before the count, and stays unknown. The bot, then the link,
// is locked before the count, the order a disconnect takes. The poll writes
// the bot row later in this transaction.
func countHeldForApprovalTx(ctx context.Context, tx pgx.Tx, bot ids.UUID, connectionID string) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM channel_connection WHERE id=@bot FOR NO KEY UPDATE`, pgx.NamedArgs{"bot": bot}); err != nil {
		return fmt.Errorf("capture: locking the bot a held message came through: %w", err)
	}
	_, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, held_for_approval)
 SELECT seat_id, NULL FROM (SELECT seat_id FROM channel_connection
  WHERE provider=@provider AND channel_id=@channel AND parent_connection_id=@bot
    AND status=@status AND archived_at IS NULL AND seat_id IS NOT NULL FOR UPDATE) waiting
 ON CONFLICT (connection_id) DO UPDATE SET held_for_approval=capture_sync_state.held_for_approval
   + CASE WHEN capture_sync_state.held_for_approval < 2147483647 THEN 1 ELSE 0 END`,
		pgx.NamedArgs{sqlArgProvider: telegram.BusinessProvider, sqlArgChannel: connectionID, "bot": bot, columnStatus: channelStatusPendingApproval})
	if err != nil {
		return fmt.Errorf("capture: counting a message held for approval: %w", err)
	}
	return nil
}

// clearHeldForApprovalTx starts the count again, when a wait begins or ends.
func clearHeldForApprovalTx(ctx context.Context, tx pgx.Tx, seat ids.UUID) error {
	if _, err := tx.Exec(ctx, `INSERT INTO capture_sync_state (connection_id, held_for_approval) VALUES ($1, 0)
 ON CONFLICT (connection_id) DO UPDATE SET held_for_approval=0 WHERE capture_sync_state.held_for_approval IS DISTINCT FROM 0`, seat); err != nil {
		return fmt.Errorf("capture: clearing the messages held for approval: %w", err)
	}
	return nil
}

const connectedChatAccount = `status IN ('connected','reauth_required') AND seat_id IS NOT NULL AND archived_at IS NULL`

// chatLinkProviders are the providers whose approved account rows file a stored
// message through a seat.
var chatLinkProviders = `('` + strings.Join(chatSeatProviderNames, "','") + `')`

// ChatCaptureWindow is the delivery boundary after the most recent resume.
type ChatCaptureWindow struct {
	ResumedAt *time.Time
}

// Allows rejects delayed events from before capture resumed. Telegram deletion
// notices have no provider time. When a provider's time is coarser than
// the boundary, its timestamp must still prove the event is new.
func (w ChatCaptureWindow) Allows(at time.Time) bool {
	return w.ResumedAt == nil || at.IsZero() || !at.Before(*w.ResumedAt)
}

// LiveChatLink holds the connection's delivery window and the scope for filing.
type LiveChatLink struct {
	connector.ChatLink
	ChatCaptureWindow
}

// LockLiveChatLinkTx holds the connection FOR SHARE until the transaction ends,
// so a change in capture state cannot commit while an event files.
func LockLiveChatLinkTx(ctx context.Context, tx pgx.Tx, linkID ids.UUID) (LiveChatLink, bool, error) {
	var link LiveChatLink
	link.ConnectionID = linkID
	var ownership string
	var owner *ids.UUID
	err := tx.QueryRow(ctx, `
		SELECT account_id, ownership, owner_user_id, seat_id, capture_resumed_at FROM channel_connection
		 WHERE id=@id AND provider IN `+chatLinkProviders+`
		   AND `+connectedChatAccount+` AND capture_enabled FOR SHARE`,
		pgx.NamedArgs{"id": linkID}).
		Scan(&link.AccountID, &ownership, &owner, &link.SeatID, &link.ResumedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return LiveChatLink{}, false, nil
	}
	if err != nil {
		return LiveChatLink{}, false, fmt.Errorf("capture: reading the chat connection of a stored message: %w", err)
	}
	link.Ownership = connector.ChatOwnership(ownership)
	if owner != nil {
		link.OwnerUserID = *owner
	}
	return link, true, nil
}

// StoresOriginalTx reports whether this epoch admitted the named original.
func (w ChatCaptureWindow) StoresOriginalTx(ctx context.Context, tx pgx.Tx, provider, source string) (bool, error) {
	var kept bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM raw_capture WHERE source_system=@provider
	 AND source_id=@source AND chat_capture_epoch IS NOT DISTINCT FROM @epoch)`,
		pgx.NamedArgs{sqlArgProvider: provider, sqlArgSource: source, "epoch": w.ResumedAt}).Scan(&kept)
	return kept, err
}

func (w ChatCaptureWindow) allowsStored(ctx context.Context, tx pgx.Tx, rawID ids.UUID) (bool, error) {
	if w.ResumedAt == nil || rawID.IsZero() {
		return true, nil
	}
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM raw_capture WHERE id=@id AND chat_capture_epoch=@resumed)`,
		pgx.NamedArgs{"id": rawID, "resumed": w.ResumedAt}).Scan(&allowed)
	return allowed, err
}

// CheckStoredChatLinkTx settles stale work before a caller uses the provider or files.
func CheckStoredChatLinkTx(ctx context.Context, tx pgx.Tx, linkID, rawID ids.UUID) (LiveChatLink, bool, error) {
	link, found, err := LockLiveChatLinkTx(ctx, tx, linkID)
	if err != nil {
		return link, false, err
	}
	if found {
		found, err = link.allowsStored(ctx, tx, rawID)
		if err != nil {
			return link, false, err
		}
	}
	if !found {
		return link, false, dropUnlinkedRawTx(ctx, tx, rawID)
	}
	return link, true, nil
}

// ErrDiscardOriginal is what a file callback returns when the message will not be
// filed for a privacy reason. The stored original is then destroyed in the same
// transaction, so no copy of an erased customer's message outlives the refusal.
var ErrDiscardOriginal = errors.New("capture: the stored original is not filed and must not be kept")

// FileThroughLiveChatLink runs file while the connection a stored message came
// through is still live. It holds the link row for the whole call, so a
// disconnect or disable waits for the filing. A link that is no longer live files
// nothing. It reports whether file ran.
func FileThroughLiveChatLink(
	ctx context.Context, pool *pgxpool.Pool, linkID string, rawID ids.UUID, file func(pgx.Tx, LiveChatLink) error,
) (bool, error) {
	id, err := ids.Parse(linkID)
	if err != nil {
		return false, fmt.Errorf("capture: business link id: %w", err)
	}
	live := false
	err = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		link, found, err := CheckStoredChatLinkTx(ctx, tx, id, rawID)
		if err != nil || !found {
			return err
		}
		live = true
		// A discarded original was handled, so it counts as processed: an account
		// whose newest event was discarded must not read as stuck.
		if err := file(tx, link); errors.Is(err, ErrDiscardOriginal) {
			if err := DeleteRawCaptureTx(ctx, tx, rawID); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		return RecordChatResultTx(ctx, tx, id, nil)
	})
	if WaitsForAnotherWriter(err) {
		return live, err
	}
	if err != nil {
		healthErr := database.WithTx(ctx, pool, func(tx pgx.Tx) error { return RecordChatResultTx(ctx, tx, id, err) })
		return live, errors.Join(err, healthErr)
	}
	return live, nil
}

// WaitsForAnotherWriter reports a filing that waits for a reply still being sent,
// or lost a race to another copy. The job tries it again, and the account is
// not failing meanwhile.
func WaitsForAnotherWriter(err error) bool {
	return errors.Is(err, ErrBusinessReplyInFlight) || errors.Is(err, apperrors.ErrConflict)
}
