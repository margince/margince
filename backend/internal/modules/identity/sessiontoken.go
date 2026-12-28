// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The session token itself: how one is minted, how it is stored, and how a
// presented one is reduced to the value the row holds. Split out of service.go
// because it is one concept with one rule — the raw token exists only in the
// response, and only its hash is ever written.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func insertSession(ctx context.Context, tx pgx.Tx, lifetimes SessionLifetimes, userID ids.UserID, tokenHash string, providerAuthenticated bool) error {
	// The device and address ride the context, not this signature: the login
	// handlers bind them, and a session opened with no request records NULL.
	origin := httpserver.RequestOriginFrom(ctx)
	if enabled, err := securityMonitoring(ctx, tx); err != nil {
		return err
	} else if !enabled {
		origin = httpserver.RequestOrigin{}
	}
	if err := reapDeadCredentials(ctx, tx, "session"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO session (user_id, token_hash, user_agent, ip, idle_expires_at, expires_at, provider_authenticated)
   VALUES (@user_id, @token, @agent, @ip::inet, now() + @idle::interval, now() + @absolute::interval, @provider)`,
		pgx.StrictNamedArgs{
			"user_id": userID, "token": tokenHash, "agent": origin.UserAgent, "ip": origin.IP,
			"idle": lifetimes.Idle.String(), "absolute": lifetimes.Absolute.String(), "provider": providerAuthenticated,
		})
	return err
}

// callingSession is what a replacement session inherits from the one it replaces.
type callingSession struct {
	// remaining is how long the session has left, by the database clock.
	remaining             time.Duration
	providerAuthenticated bool
}

// lockCallingSession reads and locks the live session the caller was
// authenticated from. held is false when the caller has none.
func lockCallingSession(ctx context.Context, tx pgx.Tx, userID ids.UserID) (callingSession, bool, error) {
	var out callingSession
	var seconds float64
	id, ok := identityFrom(ctx)
	if !ok || id.sessionHash == "" {
		return out, false, nil
	}
	err := tx.QueryRow(ctx,
		`SELECT floor(extract(epoch FROM expires_at - now()))::float8, provider_authenticated FROM session
		  WHERE token_hash = $1 AND user_id = $2 AND revoked_at IS NULL
		    AND now() < idle_expires_at AND now() < expires_at
		  FOR UPDATE`,
		id.sessionHash, userID).Scan(&seconds, &out.providerAuthenticated)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	// Never zero: a session must end after it begins.
	out.remaining = max(time.Duration(seconds)*time.Second, time.Second)
	return out, err == nil, err
}

// continueSession inserts a session that ends no later than prior did.
func continueSession(ctx context.Context, tx pgx.Tx, lifetimes SessionLifetimes, userID ids.UserID, tokenHash string, prior callingSession) error {
	lifetimes.Absolute = min(lifetimes.Absolute, prior.remaining)
	lifetimes.Idle = min(lifetimes.Idle, prior.remaining)
	return insertSession(ctx, tx, lifetimes, userID, tokenHash, prior.providerAuthenticated)
}

// mintSessionToken returns the raw cookie value and the hash the database
// stores. The raw token never reaches the database (ADR-0043).
func mintSessionToken() (raw, hash string, err error) {
	return storekit.MintToken()
}

func hashToken(raw string) string { return storekit.TokenHash(raw) }
