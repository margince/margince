// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// colleaguesAccountSQL matches the member who confirmed the account on the other
// side of a business chat. A Zalo id counts only for the OA it was confirmed on.
var colleaguesAccountSQL = `SELECT EXISTS (SELECT 1 FROM app_user member
	WHERE ` + workforce.LiveHumanSQL("member") + ` AND CASE @network
	  WHEN 'whatsapp' THEN member.chat_whatsapp_phone = @customer AND member.chat_whatsapp_verified_at IS NOT NULL
	  WHEN 'telegram' THEN member.chat_telegram_user_id = @customer AND member.chat_telegram_verified_at IS NOT NULL
	  WHEN 'zalo_oa' THEN member.chat_zalo_user_id = @customer AND member.chat_zalo_oa_id = @account
	    AND member.chat_zalo_verified_at IS NOT NULL
	  ELSE false END)`

// IsColleaguesChatTx says a business conversation is a verified member's own chat
// with the account. The reply offer, the staging check and the send all ask it.
func IsColleaguesChatTx(ctx context.Context, tx pgx.Tx, provider, threadKey string) (bool, error) {
	account, customer, ok := connector.BusinessConversation(provider, threadKey)
	if !ok {
		return false, nil
	}
	var colleague bool
	err := tx.QueryRow(ctx, colleaguesAccountSQL, pgx.StrictNamedArgs{
		"network": provider, "account": account, "customer": customer,
	}).Scan(&colleague)
	if err != nil {
		return false, fmt.Errorf("storekit: asking whether a business chat is a colleague's own: %w", err)
	}
	return colleague, nil
}
