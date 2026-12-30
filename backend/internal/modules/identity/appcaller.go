// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// AppCaller is one caller an installed chat app vouches for on one call. It
// holds the app's issuer, the app's own id for the caller, and the address the
// app has verified. The caller has checked the app's signature already.
type AppCaller struct {
	Issuer  string
	Subject string
	Email   string
	// Label names the app on the passport the member sees in their settings.
	Label string
}

// ErrNoSeat is an app caller whose address belongs to no live member.
var ErrNoSeat = errors.New("identity: no live member has this address")

// appPassportScopes are the verbs an app passport carries. The member's own
// grants still bound every call, as they bound any passport.
var appPassportScopes = []string{string(principal.ScopeRead), string(principal.ScopeWrite), string(principal.ScopeSend)}

// columns is the pair the passport row stores, nil for a passport no app holds.
func (c *AppCaller) columns() (issuer, subject *string) {
	if c == nil {
		return nil, nil
	}
	return &c.Issuer, &c.Subject
}

// appBinding is the newest passport an app caller holds.
type appBinding struct {
	id         ids.PassportID
	onBehalfOf ids.UserID
	revoked    bool
	expired    bool
}

// agentAppCallerPredicate finds the passport by its id, and only while the
// address the app vouches for is still the member's login.
var agentAppCallerPredicate = `p.id = $1 AND ` + storekit.SeatLoginIsSQL("u", "$2", "$3")

// AuthenticateAppCaller resolves an app caller to the passport it acts
// through. The first call mints that passport for the member whose login is
// the vouched address; later calls find it by issuer and subject. A revoked
// passport stays refused, and so does a passport whose member no longer has
// the vouched address. An address no live member holds answers ErrNoSeat.
func (s *Service) AuthenticateAppCaller(ctx context.Context, c AppCaller) (AgentIdentity, error) {
	var a AgentIdentity
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		b, found, err := newestAppBinding(ctx, tx, c)
		if err != nil {
			return err
		}
		if !found || b.expired {
			// Taken before the second read, so two first calls mint one passport.
			if err := lockAuthorization(ctx, tx); err != nil {
				return err
			}
			if b, found, err = newestAppBinding(ctx, tx, c); err != nil {
				return err
			}
		}
		if found && b.revoked {
			return apperrors.ErrNotFound
		}
		if !found || b.expired {
			if b.id, err = mintAppPassport(ctx, tx, c, b, found); err != nil {
				return err
			}
		}
		if a, err = s.authenticateAgentWhere(ctx, tx, agentAppCallerPredicate, b.id, typedLoginAddress(c.Email), owndomain.OfAddress(c.Email)); err != nil {
			return err
		}
		return touchPassport(ctx, tx, a.PassportID)
	})
	if err != nil {
		return AgentIdentity{}, err
	}
	return a, nil
}

// newestAppBinding reads the newest passport this caller holds, revoked or not.
func newestAppBinding(ctx context.Context, tx pgx.Tx, c AppCaller) (appBinding, bool, error) {
	var b appBinding
	var revokedAt *time.Time
	err := tx.QueryRow(ctx, `
		SELECT id, on_behalf_of, revoked_at, expires_at <= now() FROM passport
		 WHERE app_issuer = $1 AND app_subject = $2
		 ORDER BY created_at DESC, id DESC LIMIT 1`, c.Issuer, c.Subject).
		Scan(&b.id, &b.onBehalfOf, &revokedAt, &b.expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return appBinding{}, false, nil
	}
	if err != nil {
		return appBinding{}, false, fmt.Errorf("identity: reading an app caller's passport: %w", err)
	}
	b.revoked = revokedAt != nil
	return b, true, nil
}

// LiveMemberBySignIn finds the live human member who signs in with email, matched
// as sign-in matches it, with their user ID and seat type. No such member is ErrNoSeat.
func LiveMemberBySignIn(ctx context.Context, tx pgx.Tx, email string) (Identity, error) {
	var member Identity
	err := tx.QueryRow(ctx,
		`SELECT u.id, u.seat_type FROM app_user u
		 WHERE `+LiveMemberSQL("u")+` AND NOT u.is_agent AND `+storekit.SeatLoginIsSQL("u", "$1", "$2")+`
		 `+storekit.SeatLoginPrefersTypedSQL("u", "$1"),
		typedLoginAddress(email), owndomain.OfAddress(email)).Scan(&member.UserID, &member.SeatType)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, ErrNoSeat
	}
	return member, err
}

