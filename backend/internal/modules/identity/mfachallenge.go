// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The second half of an MFA sign-in. A password login that lands on a member
// with an active factor mints no session; it stops with errMFARequired, the
// handler hands back a signed challenge, and the member returns it here with a
// code. The challenge is stateless to VERIFY — an HMAC the composition root
// signs — but single-use to SPEND: each carries a random nonce, consumed in the
// session-minting transaction, so one challenge opens at most one session.

import (
	"context"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// errMFARequired stops a password login one step short of a session: the
// credentials were right, but the member owes a second factor. It is not a
// failure — the handler answers it with a 202 challenge, not a 401.
var errMFARequired = errors.New("identity: a second factor is required")

// mfaChallengeTTL bounds how long a 202 challenge is good for. Short, because it
// is minted the instant the password verifies and spent seconds later; a stale
// one is a replay window with no reason to stay open.
const mfaChallengeTTL = 5 * time.Minute

// spentChallengeReapLimit bounds the opportunistic sweep of expired
// spent-challenge nonces. Each completion deletes at most this many dead rows
// in its own transaction — enough to keep the table bounded at any plausible
// login rate without ever turning one sign-in into an unbounded scan.
const spentChallengeReapLimit = 100

// MFAChallengeSigner signs the token that stands in for "this member passed the
// password step and owes a second factor". Defined here so identity never
// imports compose — the HMAC and its key live in the composition root, the same
// arrangement OIDCStateSigner uses. Every minted token carries a fresh random
// nonce (jti); Verify returns it so the service can spend it exactly once.
type MFAChallengeSigner interface {
	Sign(challenge MFAChallenge, ttl time.Duration) (token string, err error)
	Verify(token string) (MFAChallenge, error)
	// KeyEpoch keys a credential epoch with the signing key. The challenge is
	// readable by its holder, so it carries only this keyed value.
	KeyEpoch(material string) string
}

// MFAChallenge is what a signed challenge binds. Sign mints the Jti; Verify
// returns it. Epoch is the keyed credential epoch the challenge was issued under.
type MFAChallenge struct {
	UserID string
	Jti    string
	Epoch  string
}

// challengeOwed is the password step's answer when the member owes a second
// factor. It matches errMFARequired and carries the challenge to sign.
type challengeOwed struct{ challenge MFAChallenge }

func (c *challengeOwed) Error() string        { return errMFARequired.Error() }
func (c *challengeOwed) Is(target error) bool { return target == errMFARequired }

// challengeFor builds the challenge a sign-in stops at, under the member's
// current credential epoch.
func (s *Service) challengeFor(ctx context.Context, tx pgx.Tx, userID ids.UserID) (*challengeOwed, error) {
	epoch, err := s.credentialEpoch(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	return &challengeOwed{challenge: MFAChallenge{UserID: userID.String(), Epoch: epoch}}, nil
}

// credentialEpoch is a keyed value over the member's password, factor and
// status. A challenge issued under an older epoch cannot be completed.
//
// Status is the newest audit row that changed it. If retention purges that
// row, the epoch moves and an open challenge is refused, which fails safe.
func (s *Service) credentialEpoch(ctx context.Context, tx pgx.Tx, userID ids.UserID) (string, error) {
	if s.challengeEpochKey == nil {
		return "", nil
	}
	var passwordHash, statusChange string
	var enrolledAt *time.Time
	err := tx.QueryRow(ctx,
		`SELECT coalesce(u.password_hash, ''), m.created_at,
		        coalesce((SELECT a.id::text FROM audit_log a
		                   WHERE a.entity_type = 'user' AND a.entity_id = u.id AND a.after ? 'status'
		                   ORDER BY a.occurred_at DESC, a.id DESC LIMIT 1), '')
		   FROM app_user u
		   LEFT JOIN user_mfa m ON m.user_id = u.id
		  WHERE u.id = $1`, userID).Scan(&passwordHash, &enrolledAt, &statusChange)
	if err != nil {
		return "", err
	}
	material := passwordHash + "\x00" + statusChange + "\x00"
	if enrolledAt != nil {
		material += enrolledAt.UTC().Format(time.RFC3339Nano)
	}
	return s.challengeEpochKey(material), nil
}

// lockChallengedFactor locks what a second-factor attempt reads, in one order:
// the member row, then the factor row. Under both, the epoch cannot move
// between this check and the code check. It reports whether the challenge
// still stands. Deactivation and factor removal take the same rows, so they
// wait for this attempt to commit.
func (s *Service) lockChallengedFactor(ctx context.Context, tx pgx.Tx, userID ids.UserID, challenge MFAChallenge, device string) (lockoutState, lockedFactor, bool, error) {
	lock, err := lockSecondFactorStreak(ctx, tx, userID)
	if err != nil {
		return lockoutState{}, lockedFactor{}, false, err
	}
	if lock.locked(s.now()) {
		vouched, vouchErr := s.deviceVouches(ctx, tx, userID, device)
		if vouchErr != nil {
			return lockoutState{}, lockedFactor{}, false, vouchErr
		}
		if !vouched {
			return lockoutState{}, lockedFactor{}, false, errAccountLocked
		}
	}
	factor, err := lockFactor(ctx, tx, userID)
	if err != nil {
		return lockoutState{}, lockedFactor{}, false, err
	}
	epoch, err := s.credentialEpoch(ctx, tx, userID)
	if err != nil {
		return lockoutState{}, lockedFactor{}, false, err
	}
	if s.challengeLocked != nil {
		s.challengeLocked()
	}
	stands := epoch != "" && subtle.ConstantTimeCompare([]byte(epoch), []byte(challenge.Epoch)) == 1
	return lock, factor, stands, nil
}

// checkChallengedCode checks the code on a challenge that still stands. On one
// that does not, it still opens the secret and checks the code, writing nothing.
// So the refusal costs what a wrong code costs, and spends no step or recovery
// code.
func (s *Service) checkChallengedCode(ctx context.Context, tx pgx.Tx, wsID ids.WorkspaceID, userID ids.UserID, factor lockedFactor, stands bool, code string) (bool, error) {
	if stands {
		return s.verifyLockedFactor(ctx, tx, wsID, userID, factor, code)
	}
	_, _, err := s.totpMatches(ctx, tx, wsID, factor, code)
	return false, err
}

// WithAdmissionSettings injects the reader of the settings Authenticate applies,
// read at admission so an admin turning require-MFA on takes effect without a
// restart. Unset leaves MFA optional.
func (s *Service) WithAdmissionSettings(fn func(ctx context.Context, tx pgx.Tx) (AdmissionSettings, error)) *Service {
	s.admissionSettings = fn
	return s
}

// admission reads the settings Authenticate applies in the caller's
// transaction. An unwired reader leaves MFA "not required"; a read that fails
// propagates, so a policy outage confines rather than silently admits.
//
// A service with no vault also answers "not required". With no seal there is
// no enrolment, so confining a member would lock them out with no way back in.
// Startup reports the misconfiguration; admission must not make it a lockout.
func (s *Service) admission(ctx context.Context, tx pgx.Tx) (AdmissionSettings, error) {
	if s.admissionSettings == nil {
		allowed, err := IndividualPerformanceTx(ctx, tx)
		return AdmissionSettings{IndividualPerformance: allowed}, err
	}
	applied, err := s.admissionSettings(ctx, tx)
	if err != nil {
		return AdmissionSettings{}, err
	}
	applied.RequireMFA = applied.RequireMFA && s.vault != nil
	return applied, nil
}

// CompleteMFAChallenge verifies a second factor for a member the password step
// already identified — via the signed challenge the handler checked — and mints
// the session that password-plus-factor earns. Pre-auth by construction: the
// challenge token is the authorization, so there is no principal to gate on,
// the same posture checkCredentials has on the password path. A wrong code is a
// neutral errBadMFACode, and so is a challenge nonce that was already spent.
//
// Everything the response needs — the session row, the audit fact, the spent
// nonce and the member's resolved Identity — commits or rolls back as ONE
// transaction. Resolving the identity afterwards (as a fresh Authenticate
// would) could fail AFTER the commit, answering the member an error while a
// live session and a success audit row already exist.
//
// The code is a six-digit secret, so guesses are capped per account, durably.
// The transaction first takes the member row FOR UPDATE and refuses while the
// account lockout holds. A wrong code commits its failure into that same
// streak. Concurrent guesses queue on the row lock, and each sees every failure
// before it. So neither parallel requests nor a pile of fresh challenges buys
// more than the lockout threshold. A wrong code leaves the nonce unspent, so the
// member can retype a mistyped code on the same challenge.
func (s *Service) CompleteMFAChallenge(ctx context.Context, userID ids.UserID, challenge MFAChallenge, code, device string) (Identity, LoginSession, error) {
	jti := challenge.Jti
	wsID, live, err := s.liveCompany(ctx)
	if err != nil {
		return Identity{}, LoginSession{}, err
	}
	if !live {
		return Identity{}, LoginSession{}, ErrBadCredentials
	}
	if jti == "" {
		// A signer that mints no nonce cannot make its challenges single-use;
		// refuse rather than admit an infinitely replayable token.
		return Identity{}, LoginSession{}, errBadMFACode
	}
	token, tokenHash, err := mintSessionToken()
	if err != nil {
		return Identity{}, LoginSession{}, err
	}
	var id Identity
	var deviceProof string
	err = s.attemptTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		lock, factor, stands, err := s.lockChallengedFactor(ctx, tx, userID, challenge, device)
		if err != nil {
			return err
		}
		verified, err := s.checkChallengedCode(ctx, tx, wsID, userID, factor, stands, code)
		if err != nil {
			return err
		}
		if !verified {
			return s.recordFailedSecondFactor(ctx, tx, userID, lock)
		}
		if err := spendMFAChallenge(ctx, tx, jti); err != nil {
			return err
		}
		if err := resetLockoutStreak(ctx, tx, userID, lock); err != nil {
			return err
		}
		if err := insertSession(ctx, tx, s.sessionLifetimes(), userID, tokenHash, false); err != nil {
			return err
		}
		if err := auditLogin(ctx, tx, userID, "password + second factor login"); err != nil {
			return err
		}
		var proofErr error
		deviceProof, proofErr = s.issueDeviceProof(ctx, tx, userID)
		if proofErr != nil {
			return proofErr
		}
		var idErr error
		id, idErr = signedInIdentity(ctx, tx, s.rbac, wsID, userID)
		return idErr
	})
	if err != nil {
		return Identity{}, LoginSession{}, err
	}
	return id, LoginSession{Token: token, DeviceProof: deviceProof}, nil
}

