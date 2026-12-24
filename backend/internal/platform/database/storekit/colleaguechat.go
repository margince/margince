// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// chatAccountSQL matches a member's confirmed account per network. A Zalo id
// counts only for the official account it was confirmed on.
var chatAccountSQL = map[string]string{
	"whatsapp": `chat_whatsapp_phone = @account AND chat_whatsapp_verified_at IS NOT NULL`,
	"telegram": `chat_telegram_user_id = @account AND chat_telegram_verified_at IS NOT NULL`,
	"zalo_oa":  `chat_zalo_user_id = @account AND chat_zalo_oa_id = @scope AND chat_zalo_verified_at IS NOT NULL`,
}

// ChatMemberTx is the active member who confirmed a chat account. scope is the
// official account on Zalo and is not read elsewhere.
func ChatMemberTx(ctx context.Context, tx pgx.Tx, provider, scope, account string) (ids.UUID, bool, error) {
	confirmed, ok := chatAccountSQL[provider]
	if !ok {
		return ids.Nil, false, fmt.Errorf("storekit: no member can confirm an account on %q", provider)
	}
	var member ids.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM app_user WHERE `+confirmed+` AND `+workforce.LiveHumanSQL(""),
		pgx.NamedArgs{"account": account, "scope": scope}).Scan(&member)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, false, nil
	}
	if err != nil {
		return ids.Nil, false, fmt.Errorf("storekit: reading the member behind a chat account: %w", err)
	}
	return member, true, nil
}

// IsColleaguesChatTx says a business conversation is a verified member's own chat
// with the account. The reply offer, the staging check and the send all ask it.
func IsColleaguesChatTx(ctx context.Context, tx pgx.Tx, provider, threadKey string) (bool, error) {
	account, customer, ok := connector.BusinessConversation(provider, threadKey)
	if _, confirmable := chatAccountSQL[provider]; !ok || !confirmable {
		return false, nil
	}
	_, colleague, err := ChatMemberTx(ctx, tx, provider, account, customer)
	return colleague, err
}
