// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The two lifecycle changes a live channel connection admits after connect
// (telegram-oa design v2 §4): replacing the bot token in place, and
// disconnecting. Split from channelconn.go to stay under the file-length cap;
// the ordering rules and the wiring guards they rely on live there.
//
// What makes editing safe rather than merely convenient: Telegram user ids are
// global, and contact_channel_identity's key omits the bot id, so every identity
// binding — and all captured history — keeps resolving across a token rotation
// or even a swap to a different bot.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/teamchat"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// channelRow is one connection plus the vault ref the read shape deliberately
// hides — the lifecycle paths need it to supersede or destroy the credential, and
// nothing else does.
type channelRow struct {
	ChannelConnection
	refs connectionRefs
}

// ReplaceToken points a live connection at a new bot token (design v2 §4). It
// never passes through a not-live state: a poll dials out, so the row is the only
// thing that decides which token the next poll spends, and repointing it IS the
// whole change.
//
// The connection row itself survives, which is the point: captured activities and
// every contact_channel_identity binding are keyed on the Telegram user, not on
// this row or on the bot, so rotating the token — or swapping in a different bot —
// loses no history.
//
// The incoming bot's webhook is cleared for the same reason connect clears one:
// Telegram refuses getUpdates while a webhook is registered. The OUTGOING bot
// needs nothing: it stops being polled the instant the row stops naming it, and
// this installation never registered anything against it that could outlive that.
//
// A non-empty eventsSecret replaces the sealed events secret in the same change;
// an empty one keeps it.
func (s *ChannelStore) ReplaceToken(ctx context.Context, id ids.UUID, token, eventsSecret string) error {
	if err := auth.Require(ctx, channelConnectionObject, principal.ActionUpdate); err != nil {
		return err
	}
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return err
	}
	ws := company.UUID
	current, err := s.readChannelRow(ctx, id)
	if err != nil {
		return err
	}
	bot, err := s.confirmReplacement(ctx, current, token, eventsSecret)
	if err != nil {
		return err
	}

	refs, err := s.sealConnectionSecrets(ctx, ws, token, eventsSecret)
	if err != nil {
		return err
	}
	if err := s.repoint(ctx, current, bot, refs); err != nil {
		// Each of these proves the transaction wrote NOTHING — a unique index
		// refused it, zero rows matched the version predicate, or the row was
		// archived out from under it — so the ref just sealed is definitely
		// orphaned and safe to destroy. Any other error leaves the commit outcome
		// ambiguous, and destroying then could strand a live connection's
		// credential.
		if constraint, unique := storekit.UniqueViolation(err); unique {
			s.discardUnnamed(ctx, err, ws, "channel-replace-lost-race", refs.token, refs.events)
			return channelUniquenessRefusal(constraint)
		}
		if errors.Is(err, apperrors.ErrVersionSkew) || errors.Is(err, apperrors.ErrNotFound) || channelAuthorityRefused(err) {
			s.discardUnnamed(ctx, err, ws, "channel-replace-lost-race", refs.token, refs.events)
		}
		return err
	}
	// The row now names the new refs, so no row names the superseded ones,
	// which repoint queued for deletion.
	for _, ref := range supersededRefs(current.refs, refs) {
		keyvault.DeleteDetached(ctx, s.vault, s.log, ws, ref, tokenReplaced)
	}
	return nil
}

// confirmReplacement runs the provider's checks on a replacement token before
// anything is sealed. It refuses a token of another team where links are bound
// to the bot's team.
func (s *ChannelStore) confirmReplacement(ctx context.Context, current channelRow, token, eventsSecret string) (ChannelBot, error) {
	check, err := s.requireConnectWiring(current.Provider)
	if err != nil {
		return ChannelBot{}, err
	}
	if err := check.ValidateToken(token); err != nil {
		return ChannelBot{}, err
	}
	if err := checkEventsSecret(check, eventsSecret); err != nil {
		return ChannelBot{}, err
	}
	bot, err := check.Confirm(ctx, current.Address, token)
	if err != nil {
		return ChannelBot{}, err
	}
	if check.FixedIdentity() && bot.ID != current.ChannelID {
		return ChannelBot{}, fmt.Errorf("this token belongs to another team; disconnect the bot and connect the new one: %w", apperrors.ErrConflict)
	}
	return bot, nil
}

