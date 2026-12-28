// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The A2 authorization server (B-EP06.18b, B-EP03.14/.15, ADR-0013):
// OAuth 2.1 shape — authorization-code + PKCE S256 ONLY, public clients
// via Dynamic Client Registration, RFC 8414/9728 metadata, RFC 8707
// audience binding. There is no third-party IdP in the agent path: the
// token minted at the end IS an Agent Seat Passport, so every later
// call re-authenticates against live passport + human state and
// revocation binds mid-session exactly like the A1 path.

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// authorization codes are single-use couriers; five minutes is
// generous for a redirect round-trip.
const authCodeTTL = 5 * time.Minute

// OAuthRouter serves the authorization-server endpoints. Mounted
// behind the same workspace/session middleware as /v1: register, token
// and revoke are public (the workspace binds from the installation resolver,
// never from anything the request carries);
// the consent POST demands the signed-in human whose authority the
// passport will borrow, and the consent GET admits a session-less one
// for the sole purpose of sending them somewhere they can sign in.
func (h Handlers) OAuthRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/register", h.oauthRegister)
	mux.HandleFunc("GET "+authorizePath, keepOpener(h.oauthConsentRedirect))
	mux.HandleFunc("POST "+authorizePath, keepOpener(h.oauthAuthorize))
	mux.HandleFunc("POST /oauth/token", h.oauthToken)
	mux.HandleFunc("POST /oauth/revoke", h.oauthRevoke)
	return mux
}

// keepOpener lets a client that runs the consent flow in a popup read the code
// back through window.opener. Set on the route, not by path, so an unmounted
// connector's 404 here matches every other 404.
func keepOpener(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cross-Origin-Opener-Policy", httpserver.OpenerPolicyPopup)
		next(w, r)
	}
}

func (h Handlers) oauthRegister(w http.ResponseWriter, r *http.Request) {
	methods, err := h.registrationMethods(r.Context())
	if err != nil {
		oauthError(w, http.StatusServiceUnavailable, oauthErrTemporarilyUnavailable,
			"client registration settings could not be read")
		return
	}
	// Switched off, the endpoint answers as a server that never had one.
	if !methods.Dynamic {
		http.NotFound(w, r)
		return
	}
	// The bound is httperr's and the answer RFC 7591's `{"error": …}`. A member
	// map, because the struct decode refuses the unknown keys §2 says to ignore.
	var members map[string]json.RawMessage
	if err := httperr.DecodeOrRefusal(w, r, &members); err != nil {
		logRegistrationRefused(r, oauthErrInvalidClientMetadata, "document")
		if httperr.BodyTooLarge(err) {
			oauthError(w, http.StatusRequestEntityTooLarge, oauthErrInvalidClientMetadata,
				"registration document exceeds the 1 MiB cap")
			return
		}
		oauthError(w, http.StatusBadRequest, oauthErrInvalidClientMetadata,
			"the registration document must be one JSON object")
		return
	}
	req, refusal := parseDCR(members)
	if refusal != nil {
		logRegistrationRefused(r, refusal.code, refusal.member)
		oauthError(w, http.StatusBadRequest, refusal.code, refusal.description)
		return
	}

	clientID, err := randomToken()
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	ctx := r.Context()
	err = h.svc.db.Tx(ctx, func(tx pgx.Tx) error {
		return insertDynamicClient(ctx, tx, h.unusedDynamicClientLimit(), clientID, req)
	})
	if errors.Is(err, errSelfMadeClientsFull) {
		w.Header().Set("Retry-After", strconv.Itoa(selfMadeClientsFullRetryAfter))
		oauthError(w, http.StatusTooManyRequests, oauthErrTemporarilyUnavailable, selfMadeClientsFullDescription)
		return
	}
	if errors.Is(err, database.ErrNoWorkspace) {
		// Registration is per tenant; the request's host resolved to none.
		oauthError(w, http.StatusBadRequest, "invalid_request", "no workspace resolved for this request")
		return
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, req.registered(clientID))
}

