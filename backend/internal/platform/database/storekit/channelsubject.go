// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ChannelSubjectKeys names a channel identity and its aliases as the
// suppression list and the subject lock key them.
func ChannelSubjectKeys(ci connector.ChannelIdentity) []ChannelIdentityKey {
	var keys []ChannelIdentityKey
	for _, each := range ci.All() {
		keys = append(keys, ChannelIdentityKey{Provider: each.Provider, ChannelUserID: ChannelSuppressionAccount(each.AccountScope, each.ChannelUserID)})
	}
	return keys
}

// ChannelSubjectSuppressed says an erasure suppressed any of keys.
func ChannelSubjectSuppressed(ctx context.Context, tx pgx.Tx, keys []ChannelIdentityKey) (bool, error) {
	for _, key := range keys {
		suppressed, err := ChannelIdentitySuppressed(ctx, tx, key.Provider, key.ChannelUserID)
		if err != nil || suppressed {
			return suppressed, err
		}
	}
	return false, nil
}
