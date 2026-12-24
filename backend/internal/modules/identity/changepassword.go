// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/margince/margince/backend/internal/platform/ratelimit"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/identity/internal/password"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A signed-in human changing their own password.
//
// Possession of a LIVE SESSION is not the authority here; the current password
// is. A session is what a stolen laptop already has, and letting one set a new
// password would turn a borrowed browser into a permanent takeover. Everything
// else in this file follows from that: the verify happens before the KDF spend,
// the §27 lock binds the same way it binds login, and a wrong guess is counted
// and recorded rather than answered for free.
//
// The change itself ends every credential that existed before it and mints the
// one the caller continues on. Whoever else held a session, a grant or a token
// for this account is out; the human who just proved the current password is
// not asked for it a third time.

// ErrCurrentPasswordWrong marks a change whose current-password check failed.
// Distinct from ErrBadCredentials at the seam so the handler can answer the
// field rather than the session: the caller IS authenticated, and telling them
// "invalid email or password" would send them to the login screen they are
// already past.
var ErrCurrentPasswordWrong = errors.New("identity: the current password does not match")

// ErrPasswordUnchanged marks a change that sets the password it already had.
// Refused rather than accepted-as-a-no-op: the caller asked to rotate a
// credential, and reporting success without rotating anything tells them the
// old password has stopped working when it has not.
var ErrPasswordUnchanged = errors.New("identity: the new password is the current one")

// ChangePassword rotates the caller's own password and returns the raw token
// of the session the caller continues on.
//
// Every credential that existed before the change is dead afterwards —
// sessions, OAuth grants and their refresh chains, unconsumed authorization
// codes, locally minted passports, unredeemed set-password tokens — the
// session making the call included. A rotation exists to make what someone
// else may hold stop working, and a carve-out for "this browser" is a carve-out
// for whoever is sitting at it. What the caller keeps is not that session but a
// fresh one, minted by the change itself in the same transaction, after the
// revocation: it exists only if the rotation committed, and nothing that
// predates the new password can name it.
//
// The fresh session continues the caller's and never renews it: same expiry
// ceiling, same sign-in provenance. So a rotation cannot extend access the
// installation's sign-in rules would no longer grant. A call with no live
// session of its own mints none and returns an empty token.
func (s *Service) ChangePassword(ctx context.Context, current, next string) (string, error) {
	userID, ok := callerUserID(ctx)
	if !ok {
		return "", apperrors.ErrPermissionDenied
	}
	if err := passwordRuleError("new_password", next); err != nil {
		return "", err
	}
	if _, live, err := s.liveCompany(ctx); err != nil {
		return "", err
	} else if !live {
		return "", apperrors.ErrNotFound
	}
	// Minted before the transaction, the way Login mints it: the raw value
	// never touches the database, and a token whose insert rolls back is a
	// string nobody was ever handed.
	token, tokenHash, err := mintSessionToken()
	if err != nil {
		return "", err
	}

	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := s.proveCurrentPassword(ctx, tx, userID, current); err != nil {
			return err
		}
		// Checked HERE, not before the verify. A caller who presents a wrong
		// current password that happens to equal their proposed new one would
		// otherwise be told "the new password must differ from the current
		// one" — false, and the one refusal that skipped both the lockout
		// counter and the evidence row.
		if current == next {
			return ErrPasswordUnchanged
		}
		if err := s.rejectEmailPassword(ctx, tx, userID, "new_password", next); err != nil {
			return err
		}
		// Hashed only now: the KDF is 19 MiB of work, and doing it before the
		// current password is verified sells every unauthorized caller a full
		// derivation.
		hash, err := password.Hash(next)
		if err != nil {
			return err
		}
		// Three things clear together, and each for its own reason. The lockout
		// state, because whoever did this just proved they hold the current
		// password, which outranks a stale brute-force streak against the
		// credential they have now replaced. And must_change_password, because
		// the account is no longer using a password somebody else chose — which
		// is the only question that flag answers.
		tag, err := tx.Exec(ctx,
			`UPDATE app_user
			    SET password_hash = $2, failed_login_count = 0, locked_until = NULL,
			        must_change_password = false
			  WHERE id = $1 AND `+LiveMemberSQL("")+``, userID, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return apperrors.ErrNotFound
		}
		// Read before the revocation, which ends it.
		caller, held, err := lockCallingSession(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := endCredentialAuthority(selfActorCtx(ctx, userID), tx, userID,
			passwordChangeRevokeReason); err != nil {
			return err
		}
		if !held {
			token = ""
			return logAuthEvent(ctx, tx, userID, "password_changed",
				"password changed by its owner; every prior credential revoked")
		}
		// AFTER the revocation, which ends every session by user id: minted
		// before it, the fresh session would be revoked in the same breath.
		if err := continueSession(ctx, tx, s.sessionLifetimes(), userID, tokenHash, caller); err != nil {
			return err
		}
		return logAuthEvent(ctx, tx, userID, "password_changed",
			"password changed by its owner; every prior credential revoked, the session continued")
	})
	// Counted and recorded in the SERVICE, the way Login records its own
	// failures — not in the handler. A transport-only counter means every
	// non-HTTP caller guesses for free, and a test can prove the counting
	// works while the real path never calls it.
	//
	// Its own transaction, because the one above has already rolled back.
	if errors.Is(err, ErrCurrentPasswordWrong) {
		if recErr := s.recordFailedPasswordProof(ctx, userID, "password_change_failed"); recErr != nil {
			slog.ErrorContext(ctx, "recording a failed password change",
				"user_id", userID.String(), "err", recErr)
		}
	}
	if err != nil {
		return "", err
	}
	return token, nil
}

