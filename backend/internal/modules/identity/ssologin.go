// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// Google/OIDC sign-in for an already-invited member. This is identity acting
// as an OAuth CLIENT against a third-party IdP — the opposite direction from
// oauth.go, which is identity acting as an OAuth SERVER issuing Agent Seat
// Passports. Same module, opposite role; kept in its own file so the two are
// never confused.
//
// No account creation happens here (root design decision): an email with no
// live app_user is a neutral failure, exactly like an unrecognized password
// login. This file owns the HTTP handlers and the cookie/state plumbing; which
// account a verified tuple belongs to, and the session that follows, live in
// federatedidentity.go.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/ratelimit"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// OIDCProviderConfig is one external identity provider as the login screen and
// the authorization request see it. It carries only what ssologin.go itself
// reads (ClientID for the authorization request, AuthURL to redirect to) — the
// client secret and token endpoint belong to the OIDCExchanger beside it, and
// this struct is not a second place for them to live.
type OIDCProviderConfig struct {
	Key      string
	Label    string
	ClientID string
	AuthURL  string
}

// OIDCProvider is one provider AS RESOLVED FOR ONE REQUEST: which client the
// browser is sent out with, and how what comes back is redeemed and verified.
// The three travel together because they are three views of one OAuth client
// — a verifier checking one app's audience beside an exchanger holding another
// app's secret is a flow that fails at the token endpoint with nothing naming
// the mismatch.
type OIDCProvider struct {
	Config    OIDCProviderConfig
	Verifier  OIDCVerifier
	Exchanger OIDCExchanger
}

// OIDCProviderSource hands out a provider at the moment it is used.
//
// Resolved per request rather than fixed at boot because the OAuth client may
// be the one an admin saved under Settings, and that app has to reach the login
// screen without a restart. ok=false is "no client to offer right now" — the
// deployment composed the routes but nothing supplies a client yet — and every
// route treats it exactly as a provider that was never composed: the button is
// withheld and the flow 404s. An error is neither of those and is never read as
// absence, for the reason the provider policy's own read is not.
type OIDCProviderSource func(ctx context.Context) (p OIDCProvider, ok bool, err error)

// FixedOIDCProvider is a source whose answer never changes: the client a
// deployment composed from its environment, and what every test wires.
func FixedOIDCProvider(p OIDCProvider) OIDCProviderSource {
	return func(context.Context) (OIDCProvider, bool, error) { return p, true, nil }
}

// OIDCVerifier is what ssologin needs from an ID-token verifier — defined
// here, not imported from compose, so identity never depends on compose (a
// module never imports a sibling; compose injects the edge instead).
type OIDCVerifier interface {
	Verify(ctx context.Context, idToken string) (OIDCClaims, error)
}

// OIDCClaims is what a verified ID token says about who signed in.
type OIDCClaims struct {
	Email         string
	Subject       string
	EmailVerified bool
	// Groups is the token's standard `groups` claim, feeding the additive
	// group→role grants (OidcGroupRoleMap). An absent claim is an EMPTY list,
	// never an error. Google's tokens carry none, so Google's groups come from
	// the directory lookup instead (googledirectory.go).
	Groups []string
	// HostedDomain is Google's `hd` claim: the Workspace domain that vouches
	// for the account, empty for a personal account and for other providers.
	HostedDomain string
	// GivenName is the `given_name` claim, empty when the provider sends none.
	// Google sends it under the `profile` scope; Microsoft only when the app
	// registration asks for it. It fills an empty greeting name and nothing else.
	GivenName string
	// Picture is the `picture` claim, empty when the provider sends none.
	// Only Google's is read; it fills the seat's picture (providerpicture.go).
	Picture string
}

// OIDCExchanger is what ssologin needs from the code exchange.
type OIDCExchanger interface {
	Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (idToken string, err error)
}

// OIDCStateSigner is what ssologin needs from the signed-state mechanism —
// exported for the same reason as OIDCVerifier/OIDCExchanger. compose's
// loginStateSignerAdapter satisfies this; identity never sees compose's HMAC
// details.
type OIDCStateSigner interface {
	Sign(state OIDCLoginState, ttl time.Duration) (token string)
	Verify(token string) (OIDCLoginState, error)
}

// OIDCLoginState is what the signed state cookie carries from /start to
// /callback. ReturnToConsent is a flag and not an address, so a sign-in can
// only land on the fixed consent path or the configured post-login page.
type OIDCLoginState struct {
	Provider        string
	ClientID        string
	Nonce           string
	CodeVerifier    string
	ReturnToConsent bool
}