// tokenReplaced names a token replacement in the credential queue and its log lines.
const tokenReplaced = "channel-token-replaced"

// supersededRefs are the refs a replacement stops naming: the bot token, and
// the events secret when a new one replaces it.
func supersededRefs(current, next connectionRefs) []keyvault.Ref {
	if next.events == "" {
		return []keyvault.Ref{current.token}
	}
	return []keyvault.Ref{current.token, current.events}
}

// Provider checks happen outside the lock. The version predicate refuses a
// stale snapshot so a concurrent replacement never loses its credential.
// Only the same bot identity can retain its business links.
func (s *ChannelStore) repoint(ctx context.Context, current channelRow, bot ChannelBot, refs connectionRefs) error {
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		ctx, err = s.writeAuthority(ctx, tx, principal.ActionUpdate)
		if err != nil {
			return err
		}
		if err := teamchat.Admit(ctx, tx, current.Provider); err != nil {
			return err
		}
		if _, err := storekit.LockRow(ctx, tx, "channel_connection", current.ID, storekit.LiveOnly); err != nil {
			return err
		}
		out, err := scanChannelConnection(tx.QueryRow(ctx, `
			UPDATE channel_connection
			   SET channel_id=@channel, channel_label=@label, credential_ref=@token, poll_offset=0, last_polled_at=NULL, last_update_at=NULL, status=@status,
 events_credential_ref=coalesce(NULLIF(@events, ''), events_credential_ref)
 WHERE id=@id AND version=@version AND archived_at IS NULL
 RETURNING `+channelConnectionColumns, pgx.NamedArgs{"id": current.ID, sqlArgChannel: bot.ID, sqlArgLabel: bot.Label, "token": string(refs.token), sqlArgVersion: current.Version, sqlArgEvents: string(refs.events), columnStatus: channelStatusConnected}))
		if err != nil {
			return err
		}
		for _, ref := range supersededRefs(current.refs, refs) {
			if err := keyvault.Retire(ctx, tx, ref, tokenReplaced); err != nil {
				return err
			}
		}
		if bot.ID != current.ChannelID {
			if err := archiveBusinessConnectionsOfTx(ctx, tx, current.ID, s.replyWork); err != nil {
				return err
			}
		}
		if _, err := rearmClarificationQuestionsTx(ctx, tx, current.ID); err != nil {
			return err
		}
		if err := s.pollNowTx(ctx, tx, current.Provider, out.ID); err != nil {
			return err
		}
		after := channelAuditImage(out)
		if refs.events != "" {
			// Set-to-set reads as no change, so a replaced secret says so itself.
			after["events_secret_replaced"] = true
		}
		return auditLifecycle(ctx, tx, "update", channelConnectionObject, out.ID,
			channelAuditImage(current.ChannelConnection), after)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// The lock resolved a LIVE row, so the live clause held and only the
		// version clause can have failed.
		return apperrors.ErrVersionSkew
	}
	return err
}

// Disconnect archives the binding and destroys its credentials; captured History remains.
func (s *ChannelStore) Disconnect(ctx context.Context, id ids.UUID) error {
	return s.disconnectForSelection(ctx, id, nil)
}

