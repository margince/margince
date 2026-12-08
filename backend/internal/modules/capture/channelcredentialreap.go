// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A disconnect destroys the sealed credentials of the connection it archived
// after the archive commits, so a failed vault delete cannot undo it. Until the
// vault confirms every delete the row keeps naming its refs and
// credentials_destroyed_at stays empty, which is what the sweep retries.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// pendingArchivedRefs reads the archived rows whose refs no confirmed
// delete has destroyed, oldest archive first. A ref a live row names is never
// one to destroy, so such a row is left alone.
const pendingArchivedRefs = `
	SELECT id, credential_ref, coalesce(events_credential_ref, '') FROM channel_connection archived
	 WHERE archived_at IS NOT NULL AND credentials_destroyed_at IS NULL
	   AND (credential_ref <> '' OR coalesce(events_credential_ref, '') <> '')
	   AND NOT EXISTS (
	       SELECT 1 FROM channel_connection live
	        WHERE live.archived_at IS NULL
	          AND (live.credential_ref IN (NULLIF(archived.credential_ref, ''), NULLIF(archived.events_credential_ref, ''))
	            OR live.events_credential_ref IN (NULLIF(archived.credential_ref, ''), NULLIF(archived.events_credential_ref, ''))))
	 ORDER BY archived_at, id
	 LIMIT $1`

// errCredentialKept reports a vault delete that failed. DeleteDetached has
// logged it, and the row stays unmarked for ReapArchivedCredentials.
var errCredentialKept = errors.New("the vault kept a sealed credential of an archived connection")

// archivedCredentials is one archived connection and the refs it still names.
type archivedCredentials struct {
	id   ids.UUID
	refs connectionRefs
}

// destroyArchivedRefs destroys the refs an archived connection names, then marks
// that archived row. The mark outlives the request as the deletes do.
func (s *ChannelStore) destroyArchivedRefs(ctx context.Context, ws ids.UUID, archived archivedCredentials, lifecycle string) error {
	for _, ref := range []keyvault.Ref{archived.refs.token, archived.refs.events} {
		if !keyvault.DeleteDetached(ctx, s.vault, s.log, ws, ref, lifecycle) {
			return errCredentialKept
		}
	}
	markCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), keyvault.CleanupTimeout)
	defer cancel()
	return s.db.Tx(markCtx, func(tx pgx.Tx) error {
		if _, err := storekit.LockRow(markCtx, tx, "channel_connection", archived.id, storekit.IncludeArchived); err != nil {
			return err
		}
		_, err := tx.Exec(markCtx, `
			UPDATE channel_connection SET credentials_destroyed_at = coalesce(credentials_destroyed_at, now()) WHERE id = $1`, archived.id)
		return err
	})
}

// destroyDisconnected is destroyArchivedRefs for a disconnect, which has
// committed: nothing here can fail it, and the sweep finishes what this could not.
func (s *ChannelStore) destroyDisconnected(ctx context.Context, ws ids.UUID, archived archivedCredentials, lifecycle string) {
	err := s.destroyArchivedRefs(ctx, ws, archived, lifecycle)
	if err != nil && !errors.Is(err, errCredentialKept) {
		s.log.ErrorContext(ctx, "capture: a disconnect destroyed its credentials but could not record it; the credential sweep records it",
			"lifecycle", lifecycle, "connection", archived.id.String(), "err", err)
	}
}

// ReapArchivedCredentials destroys the credentials that up to limit archived
// connections still name. It answers how many rows it finished, and every
// delete that failed again.
func (s *ChannelStore) ReapArchivedCredentials(ctx context.Context, limit int) (int, error) {
	if err := auth.Require(ctx, channelConnectionObject, principal.ActionDelete); err != nil {
		return 0, err
	}
	if s.vault == nil {
		return 0, fmt.Errorf("configure a credential store for this installation, so archived connections' credentials can be destroyed: %w",
			ErrChannelWiringIncomplete)
	}
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return 0, err
	}
	pending, err := s.readPendingArchivedCredentials(ctx, limit)
	if err != nil {
		return 0, err
	}
	reaped := 0
	var failed []error
	for _, archived := range pending {
		if err := s.destroyArchivedRefs(ctx, company.UUID, archived, "channel-credential-reap"); err != nil {
			failed = append(failed, fmt.Errorf("capture: destroying the credentials of archived connection %s: %w", archived.id, err))
			continue
		}
		reaped++
	}
	return reaped, errors.Join(failed...)
}

func (s *ChannelStore) readPendingArchivedCredentials(ctx context.Context, limit int) ([]archivedCredentials, error) {
	var pending []archivedCredentials
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, pendingArchivedRefs, limit)
		if err != nil {
			return err
		}
		pending, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (archivedCredentials, error) {
			var archived archivedCredentials
			var token, events string
			err := row.Scan(&archived.id, &token, &events)
			archived.refs = connectionRefs{token: keyvault.Ref(token), events: keyvault.Ref(events)}
			return archived, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("capture: reading the archived connections that still name credentials: %w", err)
	}
	return pending, nil
}