// lockSecondFactorStreak reads the member's lockout streak under the app_user row
// lock that serializes every second-factor attempt on the account. A member who
// stopped being live is refused as neutrally as a wrong code.
func lockSecondFactorStreak(ctx context.Context, tx pgx.Tx, userID ids.UserID) (lockoutState, error) {
	var lock lockoutState
	err := tx.QueryRow(ctx,
		`SELECT failed_login_count, locked_until, updated_at FROM app_user
		  WHERE id = $1 AND `+LiveMemberSQL("")+`
		  FOR UPDATE`, userID).
		Scan(&lock.FailedCount, &lock.LockedUntil, &lock.LastFailure)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockoutState{}, errBadMFACode
	}
	return lock, err
}

// proveSecondFactor checks a code on the member row the caller holds FOR UPDATE.
// A locked account is refused, and a wrong code counts into that lock.
func (s *Service) proveSecondFactor(ctx context.Context, tx pgx.Tx, wsID ids.WorkspaceID, userID ids.UserID, lock lockoutState, code string) error {
	if lock.locked(s.now()) {
		return errAccountLocked
	}
	verified, err := s.verifyMFA(ctx, tx, wsID, userID, code)
	if err != nil {
		return err
	}
	if !verified {
		return s.recordFailedSecondFactor(ctx, tx, userID, lock)
	}
	return nil
}

