// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// A signed-in member proving who they are again, so an admin act that asks for
// a recent sign-in is allowed on this session. The proof is the one a password
// change or a second-factor sign-in takes, with the same limits on guessing.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// Reauthenticate renews the proof time of the session behind rawToken. The
// member proves who they are with their current password, or with a code from
// their confirmed second factor.
func (s *Service) Reauthenticate(ctx context.Context, rawToken, currentPassword, code string) error {
	self, err := selfScoped(ctx)
	if err != nil {
		return err
	}
	human := ids.From[ids.UserKind](self)
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		method, err := s.proveMember(ctx, tx, human, currentPassword, code)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx,
			`UPDATE session SET proved_at = now()
			  WHERE token_hash = $1 AND user_id = $2 AND revoked_at IS NULL`, hashToken(rawToken), human)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return apperrors.ErrNotFound
		}
		return logAuthEvent(ctx, tx, human, "reauthenticated", "proved again with the "+method+" for an admin act")
	})
	if errors.Is(err, ErrCurrentPasswordWrong) {
		if recErr := s.recordFailedPasswordProof(ctx, human, "reauthentication_failed"); recErr != nil {
			slog.ErrorContext(ctx, "recording a failed reauthentication", "user_id", human.String(), "err", recErr)
		}
	}
	return err
}

// proveMember checks the current password, or else a second-factor code, and
// names the proof it took.
func (s *Service) proveMember(ctx context.Context, tx pgx.Tx, human ids.UserID, currentPassword, code string) (string, error) {
	if currentPassword != "" {
		return "password", s.proveCurrentPassword(ctx, tx, human, currentPassword)
	}
	// Resolved only here: a password proof needs no vault.
	_, wsID, err := s.selfWorkspace(ctx)
	if err != nil {
		return "", err
	}
	verified, err := s.verifyMFA(ctx, tx, wsID, human, code)
	if errors.Is(err, errMFANotEnrolled) || (err == nil && !verified) {
		return "", errBadMFACode
	}
	return "second factor", err
}

// Reauthenticate implements POST /auth/reauthenticate. Each kind of proof spends
// the attempt budget of the route that already takes it.
func (h Handlers) Reauthenticate(w http.ResponseWriter, r *http.Request) {
	var req identityapi.ReauthenticateRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	password, code := optional.OrEmpty(req.Password), optional.OrEmpty(req.Code)
	if (password == "") == (code == "") {
		httperr.Write(w, r, httperr.Validation("password", "one_proof",
			"give either the current password or an authenticator code"))
		return
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		httperr.Unauthorized(w, r, "missing session cookie")
		return
	}
	if password != "" && !h.admitPasswordProof(w, r, password) {
		return
	}
	if code != "" {
		id, ok := identityFrom(r.Context())
		if !ok {
			httperr.Unauthorized(w, r, "not signed in")
			return
		}
		if !h.mfaAttempts.Allow(id.UserID.String()) {
			httperr.Write(w, r, ratelimit.Refused(h.mfaAttempts))
			return
		}
	}
	err = h.svc.Reauthenticate(r.Context(), cookie.Value, password, code)
	if h.writePasswordProofRefusal(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, errBadMFACode):
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusUnauthorized, Code: "mfa_code_invalid", Detail: "the code is not valid",
		})
	case errors.Is(err, apperrors.ErrNotFound):
		httperr.Unauthorized(w, r, "session expired or revoked")
	case err != nil:
		httperr.Write(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
