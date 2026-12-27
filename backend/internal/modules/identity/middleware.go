// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The HTTP admission middleware fronting /v1: singleton-company
// binding (installation → GUC, ADR-0061) and session authentication
// (cookie → Principal), with the public-path and session-less
// connector-callback exemptions. Split out of handlers.go so each file
// stays one concept (and under the 500-LOC cap); the per-principal
// hand-offs (serveAsAgent/serveAsHuman) and helpers stay in handlers.go.

import (
	"errors"
	"net/http"
	"strings"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
)

// publicRequests need no session; every other /v1 request 401s without one.
// Method is part of the key so a future mutation cannot silently inherit a
// GET-only anonymous exemption.
var publicRequests = map[string]map[string]bool{
	"/v1/assistant/profile":    {http.MethodGet: true},
	"/v1/auth/capabilities":    {http.MethodGet: true},
	"/v1/auth/login":           {http.MethodPost: true},
	"/v1/auth/logout":          {http.MethodPost: true},
	"/v1/auth/forgot-password": {http.MethodPost: true},
	"/v1/auth/reset-password":  {http.MethodPost: true},
	// The merge confirmation link carries its own credential, as a reset does.
	"/v1/auth/confirm-member-merge": {http.MethodPost: true},
	// The second sign-in step, which cannot have a session yet: the signed
	// challenge /v1/auth/login returned IS the credential, and the handler
	// verifies it. Without this entry the 202 from the first step is a dead
	// end, so anyone holding an authenticator can never finish signing in.
	"/v1/auth/mfa": {http.MethodPost: true},
	// The reachability probe external uptime monitors call: a fixed body,
	// no dependency work, nothing disclosed (see compose.Server.GetStatus).
	"/v1/status": {http.MethodGet: true, http.MethodHead: true},
	// Dispact's push receiver: the signature with the sealed events secret is
	// the credential, and the handler checks it before reading anything.
	"/v1/channel-events/dispact":           {http.MethodPost: true},
	"/v1/channel-events/slack":             {http.MethodPost: true},
	"/v1/channel-events/teams/bot":         {http.MethodPost: true},
	"/v1/channel-events/teams/graph":       {http.MethodPost: true},
	"/v1/channel-providers/slack/callback": {http.MethodGet: true},
	// Meta's Embedded Signup returns here: the signed state, its nonce cookie
	// and the admin's live rights authorize the code exchange.
	"/v1/channel-connections/whatsapp/signup/callback": {http.MethodGet: true},
	// Zalo's push receiver: the X-ZEvent-Signature MAC with the sealed OA secret
	// key is the credential, and the handler checks it before reading anything.
	"/v1/channel-events/zalo-oa": {http.MethodPost: true},
	// Meta's WhatsApp webhook. The verify token (GET) and the HMAC signature with
	// the app secret (POST) are the credentials. The handler checks them against
	// the sealed secrets before it stores anything.
	"/v1/channel-events/whatsapp": {http.MethodGet: true, http.MethodPost: true},
	// The OAuth AS endpoints authenticate by their own means: DCR is
	// open (public clients + PKCE), token exchange proves possession via
	// the code + verifier, and RFC 7009 revocation proves it by presenting
	// the credential it is handing back — a client revoking on shutdown, or
	// because a human disconnected inside the client, has no cookie to send.
	// A session requirement there would make the kill switch discovery
	// advertises answer 401 to every real client. authorize is NOT here —
	// it needs the human's session when there is one (isConsentEntry below
	// is where its one asymmetry lives).
	"/oauth/register": {http.MethodPost: true},
	"/oauth/token":    {http.MethodPost: true},
	"/oauth/revoke":   {http.MethodPost: true},
}

// isConsentEntry matches the ONE request that must be served with or without a
// session: GET /oauth/authorize, where a human's consent flow begins.
//
// It is not a public path — a session it can read still binds the human, and
// that human is who the consent screen then belongs to. What it cannot do is
// 401: it serves no HTML, so a human arriving from a client in a browser that
// is not signed in would have their flow end on a JSON body with nothing to
// click. Served without a session, the handler answers with a redirect to the
// SPA — which renders login in place — and does nothing else: no validation,
// no nonce, no row read, nothing minted (oauth.go).
//
// The consent DECISION (POST /oauth/authorize) is deliberately not matched: it
// lends the signed-in human's own authority, and the method test is what keeps
// this asymmetry off it.
func isConsentEntry(r *http.Request) bool {
	return r.Method == http.MethodGet && r.URL.Path == authorizePath
}