// recordFailedSecondFactor counts a wrong code against the lockout streak the
// password shares, leaves the evidence, and answers the counted refusal.
func (s *Service) recordFailedSecondFactor(ctx context.Context, tx pgx.Tx, userID ids.UserID, lock lockoutState) error {
	lockedNow, err := s.countFailure(ctx, tx, userID, lock)
	if err != nil {
		return err
	}
	detail := "wrong second-factor code"
	if lockedNow {
		detail = "wrong second-factor code; the account is now locked"
	}
	if err := logAuthEvent(ctx, tx, userID, "mfa_challenge_failed", detail); err != nil {
		return err
	}
	return countedRefusal{errBadMFACode}
}

// spendMFAChallenge consumes a challenge's one-time nonce: the first completion
// inserts it, and any later presentation of the same challenge collides and is
// refused with the same neutral errBadMFACode a wrong code earns. The row's
// expires_at is an upper bound on how long the ledger must remember the nonce
// (past the signature's own TTL a replay cannot verify anyway), taken from the
// database clock like every other deadline this package writes. The bounded
// sweep of expired nonces rides the same transaction rather than a job: a
// dedicated reaper for rows that die within minutes would be machinery without
// a tenant.
func spendMFAChallenge(ctx context.Context, tx pgx.Tx, jti string) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM mfa_challenge_spent
		  WHERE jti IN (SELECT jti FROM mfa_challenge_spent WHERE expires_at < now() LIMIT $1)`,
		spentChallengeReapLimit); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`INSERT INTO mfa_challenge_spent (jti, expires_at) VALUES ($1, now() + $2::interval)
		 ON CONFLICT (jti) DO NOTHING`,
		jti, mfaChallengeTTL.String())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errBadMFACode
	}
	return nil
}

// signedInIdentity assembles the Identity a fresh sign-in answers with, inside
// the caller's transaction — the same shape Login builds inline (which reads
// the member row through its credential check, so the two cannot share one
// query). A member who stopped being live between the password step and the
// second factor is refused as neutrally as a wrong code: the challenge outlives
// the standing it was minted under, and must not out-vote it.
func signedInIdentity(ctx context.Context, tx pgx.Tx, rbac RbacObjects, wsID ids.WorkspaceID, userID ids.UserID) (Identity, error) {
	id, err := liveMemberIdentity(ctx, tx, rbac, wsID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, errBadMFACode
	}
	return id, err
}

// liveMemberIdentity reads a live member's Identity inside the caller's
// transaction, answering pgx.ErrNoRows when the member is not live.
func liveMemberIdentity(ctx context.Context, tx pgx.Tx, rbac RbacObjects, wsID ids.WorkspaceID, userID ids.UserID) (Identity, error) {
	id := Identity{UserID: userID, WorkspaceID: wsID}
	err := tx.QueryRow(ctx,
		`SELECT email, display_name, seat_type FROM app_user
		  WHERE id = $1 AND `+LiveMemberSQL("")+``,
		userID).Scan(&id.Email, &id.DisplayName, &id.SeatType)
	if err != nil {
		return Identity{}, err
	}
	if err := readSeatProfile(ctx, tx, &id); err != nil {
		return Identity{}, err
	}
	if id.Roles, id.Teams, id.Permissions, err = loadGrants(ctx, tx, rbac, userID); err != nil {
		return Identity{}, err
	}
	// Coalesced to empty for the reason Login's read is: failing on an unnamed
	// installation would answer a correct second factor with a 500.
	id.WorkspaceName, err = InstallationNameOf(ctx, tx)
	return id, err
}
