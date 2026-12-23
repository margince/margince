// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Renewal of a Zalo OA's access token. The access token lives 25 hours and the
// refresh token is single use, and every refresh answers a new pair. A renewal
// therefore holds the connection's row lock from the Zalo call until the new
// pair is committed. A second run finds the row locked and skips it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ZaloRenewWithin is how long before expiry a token is replaced. The sweep runs
// every half hour, so a failed attempt has many retries before the token dies.
const ZaloRenewWithin = 6 * time.Hour

// capturedByZalo attributes the renewal's audit rows.
const capturedByZalo = "connector:" + zalo.Provider

// ZaloRenewer renews the access tokens of every connected Official Account.
type ZaloRenewer struct {
	Pool   *pgxpool.Pool
	Vault  keyvault.Vault
	Client *zalo.Client
	Log    *slog.Logger
	// Now is the clock the expiry is judged by.
	Now func() time.Time
	// Tx runs one renewal's locked work in a workspace transaction. Nil is
	// database.WithTx. It is the boundary a test breaks to make a
	// commit's outcome unclear.
	Tx func(ctx context.Context, fn func(pgx.Tx) error) error
	// SaveWithin is the part of the caller's deadline kept for the save after
	// Zalo's answer. Zero leaves the whole deadline to the refresh.
	SaveWithin time.Duration
}

func (r *ZaloRenewer) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	if r.Tx != nil {
		return r.Tx(ctx, fn)
	}
	return database.WithTx(ctx, r.Pool, fn)
}

