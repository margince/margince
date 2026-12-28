// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// Failed-login lockout (formulas-and-rules §27, knobs RC-17): a pure
// state machine over app_user.failed_login_count/locked_until, applied
// inside the failure transaction, so a fixed test clock reproduces every
// transition without a database.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/identity/internal/password"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RC-17 knobs (formulas-and-rules §27: LOCKOUT_THRESHOLD / WINDOW_MIN /
// DURATION_MIN = 5 / 15 / 15).
const (
	lockoutThreshold = 5
	lockoutWindow    = 15 * time.Minute
	lockoutDuration  = 15 * time.Minute
)

// lockoutState mirrors app_user's lockout columns, with updated_at as LastFailure. Any other write
// between failures, such as a profile edit or another sign-in's session reap, only stretches the window.
type lockoutState struct {
	FailedCount int
	LastFailure time.Time
	LockedUntil *time.Time
}

// locked reports whether the account refuses login at now (§27: refuse
// while now < locked_until, whatever the password).
func (s lockoutState) locked(now time.Time) bool {
	return s.LockedUntil != nil && now.Before(*s.LockedUntil)
}

// fail folds one failed attempt into the state (§27.1). A failure older
// than the window restarts the streak at 1 — a slow drip never
// accumulates to a lock — and reaching the threshold sets locked_until.
func (s lockoutState) fail(now time.Time) lockoutState {
	count := s.FailedCount + 1
	if !s.LastFailure.IsZero() && now.Sub(s.LastFailure) > lockoutWindow {
		count = 1
	}
	next := lockoutState{FailedCount: count, LastFailure: now, LockedUntil: s.LockedUntil}
	if count >= lockoutThreshold {
		until := now.Add(lockoutDuration)
		next.LockedUntil = &until
	}
	return next
}

// errAccountLocked signals a §27 lock from checkCredentials. It is a
// distinct sentinel from ErrBadCredentials so the Login path can refuse a
// locked account WITHOUT running recordFailedLogin — a probe against a
// locked account must not extend its own lock or churn the audit (an
// attacker-drivable DoS, and a distinct audit/timing cadence would itself
// leak account existence). It is NEVER surfaced to the client: Login
// translates it to ErrBadCredentials, so a locked account and an unknown
// email are one indistinguishable 401 with equalized timing — no
// account-existence oracle (F-005). A distinguishable 403 "account locked"
// before password verification was exactly that oracle.
var errAccountLocked = errors.New("crmauth: account locked")

// loginCredentials is the account a verified password attempt resolved, and
// the device proof that login hands the browser.
type loginCredentials struct {
	UserID      ids.UserID
	DisplayName string
	SeatType    string
	DeviceProof string
}