// proveCurrentPassword is the authorization this route runs on: the caller must
// hold the password they are replacing. It reads the row FOR UPDATE, so it
// serializes against recordFailedLogin and against a second concurrent change
// on the same account.
//
// The §27 lock binds here too. Without it an account locked out of the login
// path could still have its password verified — and changed — through this one,
// which is the same secret behind a different door.
func (s *Service) proveCurrentPassword(ctx context.Context, tx pgx.Tx, userID ids.UserID, current string) error {
	var stored string
	var lock lockoutState
	err := tx.QueryRow(ctx,
		`SELECT coalesce(password_hash, ''), failed_login_count, locked_until, updated_at
		   FROM app_user
		  WHERE id = $1 AND `+LiveMemberSQL("")+`
		  FOR UPDATE`, userID).
		Scan(&stored, &lock.FailedCount, &lock.LockedUntil, &lock.LastFailure)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	if lock.locked(s.now()) {
		return errAccountLocked
	}
	// An account with no password (an invited member who never followed their
	// set-password link) has no current password to prove. The decoy keeps this
	// branch costing what a real verification costs, so the shape of the
	// refusal says nothing the answer does not.
	if stored == "" {
		//craft:ignore swallowed-errors the decoy exists to spend the time a real verify spends; its verdict is meaningless by construction
		_ = password.Verify(current, decoyHash)
		return ErrCurrentPasswordWrong
	}
	if password.Verify(current, stored) != nil {
		return ErrCurrentPasswordWrong
	}
	return nil
}

// passwordChangeRevokeReason names why the credentials ended, for the row a
// reader finds later.
const passwordChangeRevokeReason = "password changed by its owner"

// recordFailedPasswordProof folds a wrong current password into the lockout the
// login path counts against, and leaves the evidence under action.
//
// In its OWN transaction, because the caller's has already rolled back by the
// time this runs — that is the whole reason recordFailedLogin does the same.
// Without it an attacker with a borrowed session could guess forever: no
// counter, no lock, and an audit trail showing nothing happened at all.
func (s *Service) recordFailedPasswordProof(ctx context.Context, userID ids.UserID, action string) error {
	// Detached from the request: a caller who aborts the connection the moment
	// the verify fails must not thereby skip the counter and the evidence.
	ctx, cancel := detachedForFailure(ctx)
	defer cancel()
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		var state lockoutState
		err := tx.QueryRow(ctx,
			`SELECT failed_login_count, locked_until, updated_at FROM app_user
			  WHERE id = $1 AND `+LiveMemberSQL("")+`
			  FOR UPDATE`, userID).
			Scan(&state.FailedCount, &state.LockedUntil, &state.LastFailure)
		if errors.Is(err, pgx.ErrNoRows) {
			// The row went away between the refusal and this write. Nothing to
			// count against; the evidence below still lands.
			return logAuthEvent(ctx, tx, userID, action,
				"wrong current password; the account was no longer active")
		}
		if err != nil {
			return err
		}
		lockedNow, err := s.countFailure(ctx, tx, userID, state)
		if err != nil {
			return err
		}
		detail := "wrong current password"
		if lockedNow {
			// §27: the lock transition is its own audited fact, not a footnote
			// on the attempt that caused it.
			detail = "wrong current password; the account is now locked"
		}
		return logAuthEvent(ctx, tx, userID, action, detail)
	})
}

// callerUserID narrows the bound principal to the user it names. A caller with
// no user behind it — an agent seat, a system principal — has no own password
// to change.
func callerUserID(ctx context.Context) (ids.UserID, bool) {
	id, ok := identityFrom(ctx)
	if !ok {
		return ids.UserID{}, false
	}
	return id.UserID, true
}

// isOwnCredentialRequest reports the one mutating call a READ seat may still
// make: changing its own password.
//
// The seat ceiling is a licensing bound on what a seat may do to the BUSINESS —
// it exists so a read seat cannot write records it was not paid for. A human's
// own credential is not business data, and the ceiling has no interest in it.
// Left inside the cap, a read seat could never rotate its own password at all,
// which is worst on exactly the installations this route was added for: the
// ones with no outbound email, where the reset flow is not a fallback.
// The method is part of the test for the reason publicRequests (middleware.go)
// gives for keying on it: this exemption punches through BOTH the seat ceiling
// and the forced rotation, and a future mutation added at this path must not
// inherit that by sharing an address with it.
func isOwnCredentialRequest(r *http.Request) bool {
	return r.Method == http.MethodPost && r.URL.Path == changePasswordPath
}

