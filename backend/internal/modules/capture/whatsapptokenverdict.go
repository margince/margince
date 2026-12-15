// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// recordWhatsAppTokenVerdict moves the row to reauth_required when Meta refuses
// its token, and back once Meta accepts it, even if a later check step fails.
// Inbound text needs no token, so without this a dead token stays hidden.
// Checks of one number run one at a time. A verdict counts only while the row
// is at its check's starting version, so a credential replaced meanwhile wins.
// It returns the status it wrote, or "".
func (s *ChannelStore) recordWhatsAppTokenVerdict(ctx context.Context, id ids.UUID, checkedAt int64, failure error) (string, error) {
	var setupErr *WhatsAppSetupError
	refused := errors.As(failure, &setupErr) && setupErr.Code == SetupTokenRejected
	if !refused && !metaAcceptedToken(failure) {
		return "", nil
	}
	var written string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var status string
		var version int64
		err := tx.QueryRow(ctx, `SELECT status, version FROM channel_connection
 WHERE id=@id AND archived_at IS NULL AND `+whatsappRow+` FOR UPDATE`, pgx.NamedArgs{"id": id}).Scan(&status, &version)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && version != checkedAt) {
			return nil
		}
		if err != nil {
			return err
		}
		if refused {
			if status != channelStatusConnected {
				return nil
			}
			written = channelStatusReauthRequired
			return markChatCredentialRejectedTx(ctx, tx, id)
		}
		if err := forgetCredentialFailureTx(ctx, tx, id, acceptedClasses(failure)...); err != nil {
			return err
		}
		if status != channelStatusReauthRequired {
			return nil
		}
		written = channelStatusConnected
		return restoreAcceptedTokenTx(ctx, tx, id, whatsapp.Provider, version)
	})
	if err != nil {
		return "", err
	}
	return written, nil
}

// acceptedClasses are the seat's failures a token Meta took ends: a check that
// failed later may still lack a permission.
func acceptedClasses(failure error) []errorClass {
	if failure == nil {
		return []errorClass{classAuth, classForbidden}
	}
	return []errorClass{classAuth}
}

// restoreAcceptedTokenTx returns a parked account to service once its provider
// accepts the token again. It writes the audit and re-arms the colleague
// questions as a credential replacement does.
func restoreAcceptedTokenTx(ctx context.Context, tx pgx.Tx, id ids.UUID, provider string, version int64) error {
	tag, err := tx.Exec(ctx, `UPDATE channel_connection SET status=@status
 WHERE id=@id AND version=@version AND archived_at IS NULL`,
		pgx.NamedArgs{"id": id, "version": version, columnStatus: channelStatusConnected})
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperrors.ErrConflict
	}
	if err := auditLifecycle(ctx, tx, "update", channelConnectionObject, id,
		map[string]any{detailProvider: provider, columnStatus: channelStatusReauthRequired},
		map[string]any{detailProvider: provider, columnStatus: channelStatusConnected, "token_accepted": true}); err != nil {
		return err
	}
	_, err = rearmClarificationQuestionsTx(ctx, tx, id)
	return err
}
