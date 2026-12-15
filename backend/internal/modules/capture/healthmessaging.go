// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The messaging account concerns System health counts. Each is fixed on the
// account's row under Integrations, by an admin.
const (
	MessagingTokenRefused      = "token_refused"
	MessagingStopped           = "stopped"
	MessagingPermissionMissing = "permission_missing"
	MessagingDeliveriesRefused = "deliveries_refused"
	MessagingFilingFailed      = "filing_failed"
	MessagingAwaitingApproval  = "awaiting_approval"
	MessagingPollingStopped    = "polling_stopped"
	// MessagingTokenExpiring is a WhatsApp number whose Embedded Signup token
	// ends within WhatsAppTokenWarnWithin; Connect with Meta again renews it.
	MessagingTokenExpiring = "token_expiring" // #nosec G101 -- a concern name; it holds no token
)

// MessagingConcernKinds orders the concerns as System health lists them, most
// urgent first.
var MessagingConcernKinds = []string{
	MessagingTokenRefused, MessagingStopped, MessagingPermissionMissing, MessagingDeliveriesRefused,
	MessagingFilingFailed, MessagingAwaitingApproval, MessagingPollingStopped, MessagingTokenExpiring,
}

// MessagingConcern is one live messaging account that waits for an admin.
type MessagingConcern struct {
	ConnectionID ids.UUID
	// SeatID is the capture connection a member-owned account files through;
	// its owner's Worklist may already report the same failure.
	SeatID       *ids.UUID
	Provider     string
	AccountLabel string
	Concern      string
	// Since is when the account's last failure began; nil for a concern no
	// failure started, such as a wait for approval.
	Since *time.Time
	// LinkSeats are the seats of the business links a refused bot stands for;
	// each link's owner already sees the refusal as their own seat's issue.
	LinkSeats []ids.UUID
	// parent is the bot a Telegram Business link reads through.
	parent *ids.UUID
}

// messagingAccount is what an account's concern is read from.
type messagingAccount struct {
	Provider, Status  string
	CaptureEnabled    bool
	ErrorClass        *string
	RetainedWork      bool
	RefusedDeliveries int
	LastPolledAt      time.Time
	Token             tokenStanding
}

// messagingConcernOf names the one concern an account counts under, or "" for
// a healthy one, from the cause its row shows. Approval, the token and a stop
// come first, then a refused credential or permission. Any other error counts
// once its retries ran out and left failed work: a business account's before
// refused deliveries, a bot's after its silence. A paused account's failed work
// is not counted: Retry is closed to it.
func messagingConcernOf(a messagingAccount, staleBefore time.Time) string {
	class := ""
	if a.ErrorClass != nil {
		class = *a.ErrorClass
	}
	if concern := messagingAdminActionConcern(a.Status, class); concern != "" {
		return concern
	}
	// Meta refuses an ended token, whether or not a call has met the refusal yet.
	if a.Token == tokenEnded {
		return MessagingTokenRefused
	}
	switch {
	case a.CaptureEnabled && a.Provider != ProviderTelegram && a.RetainedWork:
		return MessagingFilingFailed
	case a.RefusedDeliveries > 0:
		return MessagingDeliveriesRefused
	case a.Provider == ProviderTelegram && a.Status == channelStatusConnected && a.LastPolledAt.Before(staleBefore):
		return MessagingPollingStopped
	case a.CaptureEnabled && a.RetainedWork:
		return MessagingFilingFailed
	// Last, as the account still works until the token ends.
	case a.Token == tokenEnding:
		return MessagingTokenExpiring
	}
	return ""
}

// messagingAdminActionConcern names the concern only an admin's action ends:
// approval, the token, a stop, or a refused credential or permission.
func messagingAdminActionConcern(status, class string) string {
	switch status {
	case channelStatusPendingApproval:
		return MessagingAwaitingApproval
	case channelStatusReauthRequired:
		return MessagingTokenRefused
	case channelStatusError:
		return MessagingStopped
	}
	return credentialChatConcerns[errorClass(class)]
}

// MessagingAccountConcernsTx lists the live messaging accounts that wait for
// an admin. System health counts them and Home lists them, so the two agree.
// It reads account state only, never a message. A link of a refused bot is not
// listed for the same refusal: one new token on the bot fixes them all.
func MessagingAccountConcernsTx(ctx context.Context, tx pgx.Tx, now time.Time) ([]MessagingConcern, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		return nil, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "job_health", principal.ActionRead); err != nil {
		return nil, err
	}
	return concernsOfMessagingAccountsTx(ctx, tx, now, "", pgx.NamedArgs{})
}