// RenewWorkspace renews every connection of one workspace whose access token
// expires within ZaloRenewWithin. One connection's failure does not stop the
// others; the failures are returned joined so the job is retried.
func (r *ZaloRenewer) RenewWorkspace(ctx context.Context, workspace ids.UUID) error {
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalConnector, ID: capturedByZalo,
	})
	var live []ids.UUID
	err := database.WithTx(ctx, r.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM channel_connection WHERE status = $2 AND archived_at IS NULL AND `+zaloRow,
			zalo.Provider, channelStatusConnected)
		if err != nil {
			return err
		}
		live, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		return err
	})
	if err != nil {
		return fmt.Errorf("capture: listing the zalo connections to renew: %w", err)
	}
	var errs error
	for _, id := range live {
		// Each renewal is its own operation, so its audit row and event share an id.
		if _, err := r.renewOne(principal.WithCorrelationID(ctx, ids.NewV7()), workspace, id, renewWhenDue); err != nil {
			errs = errors.Join(errs, fmt.Errorf("capture: renewing zalo connection %s: %w", id, err))
		}
	}
	return errs
}

// zaloRenewalDue says when a renewal runs. A due one waits for the token to be
// due and skips a row another run holds. A renewal now is an admin's Check
// setup: it refuses a row another run holds (errZaloRenewalRunning).
type zaloRenewalDue bool

const (
	renewWhenDue zaloRenewalDue = false
	renewNow     zaloRenewalDue = true
)

// zaloRecentRenewal is how fresh a pair is when a renewal now keeps it. A
// check that soon after the last renewal reads the OA with that pair, so
// repeated checks do not each spend a refresh token.
const zaloRecentRenewal = 10 * time.Minute

// errZaloRenewalRunning is a renewal now that found another renewal of the
// same pair under way. Waiting for it could outlast the admin's request.
var errZaloRenewalRunning = errors.New("capture: another renewal of this zalo pair is running")

// zaloRenewal is what one locked renewal decided, applied after its
// transaction ends.
type zaloRenewal struct {
	oldRef, newRef keyvault.Ref
	// access is the renewed access token, held in memory for the setup check
	// that reads the Official Account with it.
	access    string
	expiresAt time.Time
	// refused says Zalo refused the refresh token.
	refused bool
	// spent says Zalo accepted the refresh token and issued a new pair, so the
	// old pair no longer works whatever else happened.
	spent bool
	// renewed says the transaction stored a new pair. A renewal now that found
	// a fresh pair holds that pair's access token unrenewed.
	renewed bool
	// early says a renewal now asked for a pair the pass would not renew yet.
	// Its failure leaves a working pair, so no renewal failure is recorded.
	early bool
}

func (r *ZaloRenewer) renewOne(ctx context.Context, workspace, id ids.UUID, due zaloRenewalDue) (zaloRenewal, error) {
	var done zaloRenewal
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		done, err = r.renewLocked(ctx, tx, workspace, id, due)
		return err
	})
	if done.refused {
		r.Log.WarnContext(ctx, "zalo: the refresh token was refused, so the connection needs a new authorization", "connection", id.String())
		return done, errors.Join(r.recordRefusal(ctx, id, connectorsapi.ZaloOAConnectionTokenRenewalRefusalGrantRefused),
			StopPollingChannelConnection(ctx, r.Pool, id, channelStatusReauthRequired, "zalo refused the refresh token"))
	}
	if !done.spent {
		if refusal, ok := unspentRefusal(ctx, err); ok && !done.early {
			err = errors.Join(err, r.recordRefusal(ctx, id, refusal))
		}
		return done, err
	}
	return done, r.settle(ctx, workspace, id, done, err)
}

// unspentRefusal classes a renewal that failed before Zalo spent the refresh
// token, so the pair still works and the next pass tries again. A renewal that
// met another one, or whose caller went away, failed at nothing to report.
func unspentRefusal(ctx context.Context, err error) (connectorsapi.ZaloOAConnectionTokenRenewalRefusal, bool) {
	switch {
	case err == nil, errors.Is(err, errZaloRenewalRunning), ctx.Err() != nil:
		return "", false
	case errors.Is(err, zalo.ErrRateLimited):
		return connectorsapi.ZaloOAConnectionTokenRenewalRefusalRateLimited, true
	case errors.Is(err, zalo.ErrUnreachable):
		return connectorsapi.ZaloOAConnectionTokenRenewalRefusalUnreachable, true
	}
	return connectorsapi.ZaloOAConnectionTokenRenewalRefusalRenewalFailed, true
}

// recordRefusal keeps why the last renewal failed on the connection, for the
// admin's row. The next renewal that keeps a pair clears it (recordZaloPairTx).
func (r *ZaloRenewer) recordRefusal(ctx context.Context, id ids.UUID, refusal connectorsapi.ZaloOAConnectionTokenRenewalRefusal) error {
	err := database.WithTx(ctx, r.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE channel_connection SET token_renewal_refusal = $2 WHERE id = $1 AND archived_at IS NULL`, id, string(refusal))
		if err == nil && tag.RowsAffected() != 1 {
			return apperrors.ErrNotFound
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("capture: recording why a zalo renewal failed: %w", err)
	}
	return nil
}

// zaloRenewalLifecycle names a renewal in the credential queue and its log lines.
const zaloRenewalLifecycle = "zalo-token-renewed"

// settle decides what a spent refresh token left behind (keyvault.Settle).
// When the row kept the old pair, Zalo's new pair is lost. The old one no
// longer works either, so the connection needs a new authorization.
func (r *ZaloRenewer) settle(ctx context.Context, workspace, id ids.UUID, done zaloRenewal, txErr error) error {
	rotation := keyvault.Rotation{Created: done.newRef, Retired: done.oldRef, Lifecycle: zaloRenewalLifecycle}
	outcome, err := keyvault.Settle(ctx, r.Vault, r.Log.With("connection", id.String()), workspace, rotation, txErr, r.inTx, func(ctx context.Context) (keyvault.Ref, error) {
		return r.credentialRef(ctx, id)
	})
	if outcome != keyvault.RotationDropped {
		return err
	}
	r.Log.ErrorContext(ctx, "zalo: Zalo issued new tokens that could not be stored, so the connection needs a new authorization", "connection", id.String(), "err", txErr)
	return errors.Join(txErr, r.recordRefusal(ctx, id, connectorsapi.ZaloOAConnectionTokenRenewalRefusalRenewalLost),
		StopPollingChannelConnection(ctx, r.Pool, id, channelStatusReauthRequired, "the renewed tokens could not be stored"))
}

