// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// channelSubjectSuppressed asks every key the subject can have been erased by.
//
// The channel identities are asked always, and the address only when the record
// carries one. An erasure keyed on an address would otherwise be undone by the
// subject's next direct message. That message names them by an account the
// suppression list has never heard of. Deletion has to stick on every key the
// record can be recognised by, not only the one this path started with.
func (s *Store) channelSubjectSuppressed(ctx context.Context, tx pgx.Tx, in EnsureChannelCounterpartyInput) (bool, error) {
	suppressed, err := storekit.ChannelSubjectSuppressed(ctx, tx, storekit.ChannelSubjectKeys(in.Identity))
	if err != nil || suppressed {
		return suppressed, err
	}
	if in.CorroboratingEmail == "" {
		return false, nil
	}
	return storekit.EmailSuppressed(ctx, tx, in.CorroboratingEmail)
}