// logRegistrationRefused is the operator's only record of why a registration
// failed; the client reads the description in its answer.
func logRegistrationRefused(r *http.Request, code, member string) {
	slog.InfoContext(r.Context(), "a client registration was refused", "error", code, "member", member)
}

// authorizePath is the consent endpoint. Four things have to agree on it and
// each would break differently if they drifted: the two routes above, the
// consent cookie's Path (oauth_consentnonce.go — scoped to exactly this
// endpoint, which is what keeps the nonce off every route the SPA can call), the
// middleware predicate that admits the GET without a session (isConsentEntry,
// middleware.go), and the authorization_endpoint discovery advertises
// (oauth_discovery.go), which a client follows before any of this runs.
const authorizePath = "/oauth/authorize"

// authorizeRequest is the validated, not-yet-consented authorize call.
type authorizeRequest struct {
	ClientID      string
	ClientName    string
	RedirectURI   string
	Scopes        []string
	Offline       bool
	CodeChallenge string
	Resource      string
	State         string
}

// validateAuthorize checks everything about the request EXCEPT consent:
// response type, mandatory PKCE S256, scopes, known client, registered
// redirect. No code exists until the human approves.
func (h Handlers) validateAuthorize(r *http.Request, q url.Values) (authorizeRequest, string, string) {
	if q.Get(oauthParamResponseType) != oauthResponseTypeCode {
		return authorizeRequest{}, "unsupported_response_type", "only response_type=code"
	}
	// S256 is mandatory (OAuth 2.1): no challenge and the downgrade to
	// plain are both refused before any code exists.
	if q.Get(oauthParamCodeChallengeMethod) != pkceMethodS256 || len(q.Get(oauthParamCodeChallenge)) < 43 {
		return authorizeRequest{}, "invalid_request", "PKCE S256 code_challenge is required"
	}
	scopes, offline, err := parseOAuthScopes(q.Get(oauthParamScope))
	if err != nil {
		return authorizeRequest{}, "invalid_scope", err.Error()
	}
	req := authorizeRequest{
		ClientID:      q.Get(oauthParamClientID),
		RedirectURI:   q.Get(oauthParamRedirectURI),
		Scopes:        scopes,
		Offline:       offline,
		CodeChallenge: q.Get(oauthParamCodeChallenge),
		Resource:      q.Get(oauthParamResource),
		State:         q.Get(oauthParamState),
	}
	// RFC 8707: a present audience must name this installation's MCP
	// endpoint, checked before any code exists — a refused audience must
	// mint nothing. Absent resource stays accepted (older clients omit
	// it) and is stored NULL below. An unset h.mcpResource (no
	// --public-base-url configured) can never equal a present resource,
	// so this fails closed rather than treating "no canonical value" as
	// "matches everything" — unreachable through the mounted routes
	// today (the api refuses to boot the connector gate without
	// --public-base-url, and /oauth/* is only mounted when that gate is
	// on), but the comparison must hold on its own regardless of how it
	// is reached.
	if req.Resource != "" && req.Resource != h.mcpResource {
		return authorizeRequest{}, "invalid_target", "the requested resource is not this installation's MCP endpoint"
	}
	// A metadata-document client resolves ITSELF, into the same row every other
	// client is looked up from — so everything below is one lookup whichever
	// door the client came through, and a CIMD client is disabled, deleted and
	// revoked by exactly the machinery that governs a registered one.
	//
	// A resolution failure is invalid_client and NOTHING more specific. The
	// caller chose the URL, so a detailed answer here — "connection refused",
	// "not JSON", "203 bytes over" — is a probe of the deployment's network
	// with this server as the prober, reported back to the prober.
	ctx := r.Context()
	methods, err := h.registrationMethods(ctx)
	if err != nil {
		return authorizeRequest{}, oauthErrTemporarilyUnavailable, "client registration settings could not be read"
	}
	// Checked before resolution, so a switched-off method fetches nothing.
	if !methods.MetadataDocument && cimdClientID(req.ClientID) == nil {
		return authorizeRequest{}, oauthErrUnauthorizedClient, refusedMethodDescription
	}
	if err := h.svc.resolveCIMDClient(ctx, req.ClientID, h.unusedDynamicClientLimit()); errors.Is(err, errSelfMadeClientsFull) {
		return authorizeRequest{}, oauthErrTemporarilyUnavailable, selfMadeClientsFullDescription
	} else if err != nil && !errors.Is(err, errNotCIMD) {
		return authorizeRequest{}, oauthErrInvalidClient, "unknown client_id"
	}
	err = h.svc.db.Tx(ctx, func(tx pgx.Tx) error {
		var (
			uris       []string
			createdVia string
		)
		// A disabled or deleted client reads as UNKNOWN, deliberately: the same
		// answer an unregistered client_id gets, so the refusal tells an
		// attacker nothing about whether a client exists and has been switched
		// off.
		err := tx.QueryRow(ctx,
			`SELECT c.client_name, c.redirect_uris, c.created_via FROM oauth_client c
			  WHERE c.client_id = $1 AND `+liveClientPredicate,
			req.ClientID).Scan(&req.ClientName, &uris, &createdVia)
		if errors.Is(err, pgx.ErrNoRows) {
			return errUnknownClient
		}
		if err != nil {
			return err
		}
		// The redirect is checked first: an unregistered URI is answered to the
		// caller, so it never reaches the consent screen, not even to be refused.
		if !slices.ContainsFunc(uris, func(registered string) bool {
			return redirectURIMatches(registered, req.RedirectURI)
		}) {
			return errRedirectMismatch
		}
		if !methods.admits(createdVia) {
			return errMethodOff
		}
		return nil
	})
	switch {
	case errors.Is(err, errUnknownClient):
		return authorizeRequest{}, oauthErrInvalidClient, "unknown client_id"
	case errors.Is(err, errMethodOff):
		return authorizeRequest{}, oauthErrUnauthorizedClient, refusedMethodDescription
	case errors.Is(err, errRedirectMismatch):
		// Never redirect to an unregistered URI — answer the caller.
		return authorizeRequest{}, "invalid_request", "redirect_uri is not registered for this client"
	case err != nil:
		return authorizeRequest{}, "server_error", "authorize lookup failed"
	}
	return req, "", ""
}

