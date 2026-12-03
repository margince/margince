// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
)

func contactChannelDetailsSQL(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, contactEntity) {
		return "NULL::jsonb", nil
	}
	identity, err := auth.MaskedExpressionSQL(ctx, tx, contactEntity, fieldReachability, contactEntity, "i.channel_user_id", arg)
	if err != nil {
		return "", err
	}
	// An unscoped WhatsApp identity also carries a phone number.
	phone, err := auth.MaskedExpressionSQL(ctx, tx, contactEntity, fieldPhone, contactEntity, identity, arg)
	if err != nil {
		return "", err
	}
	phone, err = auth.MaskedExpressionSQL(ctx, tx, contactEntity, contactPhonesField, contactEntity, phone, arg)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`(
		SELECT jsonb_agg(jsonb_build_object(
			'provider', provider, 'customer_id', customer_id, 'account_scope', account_scope, 'username', username)
			ORDER BY provider, account_scope NULLS FIRST, customer_id)
		FROM (
			SELECT i.provider, CASE WHEN i.provider = 'whatsapp' AND i.account_scope = ''
				THEN %s ELSE %s END AS customer_id,
				NULLIF(i.account_scope, '') AS account_scope, i.username
			FROM contact_channel_identity i
			WHERE i.contact_id = contact.id AND i.archived_at IS NULL
				AND i.provider IN ('telegram', 'whatsapp', 'zalo_oa')
		) live WHERE customer_id IS NOT NULL
	)`, phone, identity), nil
}