// AdmittedWithoutSession reports whether this request reaches its handler with no
// session cookie. ONE spelling, because a route the contract declares `security: []`
// and this rule does not admit is unreachable in production while its handler test
// passes: the test drives the handler, and only this decides what arrives there.
//
// Exported for that reason: the parity gate over crm.yaml asks this rule rather than
// restating it, and a restatement is what drifts.
//
//   - isPublicRequest: the sign-in and discovery routes, each proving its own
//     credential — a signed challenge, a reset token, or nothing to disclose.
//   - /v1/public/: the anonymous booking surface. The singleton company is bound
//     above; principal and rate limits are the public-booking middleware's job,
//     composed downstream.
//   - a capture-connector OAuth callback arrives with neither cookie (SameSite
//     blocks it on the cross-site redirect) nor workspace slug. Its signed `state`
//     is the auth: the handler verifies it and rebuilds the workspace and granting
//     human from it before persisting. An extension unit's OAuth callback is held
//     the same way.
func AdmittedWithoutSession(r *http.Request) bool {
	return isPublicRequest(r) ||
		strings.HasPrefix(r.URL.Path, publicBookingPrefix) ||
		isConnectorOAuthCallback(r.URL.Path) ||
		isExtensionOAuthCallback(r.URL.Path)
}

// publicBookingPrefix is the anonymous booking surface's mount.
const publicBookingPrefix = "/v1/public/"

func isPublicRequest(r *http.Request) bool {
	return publicRequests[r.URL.Path][r.Method] || (r.Method == http.MethodGet && (isOIDCLoginRequest(r.URL.Path) || isOneSegmentCallback(r.URL.Path, "/v1/messenger/")))
}

// isOIDCLoginRequest matches the Google-sign-in login routes,
// /v1/auth/oidc/{provider}/start and /v1/auth/oidc/{provider}/callback — a
// single provider segment, no deeper path, mirroring isConnectorOAuthCallback
// for the same reason: a prefix test alone would also admit a deeper path.
// PATH only, not method — isPublicRequest's own caller pairs this with the
// GET check, the same shape publicRequests' per-path method map gives every
// other entry.
func isOIDCLoginRequest(path string) bool {
	rest, ok := strings.CutPrefix(path, "/v1/auth/oidc/")
	if !ok {
		return false
	}
	for _, suffix := range []string{"/start", "/callback"} {
		if provider, ok := strings.CutSuffix(rest, suffix); ok {
			return provider != "" && !strings.Contains(provider, "/")
		}
	}
	return false
}

// isConnectorOAuthCallback matches the capture-connector OAuth redirect
// targets (/v1/connectors/{provider}/callback). They are session-less by
// construction; the connectorOAuthCallback handler authenticates via the
// signed `state` parameter, never a cookie.
func isConnectorOAuthCallback(path string) bool {
	return isOneSegmentCallback(path, "/v1/connectors/")
}

// isExtensionOAuthCallback matches an extension unit's OAuth redirect target
// (/v1/ext-oauth/{provider}/callback). Its signed state and CSRF cookie hold it,
// as they hold the connector callback; the connect route beside it needs a session.
func isExtensionOAuthCallback(path string) bool {
	return isOneSegmentCallback(path, "/v1/ext-oauth/")
}

// isOneSegmentCallback matches prefix + {provider} + /callback and nothing
// deeper. A prefix/suffix test alone would also admit a path such as
// /v1/connectors/gmail/admin/callback, widening the session bypass.
func isOneSegmentCallback(path, prefix string) bool {
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok {
		return false
	}
	provider, ok := strings.CutSuffix(rest, "/callback")
	return ok && provider != "" && !strings.Contains(provider, "/")
}

// Middleware chains the installation's admission and session authentication.
// A live company admits the request, and a cookie becomes the Principal.
// One installation serves one company (ADR-0061), so no request selects a
// tenant. Public paths are admitted the same way, because login needs a
// company, but they need no session.
func (h Handlers) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuseForeignCookieWrite(w, r) {
			return
		}
		ctx := r.Context()

		_, err := h.svc.InstallationWorkspace(ctx)
		switch {
		case errors.Is(err, ErrNotBootstrapped):
			// An availability state, not an authentication one: the
			// installation cannot serve until an operator bootstraps it.
			// Named plainly, because the condition is operator-facing.
			httperr.ServiceUnavailable(w, r, "installation not ready: "+err.Error())
			return
		case err != nil:
			httperr.Write(w, r, err)
			return
		}

		if AdmittedWithoutSession(r) {
			// Sign-in stays open while locked, so a seat can reach the screen that
			// says so. A chat notice only records a channel that is gone, and its
			// pull waits for the paused worker. The anonymous booking surface is
			// work, and stops; a recipient's preference centre is owed and stays.
			if strings.HasPrefix(r.URL.Path, publicBookingPrefix) {
				if err := h.refuseWhenLocked(ctx, r); err != nil {
					httperr.Write(w, r, err)
					return
				}
			}
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// Agents present a passport bearer token. Agent authority is
		// governed identically on every transport (ADR-0055): reads need
		// the read scope here; a MUTATING call is not refused at the
		// transport — it proceeds into the contract router, where the
		// agent gate resolves the operation's 🟢/🟡 tier against the
		// tool's declared scope and either admits, stages an approval,
		// or default-denies an un-tiered operation.
		if bearer := httpserver.BearerToken(r.Header.Get("Authorization")); bearer != "" {
			h.serveAsAgent(ctx, w, r, next, bearer)
			return
		}
		if isConsentEntry(r) {
			h.serveAsOptionalHuman(ctx, w, r, next)
			return
		}
		h.serveAsHuman(ctx, w, r, next)
	})
}