// oauthConsentRedirect (GET) validates the request, arms the consent nonce
// and redirects the browser to the consent screen. It never mints a code: a
// GET riding an existing session must not be able to authorize anything
// — a DCR-registered client luring a signed-in admin onto this URL
// would otherwise silently borrow their authority (OAuth CSRF).
func (h Handlers) oauthConsentRedirect(w http.ResponseWriter, r *http.Request) {
	if _, ok := identityFrom(r.Context()); !ok {
		// A human who runs `claude mcp add` arrives here in a browser that may
		// carry no session at all, and the endpoint cannot ask for one: it serves
		// no HTML. The SPA can — AuthGate renders the login screen in place at
		// whatever route was asked for — so the answer is the screen, and the human
		// signs in without losing the request.
		//
		// It carries the request and NOTHING this endpoint has not yet done:
		// no nonce (there is no human to bind one to) and no validated value
		// (validateAuthorize has not run). Once signed in the screen re-enters this
		// endpoint, which then validates and arms as usual. This redirect cannot
		// loop: its target is the SPA document, a route this api does not serve, so
		// nothing behind it redirects again on its own.
		redirectToConsentScreen(w, r, consentScreenParams(r.URL.Query()))
		return
	}
	req, oauthCode, detail := h.validateAuthorize(r, r.URL.Query())
	switch oauthCode {
	case "":
	case oauthErrUnauthorizedClient:
		// The human is in a browser, not the client, so a switched-off method
		// is said on the screen, in their own language.
		refuseToConsentScreen(w, r, r.URL.Query(), consentErrorMethodOff)
		return
	case oauthErrTemporarilyUnavailable:
		oauthError(w, http.StatusServiceUnavailable, oauthCode, detail)
		return
	default:
		oauthError(w, http.StatusBadRequest, oauthCode, detail)
		return
	}
	nonce, err := randomToken()
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	armConsentCookie(w, nonce)

	// The consent SCREEN lives in the SPA; this endpoint stays where discovery
	// advertises it and keeps doing the work only the server can: validate the
	// request and arm the consent nonce.
	redirectToConsentScreen(w, r, consentHandoffParams(req, nonce))
}