// checkCredentials resolves email+password to the account allowed to
// open a session, applying the login gates in refusal order: status,
// then the §27 lock, then the password itself. A verified login resets
// the §27 streak in the same transaction. device is the proof the browser
// presented, empty when it presented none (see logindevice.go).
//
// Two DIFFERENT gates refuse cases that look alike, and it is worth
// naming which does what. `status = 'active'` refuses a suspended or
// deactivated member, and an INVITED one — an invitation nobody has
// redeemed is not an account that may sign in. The NULL `password_hash`
// refuses the AGENT SEAT, which is seeded `active` by construction and
// must never be a thing that signs in, and it falls to the same decoy
// branch below. Remove that branch believing the status check covers
// everything and the agent seat becomes reachable.
func (s *Service) checkCredentials(ctx context.Context, tx pgx.Tx, email, plaintext, device string) (loginCredentials, error) {
	var account loginCredentials
	var hash *string
	var lock lockoutState
	err := tx.QueryRow(ctx,
		`SELECT u.id, u.password_hash, u.display_name, u.seat_type, u.failed_login_count, u.locked_until, u.updated_at
		 FROM app_user u
		 WHERE `+storekit.SeatLoginIsSQL("u", "$1", "$2")+` AND `+LiveMemberSQL("u")+`
		 `+storekit.SeatLoginPrefersTypedSQL("u", "$1")+`
		 FOR NO KEY UPDATE`,
		typedLoginAddress(email), owndomain.OfAddress(email)).Scan(&account.UserID, &hash, &account.DisplayName, &account.SeatType,
		&lock.FailedCount, &lock.LockedUntil, &lock.LastFailure)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && hash == nil) {
		//craft:ignore swallowed-errors the decoy verification exists only to equalize timing; its result is meaningless by design
		_ = password.Verify(plaintext, decoyHash) // equal work on both paths
		return loginCredentials{}, s.refuseLogin(ctx, tx, email)
	}
	if err != nil {
		return loginCredentials{}, err
	}
	// §27: while locked, even the correct password is refused — the
	// check sits before Verify so attempts during the lock neither
	// succeed nor extend the streak. The refusal must be INDISTINGUISHABLE
	// from bad credentials, so run the decoy verify here too: the locked
	// path then does the same Argon2 work as the unknown-email and
	// wrong-password paths, and Login renders all three as one 401.
	//
	// The one exemption is a browser holding a proof this account issued it
	// under its current password: that browser has signed in before, so its
	// owner is not the one guessing, and the lock must not be a way for
	// somebody else to keep them out. It is judged on its password below —
	// the same Argon2 work the decoy does — and a wrong one still counts.
	// A proof for any other account, or none, changes nothing.
	if lock.locked(s.now()) {
		vouched, vouchErr := s.deviceVouchesUnder(ctx, tx, account.UserID, *hash, device)
		if vouchErr != nil {
			return loginCredentials{}, vouchErr
		}
		if !vouched {
			//craft:ignore swallowed-errors the decoy verification exists only to equalize timing with the bad-credentials path; its result is meaningless by design
			_ = password.Verify(plaintext, decoyHash)
			return loginCredentials{}, errAccountLocked
		}
	}
	if err := password.Verify(plaintext, *hash); err != nil {
		if errors.Is(err, password.ErrMismatch) {
			return loginCredentials{}, s.refuseLogin(ctx, tx, email)
		}
		return loginCredentials{}, err
	}
	if err := resetLockoutStreak(ctx, tx, account.UserID, lock); err != nil {
		return loginCredentials{}, err
	}
	key, err := deviceKeyOf(ctx, tx, account.UserID, *hash)
	if err != nil {
		return loginCredentials{}, err
	}
	account.DeviceProof = mintDeviceProof(account.UserID, key, s.now())
	return account, nil
}

// resetLockoutStreak clears the lockout streak on a verified sign-in. The
// password step of an MFA login runs it inside the transaction errMFARequired
// rolls back. So for such a member, only the completed second factor clears
// it. Guarded so a clean sign-in never churns the row (and its updated_at).
func resetLockoutStreak(ctx context.Context, tx pgx.Tx, userID ids.UserID, lock lockoutState) error {
	if lock.FailedCount == 0 && lock.LockedUntil == nil {
		return nil
	}
	_, err := tx.Exec(ctx,
		`UPDATE app_user SET failed_login_count = 0, locked_until = NULL WHERE id = $1`, userID)
	return err
}

// failureRecordTimeout bounds a detached failure write. Short, because it is one
// small transaction and a hung one must not outlive the request by much.
const failureRecordTimeout = 5 * time.Second

// detachedForFailure returns a context that survives the request's cancellation
// but not forever. What a client did is not the client's to abandon.
func detachedForFailure(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), failureRecordTimeout)
}

// attemptTimeout bounds one credential check: the wait for the member row, the
// password derivation, and the writes.
const attemptTimeout = 15 * time.Second

// countedRefusal is a refused proof whose failure is already written. The
// transaction holding that write must commit.
type countedRefusal struct{ error }

func (r countedRefusal) Unwrap() error { return r.error }

// attemptTx judges one credential attempt in a transaction the caller cannot
// cancel. A countedRefusal commits, so the next attempt reads its count.
func (s *Service) attemptTx(ctx context.Context, judge func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), attemptTimeout)
	defer cancel()
	var refused error
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		err := judge(ctx, tx)
		if _, counted := errors.AsType[countedRefusal](err); counted {
			refused = err
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	return refused
}