const (
	oidcStateTTL        = 10 * time.Minute
	oidcNonceBytes      = 32
	oidcVerifierLen     = 64 // 64 bytes -> an 86-char base64url verifier, inside RFC 7636's 43-128 character range.
	oidcLoginCookie     = "oidc_login_state"
	oidcLoginCookiePath = "/v1/auth/oidc"
	// oidcLoggedErrorMaxLen bounds how much of Google's `error` query value
	// this route ever writes to system_log. It is a public, unauthenticated
	// callback the browser's address bar reaches directly, so the value is
	// caller-controlled — the per-IP limiter bounds request RATE, not the
	// SIZE of what one request can persist. Standard OAuth error codes
	// (access_denied, invalid_scope, ...) are a handful of characters; this
	// is generous headroom for those, not an attempt to keep a longer value.
	oidcLoggedErrorMaxLen = 64
)

// setLoginStateCookie/clearLoginStateCookie own the one cookie this flow
// needs, right beside setSessionCookie (handlers.go) which already does the
// same for crm_session — ordinary net/http, no compose dependency. Lax (not
// Strict) because it must ride the top-level redirect back from Google;
// HttpOnly because the PKCE verifier inside must never reach JS; one-shot,
// cleared once Callback consumes it.
func setLoginStateCookie(w http.ResponseWriter, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: oidcLoginCookie, Value: token, Path: oidcLoginCookiePath,
		MaxAge: int(ttl.Seconds()), HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearLoginStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: oidcLoginCookie, Path: oidcLoginCookiePath, MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

// StartOidcSignIn redirects to the provider's consent screen. Unconfigured
// or unknown provider is a 404 — an authentically absent flow. The provider
// parameter type is generated from crm.yaml's enumerated path parameter.
func (h Handlers) StartOidcSignIn(w http.ResponseWriter, r *http.Request, providerParam identityapi.StartOidcSignInParamsProvider, params identityapi.StartOidcSignInParams) {
	provider := string(providerParam)
	source, ok := h.oidcProviders[provider]
	if !ok {
		httperr.Write(w, r, apperrors.ErrNotFound)
		return
	}
	// The budget is spent BEFORE the policy read, because that read goes to the
	// database: checking it first would let an unauthenticated caller drive
	// unlimited settings queries without ever consuming their allowance.
	//
	// Ordering it this way discloses nothing. Exhaustion answers the same 429
	// whether or not the provider exists, so a caller learns only that they were
	// noisy — the 404 below stays the single answer for "no such provider" and
	// "the admin turned it off" alike.
	if !h.oidcPerIP.Allow(httpserver.ClientIP(r)) {
		httperr.Write(w, r, ratelimit.Refused(h.oidcPerIP))
		return
	}
	// A failed policy read is NOT the 404: reporting an outage as absence would
	// send an operator to debug a configuration that is fine.
	//
	// The cause is logged and NOT written. This route is anonymous, and the
	// error arrives wrapped from a settings read — an unregistered key wraps
	// apperrors.ErrNotFound, which httperr would answer as a 404 carrying the
	// setting's name in the detail: both the status this comment forbids and a
	// disclosure of internals to a stranger. Writing a bare error instead
	// classifies as a 500 with nothing borrowed from the cause.
	enabled, policyErr := h.oidcProviderEnabled(r.Context(), provider)
	if policyErr != nil {
		slog.ErrorContext(r.Context(), "reading the sign-in provider policy",
			"provider", provider, "err", policyErr)
		httperr.Write(w, r, errors.New("identity: the sign-in provider policy could not be read"))
		return
	}
	if !enabled {
		httperr.Write(w, r, apperrors.ErrNotFound)
		return
	}
	// After the policy, for the same reason the policy comes after the budget:
	// this read may open a stored secret, and a provider the admin turned off
	// should cost nothing past the settings row that says so. The same two
	// answers as the policy's — an outage is a server-side failure, absence is
	// the 404 — and the cause stays in the log for the same reason.
	p, ok, err := source(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "resolving the sign-in provider's client",
			"provider", provider, "err", err)
		httperr.Write(w, r, errors.New("identity: the sign-in provider could not be resolved"))
		return
	}
	if !ok {
		httperr.Write(w, r, apperrors.ErrNotFound)
		return
	}
	cfg := p.Config
	nonce, err := randomTokenOfLength(oidcNonceBytes)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	verifier, err := randomTokenOfLength(oidcVerifierLen)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	challenge := sha256.Sum256([]byte(verifier))
	token := h.stateSigner.Sign(OIDCLoginState{
		Provider: provider, ClientID: cfg.ClientID, Nonce: nonce, CodeVerifier: verifier,
		ReturnToConsent: params.Return != nil && *params.Return == identityapi.StartOidcSignInParamsReturnConsent,
	}, oidcStateTTL)
	setLoginStateCookie(w, token, oidcStateTTL)

	q := url.Values{
		"client_id":             {cfg.ClientID},
		"redirect_uri":          {h.callbackURI(provider)},
		"response_type":         {oauthResponseTypeCode},
		"scope":                 {"openid email profile"},
		"state":                 {nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, cfg.AuthURL+"?"+q.Encode(), http.StatusFound)
}

// OidcSignInCallback verifies the round trip, resolves/links the account,
// and mints a session — or redirects to a neutral failure marker. Every
// error path below redirects rather than returning a JSON error: this route
// is reached by a full-page browser navigation, not an API caller.
func (h Handlers) OidcSignInCallback(w http.ResponseWriter, r *http.Request, providerParam identityapi.OidcSignInCallbackParamsProvider, params identityapi.OidcSignInCallbackParams) {
	provider := string(providerParam)
	ctx := r.Context()
	// fail redirects to the neutral marker and records the cause SERVER-SIDE
	// only — never echoed to the client, same posture as errOIDCRejected's
	// own doc comment. A state-verify failure, an exchange failure, a
	// rejected ID token, an unrecognized email, and a genuine database
	// failure are all rendered as the same redirect, but an operator
	// debugging a broken Google app — or watching for a brute-force against
	// this route — needs the reason, exactly like recordFailedLogin
	// (lockout.go) exists to give one for the password path. Takes ctx
	// explicitly (the request's, captured once above) rather than closing
	// over r: the detached write inside logOidcFailure derives its own
	// timeout from whichever ctx is handed to it, so this must be the same
	// one every other step below already uses.
	failTo := h.oidcRoutes.FailureURL
	fail := func(ctx context.Context, reason string, cause error) {
		h.logOidcFailure(ctx, provider, reason, cause)
		http.Redirect(w, r, failTo, http.StatusFound)
	}

	source, ok := h.oidcProviders[provider]
	if !ok {
		httperr.Write(w, r, apperrors.ErrNotFound)
		return
	}
	if !h.oidcPerIP.Allow(httpserver.ClientIP(r)) {
		httperr.Write(w, r, ratelimit.Refused(h.oidcPerIP))
		return
	}
	var code, state string
	if params.Code != nil {
		code = *params.Code
	}
	if params.State != nil {
		state = *params.State
	}
	// Read first so every later refusal of a consent-screen sign-in lands back on
	// that screen. A state that does not verify cannot vouch for its own flag.
	st, stateRefusal, stateErr := h.verifiedLoginState(r, provider, state)
	if stateRefusal == "" && st.ReturnToConsent {
		failTo = h.oidcRoutes.consentFailureURL()
	}
	// Checked on the CALLBACK too, not only at the start, and after the budget
	// for the same reason it is there. A provider disabled while a browser was
	// away at the consent screen must not be able to complete: filtering the
	// button row alone would leave this route minting sessions for every flow
	// already in flight.
	enabled, policyErr := h.oidcProviderEnabled(ctx, provider)
	if policyErr != nil {
		fail(ctx, "provider policy", policyErr)
		return
	}
	if !enabled {
		// Through fail() and not a JSON 404, because this arm is the one a real
		// BROWSER reaches: the admin turned the provider off while the reader
		// was away at the consent screen, and what comes back is a full-page
		// navigation. A problem+json document would render as raw text where
		// the neutral failure page belongs. The reason still reaches the
		// operator, in system_log, which is where every other refusal on this
		// route explains itself.
		fail(ctx, "provider disabled", nil)
		return
	}
	// Resolved again on the way back rather than remembered from the start:
	// the app may have been replaced while the browser was away, and a code
	// minted by the old client must be redeemed by whatever client is current
	// — which refuses it, honestly, rather than succeeding on a secret that
	// no longer exists.
	p, ok, err := source(ctx)
	if err != nil {
		fail(ctx, "provider resolution", err)
		return
	}
	if !ok {
		fail(ctx, "provider unavailable", nil)
		return
	}

	// The cookie is read and VERIFIED before it is cleared, and before the
	// `error` check below — both on purpose. This callback is a public GET,
	// the cookie is SameSite=Lax (so it rides a cross-site top-level
	// navigation), and `state`/`error` are both attacker-suppliable. Clearing
	// on mere presence (the shape an earlier version of this code, and of
	// the `error` check, both had) would let a forged cross-site link
	// consume and cancel a victim's real, unrelated, still-in-progress
	// sign-in merely by being clicked — their subsequent legitimate return
	// from Google would then fail "no state cookie" for a flow they never
	// abandoned. Only a request whose cookie decrypts to a genuinely
	// matching provider+nonce ever reaches the clear.
	if stateRefusal != "" {
		fail(ctx, stateRefusal, stateErr)
		return
	}
	// The client the flow STARTED on. A stored app resolves per request, so an
	// app replaced mid-flow would otherwise have this callback redeem a code
	// issued to the previous client — the provider rejects that, and the
	// operator would be reading a token-endpoint error instead of the reason.
	// Its own failure marker, because "the app changed under an open sign-in"
	// and "the state did not verify" call for different answers from whoever
	// is reading the log.
	if st.ClientID != p.Config.ClientID {
		fail(ctx, "the sign-in app changed while this flow was open", nil)
		return
	}
	clearLoginStateCookie(w) // one-shot: consumed now that the state has genuinely matched

	// Google sends `error` instead of `code` when the user denies consent —
	// e.g. access_denied. Checked here, now that the state above has proven
	// this is genuinely the browser's own pending flow.
	if params.Error != nil && *params.Error != "" {
		// A rune-safe cut, because Postgres refuses invalid UTF-8 in the
		// system_log row and the refusal record would be lost.
		fail(ctx, "provider error: "+textcut.Bytes(*params.Error, oidcLoggedErrorMaxLen), nil)
		return
	}

	claims, reason, err := h.exchangeAndVerify(ctx, provider, p, code, st.CodeVerifier)
	if reason != "" {
		fail(ctx, reason, err)
		return
	}

	token, err := h.svc.LoginViaFederatedIdentity(httpserver.WithRequestOrigin(ctx, r), provider, claims)
	if err != nil {
		fail(ctx, "resolve/link account", err)
		return
	}
	setSessionCookie(w, token, h.svc.sessionLifetimes().Absolute)
	http.Redirect(w, r, h.oidcRoutes.landingURL(st.ReturnToConsent), http.StatusFound)
}

// verifiedLoginState reads the login-state cookie and checks it belongs to this
// provider's round trip. A non-empty refusal names why it does not.
func (h Handlers) verifiedLoginState(r *http.Request, provider, state string) (st OIDCLoginState, refusal string, err error) {
	cookie, err := r.Cookie(oidcLoginCookie)
	if err != nil {
		return OIDCLoginState{}, "no state cookie", err
	}
	st, err = h.stateSigner.Verify(cookie.Value)
	if err != nil || st.Provider != provider || st.Nonce != state {
		return OIDCLoginState{}, "state verification", err
	}
	return st, "", nil
}

// exchangeAndVerify redeems the authorization code and validates the ID
// token it returns, split out of OidcSignInCallback so that function's own
// branching stays over the state/cookie plumbing rather than growing to
// cover the token round trip too. A non-empty reason means refuse; the claims
// are meaningful only when reason is empty.
func (h Handlers) exchangeAndVerify(ctx context.Context, provider string, p OIDCProvider, code, codeVerifier string) (claims OIDCClaims, reason string, err error) {
	idToken, err := p.Exchanger.Exchange(ctx, code, codeVerifier, h.callbackURI(provider))
	if err != nil {
		return OIDCClaims{}, "token exchange", err
	}
	claims, err = p.Verifier.Verify(ctx, idToken)
	if err != nil {
		return OIDCClaims{}, "id token verification", err
	}
	if !claims.EmailVerified {
		return OIDCClaims{}, "email not verified", nil
	}
	// email/sub are both required to reach here (they identify who signed
	// in and are what LoginViaFederatedIdentity resolves/links against) —
	// the verifier contract does not itself guarantee either is non-empty,
	// so an unchecked blank value would resolve/link a blank identity
	// rather than being refused here. groups is not: a token naming none is
	// the common case and grants nothing.
	if claims.Email == "" || claims.Subject == "" {
		return OIDCClaims{}, "missing email or subject claim", nil
	}
	return claims, "", nil
}

// logOidcFailure writes one system_log row for a refused/failed OIDC
// sign-in, mirroring recordFailedLogin's shape (lockout.go): a login that
// mutates no record belongs in the operational ledger, not audit_log, and an
// invisible failure trail is exactly what a brute-force or a broken IdP
// config both need to be caught by. Detached like recordFailedLogin — the
// browser has already been told "refused" by the time this runs regardless
// of outcome, so the write is the installation's record, not the client's to
// cancel. Best-effort: a failure to write the trail must not turn an
// already-refused sign-in into a 500 on top of it, so the write's own error
// goes to the server log only.
func (h Handlers) logOidcFailure(ctx context.Context, provider, reason string, cause error) {
	slog.WarnContext(ctx, "oidc sign-in refused", "provider", provider, "reason", reason, "err", cause)
	if h.svc == nil {
		return
	}
	writeCtx, cancel := detachedForFailure(ctx)
	defer cancel()
	if err := h.svc.db.Tx(writeCtx, func(tx pgx.Tx) error {
		_, err := tx.Exec(writeCtx,
			`INSERT INTO system_log (actor_type, actor_id, action, detail)
			 VALUES ('human', 'human:unauthenticated', 'login',
			         jsonb_build_object('outcome', 'failed'::text, 'provider', $1::text, 'reason', $2::text))`,
			provider, reason)
		return err
	}); err != nil {
		slog.ErrorContext(ctx, "recording a refused oidc sign-in", "err", err)
	}
}
