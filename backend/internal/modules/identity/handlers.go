// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/agentgrant"
	"github.com/margince/margince/backend/internal/platform/corefeatures"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/mailer"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
)

// SessionCookieName is the cookie a signed-in human's browser carries. It is
// exported because the connector's edge meters the consent flow on the session a
// request presents (compose/oauthedge.go) and sits outside this middleware, so
// the cookie name has to be one spelling shared with it rather than two that can
// drift.
const SessionCookieName = "crm_session"

// Handlers is the identity module's transport surface: the identity operations of
// the contract plus the middleware that authenticates everything else.
type Handlers struct {
	readerRenderingAvailable bool
	svc                      *Service
	companyChatAccounts      CompanyChatAccounts
	// agentGrants writes the rep's standing answer for a scheduled agent, in
	// the same transaction as the passport that answer commits. Nil is a
	// deployment with no agent runner, where the endpoints answer 404 rather
	// than offering a question nothing could act on.
	agentGrants agentgrant.Store
	// grantableAgents is the scheduled catalog, by name. It arrives with the
	// store rather than being read here: the catalog is another module's, and
	// the join that gives it its tool allowlist lives in compose.
	grantableAgents []string
	// resetMailer is the A74 outbound-email transport. Nil means the
	// installation has no email channel: forgot-password is absent (its
	// endpoint answers 501) and the capabilities probe reports
	// password_reset=false, so the login UI never renders a self-service
	// link this surface cannot honor (A107).
	resetMailer mailer.Mailer
	// passwordLinkBaseURL is the canonical external base every set-password
	// deep link is built on — the mailed reset link AND the admin-issued one
	// (ADR-0061 Amendment 1). It is a property of the INSTALLATION, not of
	// the mail flow, which is why it arrives separately: an installation with
	// no mailer still needs it, and that is exactly where the admin-issued
	// link lives. Empty means no link of either kind can be built.
	passwordLinkBaseURL string
	// confirmLaneWired says whether the installation can mail a contact a
	// one-time link. A boolean rather than the lane itself, because the lane
	// belongs to a module this one may not import.
	confirmLaneWired bool
	// resetSendStarted is a test seam: the async reset send signals here
	// when it finishes, so a test can wait for the captured mail without
	// sleeping. Nil in production.
	resetSendStarted func()
	// sendBudget is a test seam: a shorter budget for the invitation send, so
	// a test can see a send run out of time. Zero in production.
	sendBudget time.Duration

	// The unauthenticated endpoints carry their own throttles: login
	// attempts cost a full Argon2 verification each and reset requests
	// cost the operator an outbound mail. Fixed windows, in-process
	// (single-binary scope; see platform/ratelimit).
	loginFailures *ratelimit.Limiter // 10 failures/min per (email, IP)
	loginPerIP    *ratelimit.Limiter // 30/min per client IP
	resetPerEmail *ratelimit.Limiter // 3/hour per (email, IP)
	resetPerIP    *ratelimit.Limiter // 30/hour per client IP
	// passwordLoginDisabled is the deployment's `auth.password.enabled=false`
	// — an installation that signs its members in through an identity provider
	// and wants the password door shut. Negative so the zero value offers the
	// method: passwordmethod.go carries why, and both surfaces that must agree
	// about it read passwordLoginOffered rather than this field.
	passwordLoginDisabled bool

	// changeFailures caps wrong-current-password attempts per account.
	// /auth/change-password verifies the SAME secret the login path does, so
	// leaving it uncapped would put an unthrottled guessing oracle behind any
	// borrowed session — the login route's own cap exists for exactly that
	// secret. Keyed by user id rather than IP: the account is what is being
	// guessed at, and a caller who already holds a session can change IP.
	changeFailures *ratelimit.Limiter // 10 failures/min per user
	// The second-factor guessing surface: /auth/mfa completes a login with a
	// six-digit code, and the disable step-up verifies the same code behind a
	// session. Both take the login pair's numbers — the challenge guards the
	// same account the password does and arrives from the same anonymous edge,
	// so a looser bound here would just move the brute force one step right.
	// mfaAttempts is keyed by the user id from the verified challenge signature
	// (or the session), never from the request body. A body-chosen key would
	// let an attacker rotate keys per guess. An email-keyed one would let ten
	// bogus posts lock the real owner out. It counts attempts, not failures, so
	// the check and the count are one step a burst cannot split.
	mfaAttempts *ratelimit.Limiter // 10 attempts/min per user
	mfaPerIP    *ratelimit.Limiter // 30/min per client IP

	// Issuing a set-password link is authenticated and admin-only, so these
	// two are not anti-anonymous-abuse throttles like the pair above — they
	// bound what a STOLEN admin session can do. Each issue supersedes the
	// target's outstanding token, which makes an unbounded operation a
	// denial-of-recovery primitive: repeat it against one member and their
	// link is invalidated as fast as an admin can hand it over. Per target
	// as well as per actor, because a single compromised admin churning one
	// member's credential is the case the per-actor bound alone still admits
	// at full rate.
	passwordLinkPerActor  *ratelimit.Limiter // 20/hour per admin
	passwordLinkPerTarget *ratelimit.Limiter // 5/hour per member

	// nonProduction reports the deployment posture (MARGINCE_ENV) on /me's
	// deprecated non_production field. Injected by the composition root from
	// runtimeenv.Environment.IsNonProduction() — identity never imports
	// deployconfig or compose. It gates nothing: what a client may DO is
	// dataResetAvailable below.
	nonProduction bool
	// dataResetAvailable is operations.allow_data_reset — whether this
	// installation armed the destructive reset at all. The same value the
	// endpoint gates on, so an offered action and a served route agree. False
	// is the fail-closed default for a role that wired nothing.
	dataResetAvailable bool

	// companyContextAvailable is whether the installation's company-context
	// rollout has typed reads active. Injected rather than read, because the
	// rollout lives in the composition root and identity may not import it —
	// the same shape as dataResetAvailable above, and for the same reason.
	companyContextAvailable bool
	// embedReindexAvailable reports whether an embeddings model is bound now,
	// so the reindex routes serve rather than 501. Injected for the same reason.
	embedReindexAvailable func() bool
	// installationLock answers why the installation is locked (triallock.go).
	// Nil on a role that wired none, which locks nothing.
	installationLock InstallationLock
	// listsAvailable is the installation's lists.enabled.
	listsAvailable bool
	// vatRegisterAvailable is whether a VAT check request can be queued here.
	vatRegisterAvailable bool
	coreFeatures         corefeatures.Availability

	// installationBrand reads the anchor company's name and marks for /me.
	// Nil omits them (meparts.go).
	installationBrand InstallationBrand
	analyticsStartup  AnalyticsStartup
	// refusedDealFilters and refusedLeadFilters name the deal and lead list
	// filters the caller is refused. Nil omits them (meparts.go).
	refusedDealFilters RefusedFilters
	refusedLeadFilters RefusedFilters
	// mcpResource is the canonical MCP server URL (public_base_url +
	// "/mcp"), injected by the composition root from deployment config.
	// The RFC 9728 protected-resource document advertises this verbatim
	// as "resource" — never the request origin, which an attacker
	// controls via Host/X-Forwarded-Proto and which an OAuth audience
	// decision must not depend on.
	mcpResource string
	// agentAPIBase answers where a passport calls the API, for the Settings
	// card's snippet. Nil answers "".
	agentAPIBase func(*http.Request) string
	// passportUsage reads each live passport's running window. Nil lists
	// passports without usage.
	passportUsage PassportUsageReader
	// reachableAreas lists the areas a passport may be limited to for the caller.
	reachableAreas ReachableAreas

	// oidcProviders/stateSigner/oidcRoutes wire /auth/oidc/{provider}/start
	// and /callback (WithOIDCProviders). Absent from oidcProviders means the
	// deployment never composed the provider, and a source that answers "no
	// client right now" means the same thing to a caller: Start/Callback both
	// 404 for either. oidcRoutes carries the fixed external base and SPA routes
	// the flow redirects through — never derived from the request Host.
	oidcProviders map[string]OIDCProviderSource
	stateSigner   OIDCStateSigner
	// mfaSigner signs the short-lived 202 challenge a password login hands back
	// when a member owes a second factor, and verifies it at /auth/mfa. Nil when
	// unwired — a login that would challenge instead fails closed rather than
	// mint an unsigned token, and MFA cannot be confirmed without the vault the
	// same composition step wires.
	mfaSigner  MFAChallengeSigner
	oidcRoutes OIDCRoutes
	// oidcPerIP throttles the two unauthenticated OIDC edges — an exchange
	// failure on /callback still drives one outbound token-exchange POST
	// carrying the shared Gmail-capture client credentials, so an uncapped
	// caller can both burn sockets here and get that shared Google app
	// throttled, which would take Gmail capture down with it.
	oidcPerIP *ratelimit.Limiter // 30/min per client IP
	// oidcCapabilitiesFn resolves the currently-configured provider list for
	// GetAuthCapabilities, read fresh on every request rather than fixed at
	// boot (WithOIDCCapabilitiesFn) — separate from oidcProviders above
	// because a Settings-configured Google app can change after boot without
	// a restart. Nil reports no providers.
	oidcProvidersEnabledFn func(context.Context) ([]OIDCProviderConfig, error)
	// registrationDeployment and registrationSwitches decide which automatic
	// client registration methods are on (oauth_registrationsettings.go).
	registrationDeployment *RegistrationMethods
	registrationSwitches   AdminRegistrationSwitches
	// unusedDynamicClientCap bounds the self-registered clients no consent used
	// (oauth_dcrbounds.go); zero holds the default.
	unusedDynamicClientCap int
	// capabilitiesPerIP bounds the ANONYMOUS capabilities probe, which reaches
	// the database once the provider policy is wired: a pool connection, a
	// transaction and a row per request, for a caller with no cookie and no
	// body. The setup surface (compose/handlers_setup.go) carries the same
	// limiter for the same reason, and the OIDC routes spend theirs before the
	// identical read.
	capabilitiesPerIP *ratelimit.Limiter
	// firstRunFn answers AuthCapabilities.first_run: whether this
	// installation has not yet finished setup. Wired by the composition root
	// (WithFirstRunFn) over the SAME steps /installation/setup reads, so this
	// module never recomputes what that one already owns. Nil reports false —
	// the ordinary sign-in screen — which is the safe default for a handler
	// set built outside the composition root.
	firstRunFn func(context.Context) (bool, error)
}

