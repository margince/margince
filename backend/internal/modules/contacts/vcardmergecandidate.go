// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// VCardMergeCandidateName answers the name of the contact a vCard card
// resembles, with ok=false when the caller may not read it. EnsureReadable
// applies the row scope, capture privacy and, for an agent, the restriction
// exclusion of every contact read. An archived or merged contact also answers
// ok=false, so no refusal tells apart a hidden candidate from a missing one.
// Any other failure is returned.
func (s *Store) VCardMergeCandidateName(ctx context.Context, id ids.ContactID) (name string, ok bool, err error) {
	if err := auth.Require(ctx, entityContact, principal.ActionRead); err != nil {
		return absentOrFault(err)
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureReadable(ctx, tx, entityContact, id.UUID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT full_name FROM contact WHERE id = $1 AND archived_at IS NULL`, id.UUID).Scan(&name)
	})
	if err != nil {
		return absentOrFault(err)
	}
	return name, true, nil
}

func absentOrFault(err error) (string, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if _, fault := auth.Admitted(err); fault != nil {
		return "", false, fault
	}
	return "", false, nil
}
