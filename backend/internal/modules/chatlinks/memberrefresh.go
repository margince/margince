// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"bytes"
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// memberRefreshLifecycle names a member token refresh in the credential queue and its log lines.
const memberRefreshLifecycle = "messenger token refresh"

func (s *Store) memberSecret(ctx context.Context, grant MemberGrant, vault keyvault.Vault) ([]byte, error) {
	ws, err := s.db.Workspace(ctx)
	if err != nil {
		return nil, err
	}
	var secret []byte
	var superseded, created keyvault.Ref
	var issued bool
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		// Refresh tokens may rotate once. The grant lock serializes refresh across processes.
		current, err := scanMemberGrant(tx.QueryRow(ctx, "SELECT "+memberGrantColumns+" FROM chat_member_grant WHERE id=@id AND user_id=@user FOR UPDATE", pgx.StrictNamedArgs{"id": grant.ID, userKey: grant.UserID}))
		if err != nil {
			return err
		}
		if current.Version != grant.Version || current.Status != MemberConnected {
			return messaging.ErrUnauthorized
		}
		raw, err := vault.GetOn(ctx, tx, ws, keyvault.Ref(current.credential))
		if err != nil {
			return err
		}
		secret = raw
		if s.memberRefresh == nil {
			return nil
		}
		secret, err = s.memberRefresh(ctx, current, raw)
		if err != nil {
			return err
		}
		if bytes.Equal(secret, raw) {
			return nil
		}
		issued = true
		created, err = vault.Put(ctx, ws, secret)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE chat_member_grant SET credential_ref=@ref WHERE id=@id", pgx.StrictNamedArgs{"ref": string(created), "id": current.ID}); err != nil {
			return err
		}
		superseded = keyvault.Ref(current.credential)
		if err := keyvault.Retire(ctx, tx, superseded, memberRefreshLifecycle); err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "update", "chat_member_grant", current.ID, grantImage(current), grantImage(current))
		return err
	})
	rotation := keyvault.Rotation{Created: created, Retired: superseded, Lifecycle: memberRefreshLifecycle}
	outcome, err := keyvault.Settle(ctx, vault, slog.Default(), ws.UUID, rotation, err, s.db.Tx, func(ctx context.Context) (keyvault.Ref, error) {
		return s.memberCredentialRef(ctx, grant.ID)
	})
	if err != nil {
		if issued && outcome == keyvault.RotationDropped {
			slog.Default().ErrorContext(ctx, "chatlinks: the provider issued a new member credential that could not be stored; if it spent the old one, the member connects again",
				"grant", grant.ID.String(), "err", err)
		}
		return nil, err
	}
	return secret, nil
}

// memberCredentialRef reads which sealed credential the grant names now.
func (s *Store) memberCredentialRef(ctx context.Context, id ids.UUID) (keyvault.Ref, error) {
	var ref string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT credential_ref FROM chat_member_grant WHERE id=@id FOR SHARE", pgx.StrictNamedArgs{"id": id}).Scan(&ref)
	})
	return keyvault.Ref(ref), err
}