// oidcPerIPLimiter names the OIDC edge's per-IP ceiling. It is a constant
// because two constructors build that ceiling — NewHandlers, and
// WithOIDCProviders for a handler set assembled without it — and in a store
// the replicas share, the name is the bucket: two spellings would be two
// ceilings for one edge, each the configured size.
const oidcPerIPLimiter = "identity/oidc-per-ip"

// NewHandlers builds the identity transport surface over its service.
func NewHandlers(svc *Service) Handlers {
	return Handlers{
		svc:                   svc,
		loginFailures:         ratelimit.New("identity/login-failures", ratelimit.FailClosed, 10, time.Minute),
		loginPerIP:            ratelimit.New("identity/login-per-ip", ratelimit.FailClosed, 30, time.Minute),
		resetPerEmail:         ratelimit.New("identity/reset-per-address", ratelimit.FailClosed, 3, time.Hour),
		resetPerIP:            ratelimit.New("identity/reset-per-ip", ratelimit.FailClosed, 30, time.Hour),
		changeFailures:        ratelimit.New("identity/password-change-failures", ratelimit.FailClosed, 10, time.Minute),
		mfaAttempts:           ratelimit.New("identity/mfa-attempts", ratelimit.FailClosed, 10, time.Minute),
		mfaPerIP:              ratelimit.New("identity/mfa-per-ip", ratelimit.FailClosed, 30, time.Minute),
		passwordLinkPerActor:  ratelimit.New("identity/password-link-per-actor", ratelimit.FailClosed, 20, time.Hour),
		passwordLinkPerTarget: ratelimit.New("identity/password-link-per-target", ratelimit.FailClosed, 5, time.Hour),
		oidcPerIP:             ratelimit.New(oidcPerIPLimiter, ratelimit.FailClosed, 30, time.Minute),
		capabilitiesPerIP:     ratelimit.New("identity/capabilities-per-ip", ratelimit.FailClosed, 60, time.Minute),
	}
}

