// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

// Whether a browser session proved its member recently enough for an admin act.
//
// A session lives for days, so a browser left signed in, or a leaked cookie,
// could otherwise change roles or seal credentials long after anyone typed a
// password. The session read binds whether its last proof falls inside
// RecentSignInWindow; an admin act refuses a stale one with a distinct code the
// app answers by asking for the password or second factor again.

import (
	"context"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// RecentSignInWindow is how long ago a session's member must have proved who
// they are for an admin act.
const RecentSignInWindow = 15 * time.Minute

// RecentSignInRequiredCode is the problem code of an admin act refused for a
// stale proof. The app turns it into a password or second-factor prompt.
const RecentSignInRequiredCode = "recent_sign_in_required"

// recentSignInActs are the grants whose use needs a recent proof. The admin
// objects cover role, team and member changes, member retirement included. The
// other three cover saving a connection's credentials: capture_settings update
// seals an OAuth app, channel_connection a business channel, integrations a
// provider key. Every route that makes one passes Require on its object, so a
// route added later is held without being listed. Creating capture_settings is
// left out, because a rep adds an exclusion with it.
var recentSignInActs = map[string][]principal.Action{
	"role_admin":         {principal.ActionCreate, principal.ActionUpdate, principal.ActionDelete},
	"user_admin":         {principal.ActionCreate, principal.ActionUpdate, principal.ActionDelete},
	"team_admin":         {principal.ActionCreate, principal.ActionUpdate, principal.ActionDelete},
	"capture_settings":   {principal.ActionUpdate},
	"channel_connection": {principal.ActionCreate, principal.ActionUpdate},
	"integrations":       {principal.ActionCreate, principal.ActionUpdate},
}

type sessionProofKey struct{}

// WithSessionProof binds, for one request, whether the session behind it proved
// its member inside RecentSignInWindow.
func WithSessionProof(ctx context.Context, recent bool) context.Context {
	return context.WithValue(ctx, sessionProofKey{}, recent)
}

// RecentSignInRequiredError refuses an admin act on a session whose last proof
// is older than RecentSignInWindow. It is a permission refusal (403) with its
// own code.
type RecentSignInRequiredError struct{}

func (RecentSignInRequiredError) Error() string {
	return "sign in again to confirm it is you, then repeat this"
}

func (RecentSignInRequiredError) Unwrap() error { return apperrors.ErrPermissionDenied }

// MessageFault names the refusal for the app, which asks for a new proof.
func (e RecentSignInRequiredError) MessageFault() (code, message string) {
	return RecentSignInRequiredCode, e.Error()
}

// RequireRecentSignIn refuses a human whose session proved them too long ago.
// A call with no session behind it (an agent, a job, the system) has nothing
// to prove again and passes.
func RequireRecentSignIn(ctx context.Context) error {
	recent, bound := ctx.Value(sessionProofKey{}).(bool)
	if !bound || recent {
		return nil
	}
	if actor, ok := principal.Actor(ctx); !ok || actor.Type != principal.PrincipalHuman {
		return nil
	}
	return refuseStaleProof()
}

// refuseStaleProof is the refusal of a session that proved its member too long
// ago; the error unwraps to ErrPermissionDenied.
func refuseStaleProof() error { return RecentSignInRequiredError{} }

// recentSignInFor applies RequireRecentSignIn to an admitted check whose every
// action is one of recentSignInActs. A RequireAny that also admits a read may
// be serving a read, so it asks for no proof.
func recentSignInFor(ctx context.Context, c Check, admitted error) error {
	if admitted != nil {
		return admitted
	}
	needs := recentSignInActs[c.Object]
	if len(c.Actions) == 0 || slices.ContainsFunc(c.Actions, func(action principal.Action) bool { return !slices.Contains(needs, action) }) {
		return nil
	}
	return RequireRecentSignIn(ctx)
}

// AllowsAnAdminAct reports whether perms allow any act that needs a recent
// sign-in. Such a member may get a shorter idle window.
func AllowsAnAdminAct(perms principal.Permissions) bool {
	for object, actions := range recentSignInActs {
		for _, action := range actions {
			if perms.Allows(object, action) {
				return true
			}
		}
	}
	return false
}