// changePasswordPath is the mounted address of the route above: the router's
// base plus the contract's path. Spelled from its two halves because the
// exemption, the router and the contract have to agree on it, and a drift
// between them strands an account behind a gate whose one exit moved.
const changePasswordPath = httpserver.BaseURL + "/auth/change-password"

// forcedRotationRefusal is the answer every admission door gives an account
// still holding a password somebody else chose. One spelling, because a client
// branches on the code and two doors that worded it differently would make the
// same situation look like two.
func forcedRotationRefusal() *httperr.DetailedError {
	return &httperr.DetailedError{
		Status: http.StatusForbidden, Code: "password_change_required",
		Detail: "this account must set its own password before it can be used",
	}
}

// ChangePassword is the HTTP half. The session admits the request; the current
// password authorizes the change (see the file comment), so a wrong one is a
// 401 naming the field rather than the neutral login refusal — the caller is
// already past the login screen and sending them back there would be a lie
// about what went wrong.
func (h Handlers) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !httperr.Decode(w, r, &req) {
		return
	}
	if !h.admitPasswordProof(w, r, req.CurrentPassword) {
		return
	}

	// The user-agent rides the context so the fresh session this mints records
	// the device it was changed from — the same capture Login and the SSO
	// callback do, and the reason it matters here is sharper: ChangePassword
	// revokes every prior session, so the one it issues is the ONLY row the
	// session list will show, and a blank device there would be this account's
	// whole history.
	token, err := h.svc.ChangePassword(httpserver.WithRequestOrigin(r.Context(), r), req.CurrentPassword, req.NewPassword)
	if h.writePasswordProofRefusal(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, ErrPasswordUnchanged):
		httperr.Write(w, r, httperr.Validation("new_password", "unchanged",
			"the new password must differ from the current one"))
		return
	case err != nil:
		httperr.Write(w, r, err)
		return
	}
	// The session that made this call is gone with every other credential, and
	// the cookie is replaced by the one the change minted — leaving the old
	// value would hand the browser a token that now authenticates nothing and
	// read as a broken session rather than a completed rotation. Same 204 as
	// before: the outcome is the cookie, not a body.
	if token == "" {
		// The calling session ended while the change ran: nothing continues it.
		clearSessionCookie(w)
	} else {
		setSessionCookie(w, token, h.svc.sessionLifetimes().Absolute)
	}
	w.WriteHeader(http.StatusNoContent)
}

// rejectEmailPassword refuses a password equal to the account's own address.
// The address is read in the transaction, because the callers that hold only a
// user id (change, reset redemption) cannot know it before.
func (s *Service) rejectEmailPassword(ctx context.Context, tx pgx.Tx, userID ids.UserID, field, pw string) error {
	var email string
	if err := tx.QueryRow(ctx, `SELECT email FROM app_user WHERE id = $1`, userID).Scan(&email); err != nil {
		return err
	}
	return passwordEmailError(field, pw, email)
}

// admitPasswordProof screens a request whose authority is the caller's current
// password: the field must be present, and the account must have failure budget
// left. The cap is per account and runs before the verify. Every such route tests
// the secret login tests, so uncapped it is a guessing oracle behind any borrowed
// session. Each attempt also costs an Argon2 verification.
func (h Handlers) admitPasswordProof(w http.ResponseWriter, r *http.Request, current string) bool {
	if current == "" {
		httperr.Write(w, r, httperr.Validation("current_password", "required",
			"the current password is required"))
		return false
	}
	if caller, ok := callerUserID(r.Context()); ok && h.changeFailures.Blocked(caller.String()) {
		httperr.Write(w, r, ratelimit.Refused(h.changeFailures))
		return false
	}
	return true
}

// writePasswordProofRefusal answers a refused current-password proof and
// reports whether err was one. Every such refusal is a 401, so each carries a
// machine code: the caller reads it to tell a wrong password from an expired session.
func (h Handlers) writePasswordProofRefusal(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, errAccountLocked):
		// Disclosing the lock is safe here, unlike on login. The caller already
		// holds a session for this account, and silence would leave them
		// retyping a correct password.
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusUnauthorized, Code: "account_locked",
			Detail: "the account is temporarily locked; try again later",
		})
		return true
	case errors.Is(err, ErrCurrentPasswordWrong):
		// Only a failure spends a token, so a successful proof is never
		// throttled. The lockout counter and the evidence row are the service's job.
		if caller, ok := callerUserID(r.Context()); ok {
			h.changeFailures.Record(caller.String())
		}
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusUnauthorized, Code: "current_password_invalid",
			Detail: "the current password does not match",
		})
		return true
	}
	return false
}