// mintAppPassport mints the passport for the member whose login is the vouched
// address. A renewal keeps the member the expired passport was minted for, so
// an address that moved to someone else is refused rather than rebound. It also
// keeps the work areas the member limited it to, as an OAuth grant does.
func mintAppPassport(ctx context.Context, tx pgx.Tx, c AppCaller, expired appBinding, renewing bool) (ids.PassportID, error) {
	member, err := LiveMemberBySignIn(ctx, tx, c.Email)
	if errors.Is(err, ErrNoSeat) {
		return ids.PassportID{}, ErrNoSeat
	}
	if err != nil {
		return ids.PassportID{}, fmt.Errorf("identity: finding the member an app vouches for: %w", err)
	}
	if renewing && member.UserID != expired.onBehalfOf {
		return ids.PassportID{}, apperrors.ErrNotFound
	}
	ttl := maxPassportTTL
	in := IssuePassportInput{Label: &c.Label, Scopes: appPassportScopes, TTL: &ttl, App: &c}
	if renewing {
		if in.Areas, err = expiredPassportAreas(ctx, tx, expired.id); err != nil {
			return ids.PassportID{}, err
		}
	}
	issued, err := mintPassport(ctx, tx, member, in, nil)
	if err != nil {
		return ids.PassportID{}, err
	}
	return issued.ID, nil
}

// expiredPassportAreas reads the areas of the passport being renewed. It holds
// the row lock SetPassportAreas takes, so a limit committed during the renewal
// is carried over.
func expiredPassportAreas(ctx context.Context, tx pgx.Tx, id ids.PassportID) (principal.WorkAreas, error) {
	var column []string
	if err := tx.QueryRow(ctx, `SELECT work_areas FROM passport WHERE id = $1 FOR UPDATE`, id).Scan(&column); err != nil {
		return principal.WorkAreas{}, fmt.Errorf("identity: reading the work areas of a passport being renewed: %w", err)
	}
	return areasFromColumn(column), nil
}

// ErrAppBindingLive refuses to release a passport that is still live: the
// binding is released only after the passport was revoked.
var ErrAppBindingLive = errors.New("identity: revoke the passport before allowing its chat user again")

// ReleaseAppBinding lets a chat app's user be bound again after their passport
// was revoked. The passport stays revoked and only stops naming the user. Their
// next call mints a fresh passport under the same checks as a first one.
func (s *Service) ReleaseAppBinding(ctx context.Context, id Identity, passportID ids.PassportID) error {
	ctx = actorCtx(ctx, id)
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		var onBehalfOf ids.UserID
		var revokedAt *time.Time
		var issuer, subject *string
		err := tx.QueryRow(ctx, `SELECT on_behalf_of, revoked_at, app_issuer, app_subject FROM passport
			WHERE id = $1 FOR UPDATE`, passportID).Scan(&onBehalfOf, &revokedAt, &issuer, &subject)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mayManagePassport(ctx, tx, s.rbac, id, onBehalfOf); err != nil {
			return err
		}
		// A release lets the chat user be bound again, which gives access back.
		// Unlike a revocation, a colleague's release therefore needs a recent sign-in.
		if onBehalfOf != id.UserID {
			if err := auth.Require(ctx, objectUserAdmin, principal.ActionUpdate); err != nil {
				return err
			}
		}
		if issuer == nil {
			return apperrors.ErrNotFound
		}
		if revokedAt == nil {
			return ErrAppBindingLive
		}
		if _, err := tx.Exec(ctx, `UPDATE passport SET app_issuer = NULL, app_subject = NULL WHERE id = $1`, passportID); err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "update", "passport", passportID.UUID,
			map[string]any{"app_issuer": *issuer, "app_subject": *subject}, map[string]any{"app_issuer": nil, "app_subject": nil})
		return err
	})
}
