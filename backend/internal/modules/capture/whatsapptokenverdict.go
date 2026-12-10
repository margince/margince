// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// recordWhatsAppTokenVerdict moves the row to reauth_required when Meta refuses
// its token, and back when Meta accepts it again. Inbound text needs no token,
// so without this a dead token stays hidden. A replacement made during the
// check is newer than the verdict, which then writes nothing. It returns the
// status it wrote, or "".
func (s *ChannelStore) recordWhatsAppTokenVerdict(ctx context.Context, id ids.UUID, checked keyvault.Ref, failure error) (string, error) {
	var setupErr *WhatsAppSetupError
	refused := errors.As(failure, &setupErr) && setupErr.Code == SetupTokenRejected
	if failure != nil && !refused {
		return "", nil
	}
	var written string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var status, held string
		var version int64
		err := tx.QueryRow(ctx, `SELECT status, `+string(whatsappAccessTokenRef)+`, version FROM channel_connection
 WHERE id=@id AND archived_at IS NULL AND `+whatsappRow+` FOR UPDATE`, pgx.NamedArgs{"id": id}).Scan(&status, &held, &version)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && keyvault.Ref(held) != checked) {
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
		if status != channelStatusReauthRequired {
			return nil
		}
		written = channelStatusConnected
		return restoreAcceptedChatTokenTx(ctx, tx, id, version)
	})
	if err != nil {
		return "", err
	}
	return written, nil
}

// restoreAcceptedChatTokenTx returns a parked number to service once Meta
// accepts its token again, with the same audit and re-armed colleague
// questions as a credential replacement.
func restoreAcceptedChatTokenTx(ctx context.Context, tx pgx.Tx, id ids.UUID, version int64) error {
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
		map[string]any{detailProvider: whatsapp.Provider, columnStatus: channelStatusReauthRequired},
		map[string]any{detailProvider: whatsapp.Provider, columnStatus: channelStatusConnected, "token_accepted": true}); err != nil {
		return err
	}
	_, err = rearmClarificationQuestionsTx(ctx, tx, id)
	return err
}
