// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package httpserver is the HTTP chassis (ADR-0054 §5): the middleware
// every process role's HTTP surface rides — correlation scope, security
// headers, panic recovery, the health probe. Platform owns no domain:
// route assembly and module wiring live in the composition layer.
package httpserver

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/instrument"
	"github.com/margince/margince/backend/internal/shared/kernel/capabilitypath"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// BaseURL is the prefix the contract surface is mounted under. It lives in the
// chassis rather than at the mount site because a module that has to recognise
// one of its own routes by address — an admission exemption, say — otherwise
// hand-copies this string from a package it is forbidden to import, and the two
// then drift with nothing to notice.
const BaseURL = "/v1"

// ResponseDeadline is how long an ordinary response has to be written, and
// therefore how long the handler behind it is allowed to run.
//
// It lives in the chassis rather than beside http.Server for the same reason
// BaseURL does: two mechanisms enforce this one fact — the server's
// WriteTimeout, and the request context the composition layer bounds — and a
// value hand-copied into the second drifts from the first with nothing to
// notice. A route that needs longer says so per route and sets both together.
const ResponseDeadline = 30 * time.Second

// Healthz answers the unauthenticated liveness probe.
func Healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// BodyCeiling answers the byte ceiling one request's body rides under.
//
// Supplied by the composition layer, because the answer depends on which ROUTE
// is being addressed and platform owns no routes. A nil ceiling means the JSON
// bound governs everything, which is the safe reading for any mount that has
// not thought about it.
type BodyCeiling func(*http.Request) int64

// LimitBodies caps every request body so no handler — including ones decoding
// r.Body directly — can be fed an unbounded payload. Reads past the cap fail
// with http.MaxBytesError.
//
// A body's ceiling is decided by the route it is addressed to, NEVER by what
// the sender says the body is. That distinction is the whole security property
// here: a handful of routes carry files and need a wider bound, and every other
// route must be unable to obtain that bound by asking. Choosing on
// `Content-Type` alone would hand the wide ceiling to all ~400 routes — several
// of which decode `r.Body` with no bound of their own, two of them without
// authentication — for the cost of one header.
//
// The bound is also not an exemption anywhere: a handler's own MaxBytesReader
// can only tighten what this middleware already applied, never widen it, so a
// route whose declared cap exceeds its ceiling has a cap that never runs.
func LimitBodies(ceiling BodyCeiling, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, bodyCeiling(ceiling, r))
		}
		next.ServeHTTP(w, r)
	})
}

func bodyCeiling(ceiling BodyCeiling, r *http.Request) int64 {
	if ceiling == nil {
		return httperr.MaxBodyBytes
	}
	return ceiling(r)
}

// PermissionsPolicy denies every powerful browser feature the app does not
// use. The one it does, writing to the clipboard (the copy buttons), is
// allowed for this origin alone. frontend/nginx.conf sends the same value on
// the app shell, and a test there holds the two equal.
const PermissionsPolicy = "accelerometer=(), autoplay=(), camera=(), clipboard-read=(), " +
	"clipboard-write=(self), display-capture=(), encrypted-media=(), fullscreen=(), " +
	"geolocation=(), gyroscope=(), hid=(), idle-detection=(), magnetometer=(), " +
	"microphone=(), midi=(), payment=(), picture-in-picture=(), " +
	"publickey-credentials-get=(), screen-wake-lock=(), serial=(), usb=(), " +
	"xr-spatial-tracking=()"

// The Cross-Origin-Opener-Policy values. An MCP client may open the OAuth
// consent flow in a popup and read the code back through window.opener.
// same-origin on any page of that flow cuts the popup off for good, so those
// pages send OpenerPolicyPopup over the OpenerPolicyIsolated set here.
const (
	OpenerPolicyIsolated = "same-origin"
	OpenerPolicyPopup    = "unsafe-none"
)