// countFailure folds one failed attempt into a member's lockout streak and reports
// whether this failure is the one that locked the account. Every door to the
// same account (password, password change, second factor) counts through it, so
// they share one lock. The caller holds the app_user row FOR UPDATE and read
// state under that lock; without it two concurrent failures lose an increment.
func (s *Service) countFailure(ctx context.Context, tx pgx.Tx, userID ids.UserID, state lockoutState) (bool, error) {
	now := s.now()
	next := state.fail(now)
	if _, err := tx.Exec(ctx,
		`UPDATE app_user SET failed_login_count = $2, locked_until = $3 WHERE id = $1`,
		userID, next.FailedCount, next.LockedUntil); err != nil {
		return false, err
	}
	return next.locked(now) && !state.locked(now), nil
}

// auditLoginTarget is the login a failed attempt is recorded against. It is
// the stored login of any seat the address names, in either spelling. An
// address no seat holds is recorded as typed.
func auditLoginTarget(ctx context.Context, tx pgx.Tx, email string) (string, error) {
	var stored string
	err := tx.QueryRow(ctx,
		`SELECT u.email FROM app_user u WHERE `+storekit.SeatLoginIsSQL("u", "$1", "$2")+`
		 `+storekit.SeatLoginPrefersTypedSQL("u", "$1"),
		typedLoginAddress(email), owndomain.OfAddress(email)).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return email, nil
	}
	return stored, err
}

// recordFailedLogin writes one failed password attempt in tx: the §27 count
// under the member row lock, and the system_log row.
func (s *Service) recordFailedLogin(ctx context.Context, tx pgx.Tx, email string) error {
	outcome := "failed"
	var userID ids.UserID
	var state lockoutState
	target := email
	err := tx.QueryRow(ctx,
		`SELECT u.id, u.email, u.failed_login_count, u.locked_until, u.updated_at FROM app_user u
		 WHERE `+storekit.SeatLoginIsSQL("u", "$1", "$2")+` AND `+LiveMemberSQL("u")+`
		 `+storekit.SeatLoginPrefersTypedSQL("u", "$1")+`
		 FOR NO KEY UPDATE`,
		typedLoginAddress(email), owndomain.OfAddress(email)).Scan(&userID, &target, &state.FailedCount, &state.LockedUntil, &state.LastFailure)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// No account to count against, so only the audit row lands. It is
		// still hashed by a seat's own login when one holds the address, so
		// a seat that stops being live stays one target.
		if target, err = auditLoginTarget(ctx, tx, email); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		lockedNow, err := s.countFailure(ctx, tx, userID, state)
		if err != nil {
			return err
		}
		if lockedNow {
			outcome = "lockout" // §27: the lock transition is its own audited fact
		}
	}
	// The failed/lockout login fact lands in system_log — a login mutates
	// no record, so it belongs in the non-entity operational ledger, not
	// the audit_log record-mutation spine. Written directly (not via
	// storekit.LogSystem) because a failed login has no authenticated
	// principal to stamp from — the actor is a literal unauthenticated human.
	//
	// The attempted address is logged as an irreversible hash, never
	// plaintext: system_log is widely retained, and the failed-login path
	// has no resolved user, so the address is the only target identifier.
	// SuppressionHash is the one identifier hashing rule, keyed when the
	// installation has a root key. It keeps a brute-force against one target
	// correlatable across attempts (identical hash) without retaining the PII.
	// A resolved seat is hashed by its own login, so both spellings of its
	// domain are one target.
	_, err = tx.Exec(ctx,
		`INSERT INTO system_log (actor_type, actor_id, action, detail)
		 VALUES ('human', 'human:unauthenticated', 'login', jsonb_strip_nulls(
		         jsonb_build_object('outcome', $1::text, 'email_hash', $2::text, 'email_key_id', $3::text)))`,
		outcome, storekit.SuppressionHash(ctx, target), storekit.SuppressionKeyID(ctx))
	return err
}

// refuseLogin records the failed attempt inside the attempt's own transaction.
// So the next attempt on the account reads it before its own verdict.
func (s *Service) refuseLogin(ctx context.Context, tx pgx.Tx, email string) error {
	if err := s.recordFailedLogin(ctx, tx, email); err != nil {
		return err
	}
	return countedRefusal{ErrBadCredentials}
}