// oauthAuthorize (POST) is the consent decision: same-site by header,
// nonce-bound to the browser that saw the form, and only THEN a code.
func (h Handlers) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	id, ok := identityFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, "authorization requires the signed-in human whose authority the agent will borrow")
		return
	}
	// Modern browsers stamp the initiator; a cross-site POST is refused
	// outright (defense in depth over the nonce).
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		oauthError(w, http.StatusForbidden, "access_denied", "cross-site consent is refused")
		return
	}
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "malformed form body")
		return
	}
	if !consentNonceNowProven(r) {
		// The ordinary cause is a human who left the screen open past the cookie's
		// five minutes, and nothing there is recoverable: a nonce this browser can
		// no longer prove fails identically however often it is re-presented. So the
		// screen gets the request without one and states the only way forward —
		// start again from the client. A forged nonce lands here too and gets the
		// same answer: it minted nothing either way.
		refuseToConsentScreen(w, r, url.Values(r.PostForm), consentErrorStale)
		return
	}

	// A POST that fails validation is read by the human's browser, not by the
	// client, so the refusal goes to the screen and validateAuthorize's
	// client-facing code and description stay behind: the screen states the
	// refusal in the human's own language, and the specific code is a client
	// developer's vocabulary, delivered on the GET where a client developer looks.
	req, refusal, _ := h.validateAuthorize(r, url.Values(r.PostForm))
	if refusal == oauthErrUnauthorizedClient {
		refuseToConsentScreen(w, r, url.Values(r.PostForm), consentErrorMethodOff)
		return
	}
	if refusal != "" {
		refuseToConsentScreen(w, r, url.Values(r.PostForm), consentErrorInvalid)
		return
	}

	// Deny is answered to the CLIENT, not to the browser: RFC 6749 §4.1.2.1
	// says the client learns access_denied at its own redirect_uri with its
	// state echoed, so it stops waiting instead of hanging on a tab the human
	// closed. It is judged AFTER the nonce check — a forged deny is still a
	// forgery — and mints nothing: no grant, no code.
	if r.PostForm.Get("deny") != "" {
		clearConsentCookie(w)
		h.redirectToClient(w, r, req, url.Values{oauthParamError: {"access_denied"}})
		return
	}

	// The human GRANTS the scopes they ticked. The client's own request is not
	// a second ceiling: every mainstream MCP client sends no scope parameter at
	// all, so intersecting with it would make every real connection read-only
	// whatever the human chose.
	// Areas outside the role's reach were never on the screen, so they are
	// refused like a scope outside the vocabulary.
	areas, err := parseConsentedAreas(r.PostForm.Get(fieldAreas))
	if err == nil && h.admitReachable(r.Context(), areas) != nil {
		err = fmt.Errorf("an area the role does not reach: %w", apperrors.ErrInvalidArgument)
	}
	var code string
	if err == nil {
		code, err = h.svc.mintConsentedAuthorizationCode(
			r.Context(), id, currentSessionHash(r), consentChoice{replace: r.PostForm.Get("replace_grant"), scopes: r.PostForm.Get("scopes"), areas: areas}, req,
		)
	}
	if errors.Is(err, errConsentingSessionEnded) {
		httperr.Unauthorized(w, r, "your session ended before the consent was saved; sign in again and start from the client")
		return
	}
	if errors.As(err, new(auth.RecentSignInRequiredError)) {
		refuseToConsentScreen(w, r, url.Values(r.PostForm), consentErrorReprove)
		return
	}
	if errors.Is(err, apperrors.ErrInvalidArgument) {
		// Not something the human's next click fixes: this server rendered
		// five checkboxes over a closed vocabulary, so a scope list it will
		// not accept did not come from that screen.
		refuseToConsentScreen(w, r, url.Values(r.PostForm), consentErrorInvalid)
		return
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	clearConsentCookie(w)
	h.redirectToClient(w, r, req, url.Values{"code": {code}})
}

