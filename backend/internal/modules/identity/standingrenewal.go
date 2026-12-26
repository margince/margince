// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// A member who allowed a scheduled agent keeps it for as long as they use the
// product. Each time they prove who they are, the passport behind their standing
// yes gets a new end date. A member who stops signing in is prepared for until
// that date and no longer.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/agentgrant"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// auditFieldExpiresAt names the one field a renewal changes.
const auditFieldExpiresAt = "expires_at"

const (
	// standingGrace is how long a standing passport outlives the longest browser
	// session. A session that ends on a Friday evening leaves the member until
	// the Friday after to sign in again before anything stops.
	standingGrace = 7 * 24 * time.Hour
	// standingRenewalStep keeps a member who proves themselves many times a day
	// from writing the same renewal many times.
	standingRenewalStep = 24 * time.Hour
)

// WithStandingGrants binds the store of the members' standing answers.
func (s *Service) WithStandingGrants(store agentgrant.Store) *Service {
	s.standingGrants = store
	s.onProof = s.renewStandingGrants
	return s
}

// proved runs what a member's proof of who they are sets off. It goes through a
// field, so backend/gates still lists each sign-in as an entry without a grant.
func (s *Service) proved(ctx context.Context, tx pgx.Tx, member ids.UserID) {
	if s.onProof != nil {
		s.onProof(ctx, tx, member)
	}
}

// standingLifetime is how long a standing passport lives after its member proved
// who they are. It outlives every session this installation opens, up to the
// longest a passport may live.
func (s *Service) standingLifetime() time.Duration {
	return min(max(defaultPassportTTL, s.sessionLifetimes().Absolute)+standingGrace, maxPassportTTL)
}

// HoldMember takes the member's own row before their answers and passports. Every
// writer of the two does, so they follow one another and never wait in a circle.
func HoldMember(ctx context.Context, tx pgx.Tx, member ids.UserID) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM app_user WHERE id = $1 FOR NO KEY UPDATE`, member); err != nil {
		return fmt.Errorf("identity: holding the member: %w", err)
	}
	return nil
}

// renewStandingGrants keeps what the member allowed running, in the transaction
// that just proved who they are. A renewal that fails is undone by itself and
// reported. It never stops anybody from signing in.
func (s *Service) renewStandingGrants(ctx context.Context, tx pgx.Tx, member ids.UserID) {
	proven := auth.WithSessionProof(selfActorCtx(ctx, member), true)
	if err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
		return s.renewStandingTx(proven, tx, member)
	}); err != nil {
		slog.ErrorContext(ctx, "renewing what a member allowed to run", "user_id", member.String(), "err", err)
	}
}

func (s *Service) renewStandingTx(ctx context.Context, tx pgx.Tx, member ids.UserID) error {
	if err := HoldMember(ctx, tx, member); err != nil {
		return err
	}
	// Somebody else chose this password. The member's own change of it renews.
	var chosenForThem bool
	if err := tx.QueryRow(ctx, `SELECT must_change_password FROM app_user WHERE id = $1`, member).Scan(&chosenForThem); err != nil || chosenForThem {
		return err
	}
	if err := refuseWhileHoldingArchivedRole(ctx, tx, member); err != nil {
		if errors.Is(err, errArchivedRoleHeld) {
			return nil
		}
		return err
	}
	var renewed bool
	for _, spec := range slices.Sorted(maps.Keys(grantScopes)) {
		moved, err := s.renewStandingGrant(ctx, tx, member, spec)
		if err != nil {
			return fmt.Errorf("%s: %w", spec, err)
		}
		renewed = renewed || moved
	}
	if !renewed {
		return nil
	}
	return s.standingGrants.ResumedTx(ctx, tx)
}

// renewStandingGrant renews one standing yes. It leaves alone a passport that
// somebody ended by itself. It also leaves one that no longer covers what the
// agent needs, because more rights take a new yes.
func (s *Service) renewStandingGrant(ctx context.Context, tx pgx.Tx, member ids.UserID, spec string) (bool, error) {
	answer, found, err := s.standingGrants.MyAnswerTx(ctx, tx, spec)
	if err != nil || !found || answer.State != agentgrant.StateGranted || answer.PassportID == nil ||
		!credentialFundsAgent(spec, answer.PassportScopes) {
		return false, err
	}
	var revoked *time.Time
	var endedWithCredentials bool
	var expires, now, until time.Time
	lifetime := s.standingLifetime()
	if err := tx.QueryRow(ctx, `
		SELECT revoked_at, revoked_with_credentials, expires_at, now() FROM passport WHERE id = $1 FOR UPDATE`,
		answer.PassportID).Scan(&revoked, &endedWithCredentials, &expires, &now); err != nil {
		return false, fmt.Errorf("reading the standing passport: %w", err)
	}
	ended, owed := revoked != nil, expires.Before(now.Add(lifetime-standingRenewalStep))
	switch {
	case ended && !endedWithCredentials, !ended && !owed:
		return false, nil
	case ended:
		// The old password took the passport with it. The member has proved who
		// they are with the new one, so their yes gets a passport of its own.
		passport, err := s.issueStandingPassport(ctx, tx, Identity{UserID: member}, answer)
		if err != nil {
			return false, err
		}
		return true, s.standingGrants.RenewAnswerTx(ctx, tx, spec, passport)
	}
	if err := tx.QueryRow(ctx, `UPDATE passport SET expires_at = now() + $2::interval WHERE id = $1 RETURNING expires_at`,
		answer.PassportID, lifetime.String()).Scan(&until); err != nil {
		return false, fmt.Errorf("moving the end of the standing passport: %w", err)
	}
	_, err = storekit.Audit(ctx, tx, "update", "passport", answer.PassportID.UUID,
		map[string]any{auditFieldExpiresAt: expires}, map[string]any{auditFieldExpiresAt: until})
	return err == nil, err
}