// ownSeatAccountsSQL keeps the accounts that file through the reader's own
// seats, and the bots their links read through. A refused bot then still stands
// for its links.
const ownSeatAccountsSQL = ` AND (channel_connection.seat_id IN (SELECT id FROM capture_connection WHERE user_id = @me)
 OR channel_connection.id IN (SELECT link.parent_connection_id FROM channel_connection link
  JOIN capture_connection seat ON seat.id = link.seat_id WHERE seat.user_id = @me))`

// OwnMessagingAccountConcernsTx lists what MessagingAccountConcernsTx lists, for
// the accounts the reader's own seats file through. The owner of a seat sees its
// account's cause without job_health read.
func OwnMessagingAccountConcernsTx(ctx context.Context, tx pgx.Tx, now time.Time) ([]MessagingConcern, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		return nil, apperrors.ErrPermissionDenied
	}
	return concernsOfMessagingAccountsTx(ctx, tx, now, ownSeatAccountsSQL, pgx.NamedArgs{"me": actor.UserID})
}

func concernsOfMessagingAccountsTx(ctx context.Context, tx pgx.Tx, now time.Time, narrow string, args pgx.NamedArgs) ([]MessagingConcern, error) {
	rows, err := tx.Query(ctx, `SELECT channel_connection.id, channel_connection.provider, channel_connection.channel_label,
 channel_connection.status, channel_connection.capture_enabled, sync.last_error_class, `+retainedChatWorkSQL+`,
 coalesce(sync.refused_deliveries, 0), coalesce(channel_connection.last_polled_at, channel_connection.updated_at), sync.failing_since,
 channel_connection.seat_id, channel_connection.parent_connection_id, `+whatsappTokenExpiresAtSQL+`
 FROM channel_connection
 LEFT JOIN capture_sync_state sync ON sync.connection_id = channel_connection.seat_id
 WHERE channel_connection.archived_at IS NULL AND channel_connection.status <> '`+channelStatusDisconnected+`'`+narrow+`
 ORDER BY channel_connection.created_at, channel_connection.id`, args)
	if err != nil {
		return nil, fmt.Errorf("capture: reading messaging account health: %w", err)
	}
	defer rows.Close()
	staleBefore := now.Add(-pollStoppedAfter)
	out := []MessagingConcern{}
	for rows.Next() {
		var c MessagingConcern
		var a messagingAccount
		var tokenExpiresAt *time.Time
		if err := rows.Scan(&c.ConnectionID, &a.Provider, &c.AccountLabel, &a.Status, &a.CaptureEnabled, &a.ErrorClass,
			&a.RetainedWork, &a.RefusedDeliveries, &a.LastPolledAt, &c.Since, &c.SeatID, &c.parent, &tokenExpiresAt); err != nil {
			return nil, fmt.Errorf("capture: reading messaging account health: %w", err)
		}
		a.Token = whatsappTokenStanding(tokenExpiresAt, now)
		if c.Concern = messagingConcernOf(a, staleBefore); c.Concern != "" {
			c.Provider = a.Provider
			out = append(out, c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("capture: reading messaging account health: %w", err)
	}
	return withoutRefusedBotsLinks(out), nil
}

// withoutRefusedBotsLinks drops the token refusal of a link whose bot is
// listed as refused, and keeps the link's seat on the bot's concern.
func withoutRefusedBotsLinks(concerns []MessagingConcern) []MessagingConcern {
	bots := map[ids.UUID]int{}
	for i, c := range concerns {
		if c.Provider == ProviderTelegram && c.Concern == MessagingTokenRefused {
			bots[c.ConnectionID] = i
		}
	}
	refusedBot := func(c MessagingConcern) (int, bool) {
		if c.Concern != MessagingTokenRefused || c.parent == nil {
			return 0, false
		}
		bot, ok := bots[*c.parent]
		return bot, ok
	}
	for _, c := range concerns {
		if bot, ok := refusedBot(c); ok && c.SeatID != nil {
			concerns[bot].LinkSeats = append(concerns[bot].LinkSeats, *c.SeatID)
		}
	}
	return slices.DeleteFunc(concerns, func(c MessagingConcern) bool {
		_, ok := refusedBot(c)
		return ok
	})
}

// MessagingConcernsTx counts the accounts MessagingAccountConcernsTx lists, by
// concern.
func MessagingConcernsTx(ctx context.Context, tx pgx.Tx, now time.Time) (map[string]int, error) {
	concerns, err := MessagingAccountConcernsTx(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, c := range concerns {
		counts[c.Concern]++
	}
	return counts, nil
}