// credentialRef reads which sealed credential the connection names now.
func (r *ZaloRenewer) credentialRef(ctx context.Context, id ids.UUID) (keyvault.Ref, error) {
	var ref string
	err := database.WithTx(ctx, r.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT credential_ref FROM channel_connection WHERE id = $1 FOR SHARE`, id).Scan(&ref)
	})
	return keyvault.Ref(ref), err
}

// zaloLockedRow is what renewLocked reads under the connection's row lock.
type zaloLockedRow struct {
	appID, tokenRef, eventsRef string
	// fresh says the pair was renewed within zaloRecentRenewal.
	fresh bool
}

// lockZaloRow takes the connection's row lock. A due renewal skips a row
// another run holds; a renewal now refuses it. found is false for a row that is
// gone, not connected, or skipped.
func lockZaloRow(ctx context.Context, tx pgx.Tx, id ids.UUID, due zaloRenewalDue) (row zaloLockedRow, found bool, err error) {
	lock := ` FOR UPDATE SKIP LOCKED`
	if due == renewNow {
		lock = ` FOR UPDATE NOWAIT`
	}
	err = tx.QueryRow(ctx, `
		SELECT channel_id, credential_ref, coalesce(events_credential_ref, ''),
		       coalesce(token_renewed_at > now() - `+quoteInterval(zaloRecentRenewal)+`, false) FROM channel_connection
		 WHERE id = $2 AND status = $3 AND archived_at IS NULL AND `+zaloRow+lock,
		zalo.Provider, id, channelStatusConnected).Scan(&row.appID, &row.tokenRef, &row.eventsRef, &row.fresh)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return row, false, nil
	case storekit.IsLockTimeout(err):
		return row, false, errZaloRenewalRunning
	}
	return row, err == nil, err
}

// renewLocked runs inside the transaction that holds the connection's row lock.
// A due renewal skips a token not due yet. A renewal now keeps a pair renewed
// moments ago and reads the OA with it.
func (r *ZaloRenewer) renewLocked(ctx context.Context, tx pgx.Tx, workspace, id ids.UUID, due zaloRenewalDue) (zaloRenewal, error) {
	row, found, err := lockZaloRow(ctx, tx, id, due)
	if !found {
		return zaloRenewal{}, err
	}
	ws := ids.From[ids.WorkspaceKind](workspace)
	tokens, err := unsealZalo[zaloTokens](ctx, r.Vault, tx, ws, row.tokenRef)
	if err != nil {
		return zaloRenewal{}, err
	}
	secrets, err := unsealZalo[zaloSecrets](ctx, r.Vault, tx, ws, row.eventsRef)
	if err != nil {
		return zaloRenewal{}, err
	}
	if due == renewWhenDue && tokens.ExpiresAt.Sub(r.Now()) > ZaloRenewWithin {
		return zaloRenewal{}, nil
	}
	if due == renewNow && row.fresh {
		return zaloRenewal{access: tokens.AccessToken, expiresAt: tokens.ExpiresAt}, nil
	}
	early := tokens.ExpiresAt.Sub(r.Now()) > ZaloRenewWithin
	pair, err := r.refresh(ctx, zalo.App{ID: row.appID, Secret: secrets.AppSecret}, tokens.RefreshToken)
	if errors.Is(err, zalo.ErrReauthRequired) {
		return zaloRenewal{refused: true}, nil
	}
	if err != nil {
		return zaloRenewal{early: early}, err
	}
	// From here Zalo has spent the old refresh token.
	renewed := zaloTokens{AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken, ExpiresAt: r.Now().Add(pair.ExpiresIn).UTC()}
	newRef, err := r.storeRenewedPair(ctx, tx, ws, id, renewed, due)
	if err == nil {
		err = keyvault.Retire(ctx, tx, keyvault.Ref(row.tokenRef), zaloRenewalLifecycle)
	}
	if err != nil {
		return zaloRenewal{newRef: newRef, spent: true}, err
	}
	return zaloRenewal{oldRef: keyvault.Ref(row.tokenRef), newRef: newRef, spent: true, renewed: true, access: renewed.AccessToken, expiresAt: renewed.ExpiresAt}, nil
}

// refresh ends SaveWithin before the caller's deadline, however long the steps
// before it took. A refresh with no time left is never sent, so no token is spent.
func (r *ZaloRenewer) refresh(ctx context.Context, app zalo.App, refreshToken string) (zalo.TokenPair, error) {
	if deadline, ok := ctx.Deadline(); ok && r.SaveWithin > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-r.SaveWithin))
		defer cancel()
	}
	return r.Client.Refresh(ctx, app, refreshToken)
}

// storeRenewedPair seals the pair Zalo issued and points the connection at it.
// The pass renews on its own; a renewal now is an admin's act, so it is audited.
func (r *ZaloRenewer) storeRenewedPair(ctx context.Context, tx pgx.Tx, ws ids.WorkspaceID, id ids.UUID, renewed zaloTokens, due zaloRenewalDue) (keyvault.Ref, error) {
	//nolint:gosec // G117: marshaled only to be sealed; no token is logged or reaches a client
	sealed, err := json.Marshal(renewed)
	if err != nil {
		return "", fmt.Errorf("encoding the renewed tokens: %w", err)
	}
	newRef, err := r.Vault.Put(ctx, ws, sealed)
	if err != nil {
		return "", fmt.Errorf("sealing the renewed tokens: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE channel_connection SET credential_ref = $2 WHERE id = $1 AND archived_at IS NULL`, id, string(newRef))
	if err != nil {
		return newRef, err
	}
	if tag.RowsAffected() != 1 {
		return newRef, apperrors.ErrNotFound
	}
	if err := recordZaloPairTx(ctx, tx, id, renewed); err != nil {
		return newRef, err
	}
	if due == renewNow {
		return newRef, auditLifecycle(ctx, tx, "update", channelConnectionObject, id,
			map[string]any{detailProvider: zalo.Provider, columnStatus: channelStatusConnected},
			map[string]any{detailProvider: zalo.Provider, columnStatus: channelStatusConnected, "credentials_renewed": true})
	}
	return newRef, nil
}