// ResetRateLimits clears the auth lockout buckets. The non-production data
// reset calls it so the admin who just wiped the installation is not held out
// of the login and password-reset flows by counters the wipe could not reach.
// The per-credential throughput ceilings elsewhere are not lockouts and are
// left running.
//
// A handler set that did not come from NewHandlers carries no limiters, and then
// there is nothing to clear: it must say so by doing nothing, because the caller
// is a reset handler whose panic would reach an operator as an opaque 500 on a
// wipe that had otherwise finished.
func (h *Handlers) ResetRateLimits() {
	for _, bucket := range []*ratelimit.Limiter{h.loginFailures, h.loginPerIP, h.resetPerEmail, h.resetPerIP, h.changeFailures, h.mfaAttempts, h.mfaPerIP, h.oidcPerIP, h.capabilitiesPerIP} {
		if bucket != nil {
			bucket.Reset()
		}
	}
}

// WithPasswordReset wires the forgot-password flow's outbound-email
// transport. Wired by the composition root when (and only when) the
// operator configured email — absent it the flow stays its explicit 501.
// The link base arrives separately via WithPasswordLinkBase, because an
// installation without email still builds set-password links.
func (h Handlers) WithPasswordReset(m mailer.Mailer) Handlers {
	h.resetMailer = m
	return h
}