var (
	errUnknownClient    = errors.New("oauth: unknown client")
	errRedirectMismatch = errors.New("oauth: redirect mismatch")
	errMethodOff        = errors.New("oauth: registration method switched off")
)

const refusedMethodDescription = "an admin has turned off this way of registering a client"

// oauthError is the RFC 6749 §5.2 error shape.
// selfMadeClientsFullDescription answers a registration refused at the ceiling
// on unused self-made clients, which clears as their sign-in windows pass.
const selfMadeClientsFullDescription = "too many new clients are waiting for their first sign-in; try again later"

// selfMadeClientsFullRetryAfter is the wait, in seconds, a refused registration
// is told to take. Room appears once the oldest waiting client leaves its window.
const selfMadeClientsFullRetryAfter = 60

func oauthError(w http.ResponseWriter, status int, code, description string) {
	w.Header().Set("Cache-Control", "no-store")
	httperr.WriteJSON(w, status, map[string]string{oauthParamError: code, "error_description": description})
}

// ScopeOfflineAccess is the scope Claude appends to ask for a refresh
// token (§5.2). It requests session lifetime, not access: parseOAuthScopes
// accepts it but never returns it as a passport scope — validScopes has
// no entry for it, so the passport mint would reject it as unknown if it
// ever got that far.
const ScopeOfflineAccess = "offline_access"

// parseOAuthScopes splits the space-delimited scope parameter and refuses
// anything outside the closed read|draft|write|send|enrich vocabulary — the
// refusal is what this function is for, since it happens before any code
// exists. offline reports whether the caller asked for offline_access, and the
// returned scopes never include it: it buys the connection's lifetime, and a
// scope list is read as record authority wherever it travels.
//
// The scopes themselves grant nothing. The consent screen offers a fixed
// vocabulary without consulting this list at all (offlineRequested,
// oauth_consent.go) — what the human ticks there is what the code records
// (parseConsentedScopes, oauth_consentcommit.go) — so what survives of this
// list is the string the screen posts back (formScope, oauth_consentscreen.go),
// which carries the offline marker home.
func parseOAuthScopes(raw string) (scopes []string, offline bool, err error) {
	if strings.TrimSpace(raw) == "" {
		return []string{string(principal.ScopeRead)}, false, nil
	}
	for sc := range strings.FieldsSeq(raw) {
		if sc == ScopeOfflineAccess {
			offline = true
			continue
		}
		if !validScopes[principal.Scope(sc)] {
			return nil, false, fmt.Errorf("scope %q is not one of %s", sc, passportScopeList())
		}
		scopes = append(scopes, sc)
	}
	// A raw string that named no access scope at all — offline_access is
	// the only marker that can cause this, since anything else unknown
	// already errored above — carries no authority to deny outright: it is
	// the same "nothing asked for" situation as the blank-string case
	// above, not a client mistake. The condition is the empty OUTCOME
	// rather than the literal "offline_access", so any future marker-style
	// scope that reduces the list to nothing answers the same way.
	//
	// The default decides nothing about authority: it cannot reach a passport
	// mint on any path. All it settles is that the scope parameter travelling
	// to the consent screen, and re-parsed when that screen posts back, names
	// read rather than nothing.
	if len(scopes) == 0 {
		scopes = []string{string(principal.ScopeRead)}
	}
	return scopes, offline, nil
}

func randomToken() (string, error) {
	return randomTokenOfLength(32)
}

// randomTokenOfLength is randomToken's own recipe generalized by size, so a
// caller needing a different byte count (ssologin.go's PKCE verifier, at
// RFC 7636's recommended length) shares the one entropy-and-encoding path
// every OAuth token in this module already goes through, rather than a
// second copy of the same three lines.
func randomTokenOfLength(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("oauth: entropy: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