// recordZaloPairTx keeps when the access token of a pair just sealed expires.
// It marks the pair renewed now and clears the last refusal, the row's and its
// seat's. Every writer of a renewed pair calls it in the transaction that names
// the pair. So the row's times never describe a pair it no longer holds.
func recordZaloPairTx(ctx context.Context, tx pgx.Tx, id ids.UUID, pair zaloTokens) error {
	tag, err := tx.Exec(ctx, `UPDATE channel_connection SET token_expires_at = $2, token_renewed_at = now(), token_renewal_refusal = NULL
		 WHERE id = $1 AND archived_at IS NULL`,
		id, pair.ExpiresAt)
	if err != nil {
		return fmt.Errorf("capture: recording when the zalo token expires: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperrors.ErrNotFound
	}
	return forgetCredentialFailureTx(ctx, tx, id, classAuth)
}

// unsealZalo reads one sealed JSON value through the open transaction, so the
// read needs no second connection while the row lock is held.
func unsealZalo[T any](ctx context.Context, vault keyvault.Vault, tx pgx.Tx, ws ids.WorkspaceID, ref string) (T, error) {
	var out T
	sealed, err := vault.GetOn(ctx, tx, ws, keyvault.Ref(ref))
	if err == nil {
		err = json.Unmarshal(sealed, &out)
	}
	if err != nil {
		return out, fmt.Errorf("unsealing the connection's credentials: %w", err)
	}
	return out, nil
}