// WithMCPResource injects the canonical MCP resource URL the RFC 9728
// protected-resource document advertises. The composition root computes
// it from --public-base-url, never from a request, so the audience the
// OAuth handshake protects can never be steered by an attacker-controlled
// Host header.
// WithAgentGrants binds the standing-grant store and the agents a rep may be
// asked about. Without it, /me/agent-grants answers 404: a deployment with no
// runner has no overnight work to authorize, and asking the rep to grant it
// would be asking a question nothing could act on.
func (h Handlers) WithAgentGrants(store agentgrant.Store, agents []string) Handlers {
	h.agentGrants = store
	h.grantableAgents = slices.Clone(agents)
	return h
}

// WithAgentAPIBase binds the answer to where a passport calls the API, which
// GET /passports reports so the card and the skill bundle name one address.
func (h Handlers) WithAgentAPIBase(base func(*http.Request) string) Handlers {
	h.agentAPIBase = base
	return h
}

func (h Handlers) WithMCPResource(resource string) Handlers {
	h.mcpResource = resource
	return h
}

// Login implements (POST /auth/login). The route is public; the singleton
// company is bound by the middleware (installation.go).
func (h Handlers) Login(w http.ResponseWriter, r *http.Request) {
	// Before the body is read, and before any budget is spent: a deployment
	// that closed the password door owes every caller the same answer whatever
	// they posted, and a refusal that ran the throttle first would let an
	// installation with no password method still be pushed into rate-limiting
	// the address it is not authenticating.
	if !h.passwordLoginOffered() {
		httperr.NotImplementedBecause(w, r, passwordMethodOff)
		return
	}
	var req identityapi.LoginRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// Throttle BEFORE the Argon2 verification — the work factor that
	// protects the hash is the same one that makes unthrottled attempts
	// a memory DoS. The per-account key counts FAILURES only and pairs
	// the email with the caller's IP: counting attempts on the bare email
	// would let ten bogus posts lock the real owner out of their own
	// account from anywhere.
	accountKey := strings.ToLower(string(req.Email)) + "|" + httpserver.ClientIP(r)
	if !h.loginPerIP.Allow(httpserver.ClientIP(r)) {
		httperr.Write(w, r, ratelimit.Refused(h.loginPerIP))
		return
	}
	if h.loginFailures.Blocked(accountKey) {
		httperr.Write(w, r, ratelimit.Refused(h.loginFailures))
		return
	}

	id, session, err := h.svc.Login(httpserver.WithRequestOrigin(r.Context(), r), string(req.Email), req.Password, presentedDeviceProof(r))
	if err != nil {
		if errors.Is(err, ErrBadCredentials) {
			h.loginFailures.Record(accountKey)
			httperr.Unauthorized(w, r, "invalid email or password")
			return
		}
		if owed, ok := errors.AsType[*challengeOwed](err); ok {
			// Password verified; the member owes a second factor. Hand back a
			// signed, short-lived challenge and no session — the flow resumes at
			// /auth/mfa. A 202, not a 200, so a client that predates MFA never
			// reads this as signed-in.
			h.writeMFAChallenge(w, r, owed.challenge)
			return
		}
		httperr.Write(w, r, err)
		return
	}

	me, err := h.me(r.Context(), id)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	setSessionCookie(w, session.Token, h.svc.sessionLifetimes().Absolute)
	setDeviceCookie(w, session.DeviceProof)
	httperr.WriteJSON(w, http.StatusOK, me)
}