// SecureHeaders sets the browser-facing response headers on everything —
// UI and API alike. The session middleware refuses cross-origin cookie writes;
// these close what that does not: framing (clickjacking), MIME sniffing,
// and referrer leakage. Public record cards use same-origin external scripts;
// inline scripts remain blocked. Inline styles support the app on this origin.
func SecureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; "+
				"style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		// HSTS: the app is only ever reached through a TLS-terminating
		// front end (cookies are Secure), so pin the browser to HTTPS for
		// two years and forbid a downgrade on the next visit. A browser
		// ignores it on the plain-HTTP hop, so it is safe to set always.
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		h.Set("Permissions-Policy", PermissionsPolicy)
		// Isolated on every route, and on a route that does not exist. Of the
		// popup pages, /oauth/authorize overrides it (identity.keepOpener) and
		// nginx serves /consent with its own value.
		h.Set("Cross-Origin-Opener-Policy", OpenerPolicyIsolated)
		// Nothing here is meant to be embedded by another origin.
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// ConfiguredOrigin reduces a configured public URL to the scheme+host a client
// outside the fronting proxy dereferences. Consumers: the OAuth discovery
// documents (RFC 8414 / RFC 9728), the 401 challenge's resource_metadata
// pointer and the connector's Origin allowlist — every place this process tells
// a client where it lives.
//
// It reads CONFIGURATION, never the request. An origin rebuilt from Host or a
// forwarded header is whatever the sender (or a proxy passing their header on)
// chose, and these documents name the endpoints a client hands its
// authorization code and PKCE verifier to. An unparseable value answers the
// empty string, which each consumer treats as "nothing to advertise".
func ConfiguredOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// BearerToken reads the credential out of an Authorization header value, and
// it is the ONE reading of it in this process — /v1, the MCP transport and the
// provider push webhooks all come here. Two spellings meant the same
// credential authenticated on one transport and 401'd on the other, which a
// client experiences as an infinite re-authorization loop against a token that
// is perfectly valid.
//
// The scheme name is matched case-INSENSITIVELY (RFC 7235 §2.1 makes it a
// case-insensitive token; `bearer` is a shape real clients send), and the
// prefix must actually be present: a TrimPrefix-style read would accept a
// header that never carried it, turning an unrelated credential — or a Basic
// header — into a token lookup. An empty credential after the scheme reads as
// no credential at all, so a caller never looks up "".
func BearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

// Correlate opens the per-request trace scope: one freshly minted
// correlation_id groups every event the request's writes emit. It is minted server-side and never taken from a request header. A
// client that could set it could stitch itself into another tenant's story.
// The response names it in X-Request-Id. That joins a HAR row, or an error
// shown in the app, to the access log line and the events of the request.
func Correlate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := ids.NewV7()
		ctx := principal.WithCorrelationID(r.Context(), id)
		w.Header().Set("X-Request-Id", id.String())
		// Deprecated alias for clients that read the older name.
		w.Header().Set("X-Correlation-ID", id.String())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RecoverPanics is the outermost guard: a panicking handler answers an
// opaque 500 instead of killing the connection (and taking pre-Go-1.21
// servers down with it). The panic value and stack are logged — the one
// place observability matters most must never be a silent 500.
// http.ErrAbortHandler passes through, so net/http drops a connection whose
// body has begun; answering it here would end that stream cleanly.
func RecoverPanics(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if aborted, isErr := rec.(error); isErr && errors.Is(aborted, http.ErrAbortHandler) {
					panic(rec)
				}
				stack := debug.Stack()
				log.ErrorContext(r.Context(), "handler panic",
					"panic", rec, "method", r.Method, "path", capabilitypath.Redact(r.URL.Path),
					"stack", string(stack))
				httperr.Write(w, r, &httperr.DetailedError{
					Status: http.StatusInternalServerError, Code: "internal",
				})
				// After the answer, so a slow unit hook does not hold the client.
				instrument.Panic(r.Context(), rec, stack)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
