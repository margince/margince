// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"maps"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// credentialsReplaced names a rotation in the credential queue and its log lines.
func credentialsReplaced(provider string) string { return provider + "-credentials-replaced" }

func (s *ChannelStore) rotateChatCredentials(ctx context.Context, provider string, id ids.UUID,
	build func(connectionRefs, []byte) (string, string, error), read func(pgx.Tx) (rotationDetail, error),
) error {
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return err
	}
	if s.vault == nil {
		return ErrChannelWiringIncomplete
	}
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return err
	}
	ws := company.UUID
	var prior connectionRefs
	var token, events string
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT credential_ref, events_credential_ref FROM channel_connection
 WHERE provider=@provider AND id=@id AND account_id IS NOT NULL AND archived_at IS NULL FOR SHARE`,
			pgx.NamedArgs{sqlArgProvider: provider, "id": id}).Scan(&prior.token, &prior.events); err != nil {
			return err
		}
		original, err := s.vault.GetOn(ctx, tx, ids.From[ids.WorkspaceKind](ws), prior.events)
		if err != nil {
			return err
		}
		token, events, err = build(prior, original)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) == "" || strings.TrimSpace(events) == "" {
		return apperrors.ErrInvalidArgument
	}
	next, err := s.sealConnectionSecrets(ctx, ws, token, events)
	if err != nil {
		return err
	}
	err = s.commitChatCredentials(ctx, provider, id, prior, next, read)
	if err != nil {
		s.discardUnnamed(ctx, err, ws, provider+"-rotation-refused", next.token, next.events)
		return err
	}
	for _, ref := range []keyvault.Ref{prior.token, prior.events} {
		keyvault.DeleteDetached(ctx, s.vault, s.log, ws, ref, credentialsReplaced(provider))
	}
	return nil
}

func (s *ChannelStore) commitChatCredentials(ctx context.Context, provider string, id ids.UUID, prior, next connectionRefs, read func(pgx.Tx) (rotationDetail, error)) error {
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		var status string
		var actual connectionRefs
		if err := tx.QueryRow(ctx, `SELECT status, credential_ref, events_credential_ref FROM channel_connection
 WHERE provider=@provider AND id=@id AND archived_at IS NULL FOR UPDATE`, pgx.NamedArgs{sqlArgProvider: provider, "id": id}).Scan(&status, &actual.token, &actual.events); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperrors.ErrVersionSkew
			}
			return err
		}
		if actual != prior {
			return apperrors.ErrVersionSkew
		}
		if _, err := tx.Exec(ctx, `UPDATE channel_connection SET credential_ref=@token, events_credential_ref=@events, status='connected' WHERE id=@id`,
			pgx.NamedArgs{"id": id, "token": string(next.token), sqlArgEvents: string(next.events)}); err != nil {
			return err
		}
		for _, ref := range []keyvault.Ref{prior.token, prior.events} {
			if err := keyvault.Retire(ctx, tx, ref, credentialsReplaced(provider)); err != nil {
				return err
			}
		}
		if _, err := rearmClarificationQuestionsTx(ctx, tx, id); err != nil {
			return err
		}
		if err := forgetCredentialFailureTx(ctx, tx, id, classAuth, classForbidden); err != nil {
			return err
		}
		// Read after the failures are cleared, so the rotation answers the row as it now is.
		detail, err := read(tx)
		if err != nil {
			return err
		}
		before := map[string]any{detailProvider: provider, columnStatus: status}
		after := map[string]any{detailProvider: provider, columnStatus: channelStatusConnected, "credentials_replaced": true}
		maps.Copy(before, detail.before)
		maps.Copy(after, detail.after)
		return auditLifecycle(ctx, tx, "update", channelConnectionObject, id, before, after)
	})
}

// rotationDetail is what a provider's rotation changes besides the
// credentials, as fields of the rotation's audit row.
type rotationDetail struct{ before, after map[string]any }