// Logout implements (POST /auth/logout): revoke + clear, idempotent, 204.
func (h Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		if err := h.svc.Logout(r.Context(), cookie.Value); err != nil {
			httperr.Write(w, r, err)
			return
		}
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// GetCurrentPrincipal implements (GET /me).
//
// Human sessions only. A passport bearer is admitted as an agent principal and
// never binds the session identity read here (serveAsAgent below), so an agent
// arrives without one and is answered 401 rather than a partial profile — which
// is why the contract's passport claim is deprecated as permanently null.
func (h Handlers) GetCurrentPrincipal(w http.ResponseWriter, r *http.Request, params identityapi.GetCurrentPrincipalParams) {
	id, ok := identityFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, "no session")
		return
	}
	// The authorization snapshot is this principal's alone and outlives nothing:
	// a shared cache that served it to the next caller would hand them someone
	// else's capabilities, and a stored copy would survive the role change that
	// revoked them.
	me, err := h.me(r.Context(), id)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	if params.Prepare != nil && *params.Prepare == identityapi.GetCurrentPrincipalParamsPrepareAnalytics && h.analyticsStartup != nil {
		me.AnalyticsStartup = h.readAnalyticsStartup(actorCtx(r.Context(), id))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	httperr.WriteJSON(w, http.StatusOK, me)
}

// setSessionCookie keeps the cookie until the session's absolute expiry, so
// closing the browser signs nobody out. Every caller has just opened the
// session, and the server still checks the idle window and revocation.
func setSessionCookie(w http.ResponseWriter, token string, lifetime time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookieName, Value: token, MaxAge: int(lifetime / time.Second),
		Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// setDeviceCookie keeps the device proof across browser restarts and logouts —
// outliving the session is its purpose. It carries the session cookie's
// attributes, so no script reads it and no cross-site request sends it.
func setDeviceCookie(w http.ResponseWriter, proof string) {
	http.SetCookie(w, &http.Cookie{
		Name: DeviceCookieName, Value: proof, MaxAge: int(deviceProofTTL / time.Second),
		Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// presentedDeviceProof is the proof the browser sent, or empty when it sent
// none — which the lock judges exactly like a proof that does not vouch.
func presentedDeviceProof(r *http.Request) string {
	cookie, err := r.Cookie(DeviceCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookieName, Value: "", MaxAge: -1,
		Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// WithReaderRenderingAvailable exposes model capability without exposing model credentials.
func (h Handlers) WithReaderRenderingAvailable(available bool) Handlers {
	h.readerRenderingAvailable = available
	return h
}
