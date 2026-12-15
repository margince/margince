// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// When a WhatsApp number's access token stops working. Meta ends the token of
// an Embedded Signup after 60 days. It documents no server-side refresh for
// it, so only a new Connect with Meta renews it. A token pasted by hand is a
// permanent system-user token and has no expiry here.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WhatsAppTokenWarnWithin is how long before its token ends a number asks for
// Connect with Meta again. Only someone with the business's Meta login can
// renew it. Two weeks leave time to reach whoever holds it through a holiday.
const WhatsAppTokenWarnWithin = 14 * 24 * time.Hour

// The columns of what a number's token says of it, which key them in its audit
// images too.
const (
	columnTokenExpiresAt = "token_expires_at"
	columnSignupKind     = "signup_kind"
)

// whatsappTokenExpiresAtSQL reads a connection's token expiry where it asks an
// admin. A Zalo row's expiry renews itself every day, so it never does.
const whatsappTokenExpiresAtSQL = "CASE WHEN channel_connection.provider = '" + whatsapp.Provider +
	"' THEN channel_connection.token_expires_at END"

// tokenStanding is where a token stands against its expiry.
type tokenStanding int

const (
	tokenLasting tokenStanding = iota
	tokenEnding
	tokenEnded
)

// whatsappTokenStanding judges a token that ends at expiresAt, nil for never.
func whatsappTokenStanding(expiresAt *time.Time, now time.Time) tokenStanding {
	switch {
	case expiresAt == nil:
		return tokenLasting
	case !now.Before(*expiresAt):
		return tokenEnded
	case !now.Before(expiresAt.Add(-WhatsAppTokenWarnWithin)):
		return tokenEnding
	}
	return tokenLasting
}

// recordWhatsAppTokenTx keeps when the token just sealed for a number ends and
// the kind of number its signup connected. Each is nil for a token pasted by
// hand. Every writer of a WhatsApp token calls it in the transaction that names
// the token, so neither describes a token the row no longer holds.
func recordWhatsAppTokenTx(ctx context.Context, tx pgx.Tx, id ids.UUID, expiresAt *time.Time, kind *WhatsAppSignupKind) error {
	tag, err := tx.Exec(ctx, `UPDATE channel_connection SET token_expires_at = $2, signup_kind = $3
		 WHERE id = $1 AND archived_at IS NULL AND `+whatsappRow, id, expiresAt, kind)
	if err != nil {
		return fmt.Errorf("capture: recording the whatsapp token's expiry and signup kind: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperrors.ErrNotFound
	}
	return nil
}