func (s *ChannelStore) disconnectForSelection(ctx context.Context, id ids.UUID, expected *teamchat.Selection) error {
	if err := auth.Require(ctx, channelConnectionObject, principal.ActionDelete); err != nil {
		return err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	if s.vault == nil {
		return fmt.Errorf("configure a credential store for this installation, so the bot's sealed credentials can be destroyed: %w",
			ErrChannelWiringIncomplete)
	}
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return err
	}
	ws := company.UUID

	current, err := s.readChannelRow(ctx, id)
	if errors.Is(err, apperrors.ErrNotFound) {
		return s.db.Tx(ctx, func(tx pgx.Tx) error {
			return refuseUnlessDisconnected(ctx, tx, "id = $1 AND "+botConnectionRow, id)
		})
	}
	if err != nil {
		return err
	}
	err = s.archiveDisconnected(ctx, current, expected)
	if errors.Is(err, apperrors.ErrNotFound) {
		// An overlapping disconnect archived it first and destroys the credentials.
		return s.db.Tx(ctx, func(tx pgx.Tx) error {
			return refuseUnlessDisconnected(ctx, tx, "id = $1 AND "+botConnectionRow, id)
		})
	}
	if err != nil {
		return err
	}
	s.destroyDisconnected(ctx, ws, archivedCredentials{id: current.ID, refs: current.refs}, "channel-disconnected")
	return nil
}

// archiveDisconnected flips the row disconnected and archives it, with its audit
// row, in one transaction, under the row lock.
//
// The lock is taken because the teardown was decided from a read taken outside
// this transaction. It only SERIALIZES the writers, though — it does not tell
// this one that its snapshot went stale — so `current.Version` travels into the
// WHERE clause as a predicate, exactly as the replacement path does. Zero rows
// matched means a replacement already repointed this connection at another bot:
// archiving anyway would retire that bot's live connection, record the outgoing
// bot as the one disconnected, and send the caller on to destroy a credential the
// row no longer names — leaving the winner's with nothing to collect it.
func (s *ChannelStore) archiveDisconnected(ctx context.Context, current channelRow, expected *teamchat.Selection) error {
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if expected != nil {
			if err := teamchat.HoldSelection(ctx, tx, *expected); err != nil {
				return err
			}
		}
		if _, err := storekit.LockRow(ctx, tx, "channel_connection", current.ID, storekit.LiveOnly); err != nil {
			return err
		}
		after, err := scanChannelConnection(tx.QueryRow(ctx, `
			UPDATE channel_connection SET status = $2, archived_at = now()
			 WHERE id = $1 AND version = $3 AND archived_at IS NULL
			 RETURNING `+channelConnectionColumns, current.ID, channelStatusDisconnected, current.Version))
		if err != nil {
			return err
		}
		if err := auditLifecycle(ctx, tx, "archive", channelConnectionObject, after.ID,
			channelAuditImage(current.ChannelConnection), channelAuditImage(after)); err != nil {
			return err
		}
		return archiveBusinessConnectionsOfTx(ctx, tx, after.ID, s.replyWork)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// The lock resolved a LIVE row — an already-archived or absent one fails
		// there as ErrNotFound — so only the version clause can have failed, and
		// the caller must abort before its teardown touches the winner's state.
		return apperrors.ErrVersionSkew
	}
	return err
}

// readChannelRow loads one live connection together with its vault ref. An
// archived, absent, or other-workspace row reads as ErrNotFound. An edit of a
// disconnected connection is not told it is archived, because no endpoint reads
// a disconnected connection.
func (s *ChannelStore) readChannelRow(ctx context.Context, id ids.UUID) (channelRow, error) {
	var out channelRow
	var credentialRef, eventsRef string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `SELECT `+channelConnectionColumns+`, credential_ref, coalesce(events_credential_ref, '')
			 FROM channel_connection WHERE id = $1 AND archived_at IS NULL AND `+botConnectionRow, id)
		var address *string
		if err := row.Scan(&out.ID, &out.Provider, &out.ChannelID, &out.ChannelLabel, &address,
			&out.Status, &out.Version, &out.CreatedAt, &out.UpdatedAt, &out.EventsSecretSet, &out.LastPolledAt, &out.LastUpdateAt, &out.LegalEntityID, &credentialRef, &eventsRef); err != nil {
			return err
		}
		if address != nil {
			out.Address = *address
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return channelRow{}, apperrors.ErrNotFound
	}
	if err != nil {
		return channelRow{}, fmt.Errorf("capture: reading channel connection %s: %w", id, err)
	}
	out.refs = connectionRefs{token: keyvault.Ref(credentialRef), events: keyvault.Ref(eventsRef)}
	return out, nil
}
