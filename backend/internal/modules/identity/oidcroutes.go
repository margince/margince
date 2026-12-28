// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The OIDC login flow's routing configuration and wiring — split out of
// ssologin.go (which owns the HTTP handlers and the account
// resolve/link logic) purely to keep that file under the size ceiling.

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/platform/ratelimit"
)

// OIDCRoutes is the fixed set of external URLs the OIDC login flow redirects
// through — never derived from the request Host. A struct rather than three
// positional string parameters: WithOIDCProviders took RedirectBase,
// PostLoginURL, FailureURL positionally before this type existed, and a
// transposed pair of same-typed arguments there compiles clean and ships a
// login that lands every success on the failure page.
type OIDCRoutes struct {
	// RedirectBase is the api's own externally-reachable origin — where
	// GOOGLE sends the browser back (the authorization request's
	// redirect_uri).
	RedirectBase string
	// PostLoginURL is the SPA's origin — where the callback sends the
	// browser on success.
	PostLoginURL string
	// FailureURL is the SPA's neutral failure marker — where the callback
	// sends the browser on refusal.
	FailureURL string
}

// landingURL is where a completed sign-in goes. The consent screen sits on the
// post-login page's origin, which is the SPA's even where the api has its own.
func (r OIDCRoutes) landingURL(returnToConsent bool) string {
	if !returnToConsent {
		return r.PostLoginURL
	}
	return r.consentScreenURL()
}

// consentFailureURL is the consent screen with the marker FailureURL's route
// carries, so the screen tells the reader the sign-in failed.
func (r OIDCRoutes) consentFailureURL() string {
	marker := ""
	if u, err := url.Parse(r.FailureURL); err == nil {
		if _, query, found := strings.Cut(u.Fragment, "?"); found {
			marker = "?" + query
		}
	}
	return r.consentScreenURL() + marker
}

func (r OIDCRoutes) consentScreenURL() string {
	u, err := url.Parse(r.PostLoginURL)
	if err != nil || u.Host == "" {
		return ConsentScreenPath
	}
	return u.Scheme + "://" + u.Host + ConsentScreenPath
}

// SignInRedirectURI is the one place /auth/oidc/{provider}/callback's absolute
// URL is built, so the authorization request (StartOidcSignIn), the token
// exchange (OidcSignInCallback) and the value shown to an OPERATOR can never
// drift apart — Google matches the registered value byte for byte, and a
// mismatch from a future edit to only one of the three would explain itself to
// nobody.
//
// It takes the base rather than reading a composed Handlers, because the
// operator who most needs this string is the one who has not configured the
// provider yet: the URL is a property of this deployment's own origin, not of
// the credentials that will later be used against it.
func SignInRedirectURI(redirectBase, provider string) string {
	if redirectBase == "" {
		return ""
	}
	return redirectBase + "/auth/oidc/" + provider + "/callback"
}

// callbackURI is what the flow itself sends, from the composed routes.
func (h Handlers) callbackURI(provider string) string {
	return SignInRedirectURI(h.oidcRoutes.RedirectBase, provider)
}

// WithOIDCProviders injects the external identity providers the deployment
// composed for the /auth/oidc/{provider}/start and /callback routes, keyed by
// provider key ("google"). Each is a source rather than a value because the
// client behind it is read when a flow runs — see OIDCProviderSource.
func (h Handlers) WithOIDCProviders(
	providers map[string]OIDCProviderSource,
	signer OIDCStateSigner,
	routes OIDCRoutes,
) Handlers {
	h.oidcProviders = providers
	h.stateSigner = signer
	h.oidcRoutes = routes
	if h.oidcPerIP == nil {
		h.oidcPerIP = ratelimit.New(oidcPerIPLimiter, ratelimit.FailClosed, 30, time.Minute)
	}
	return h
}

// WithOIDCProvidersEnabledFn injects the ONE answer to "which providers may be
// used right now", read fresh on every request so a settings change takes
// effect without a restart.
//
// All three consumers take this same function, and that is the point of it
// being one rather than three checks: GetAuthCapabilities decides which buttons
// to draw, StartOidcSignIn decides whether a flow may begin, and
// OidcSignInCallback decides whether one may complete. Filtering only the
// capabilities response would leave the routes live — the button disappears
// while the endpoint still mints sessions for anyone holding the URL — and
// checking the callback too is what makes disabling a provider stop the flows
// already in flight rather than only the ones not yet started.
//
// It returns an error because the answer comes from a settings read that can
// fail, and every caller must be able to tell "no providers" from "I could not
// find out". The two get different treatment: no providers is a login screen
// with password only, while a failure refuses the sign-in.
func (h Handlers) WithOIDCProvidersEnabledFn(fn func(context.Context) ([]OIDCProviderConfig, error)) Handlers {
	h.oidcProvidersEnabledFn = fn
	return h
}

// oidcProviderRefusal names why the callback may not complete on this
// provider, empty when policy allows it.
func (h Handlers) oidcProviderRefusal(ctx context.Context, provider string) (string, error) {
	enabled, err := h.oidcProviderEnabled(ctx, provider)
	if err != nil {
		return "provider policy", err
	}
	if !enabled {
		return "provider disabled", nil
	}
	return "", nil
}

// oidcProviderEnabled reports whether one provider may be used for a sign-in
// right now. Both routes ask it through this helper, and an unwired seam
// answers "enabled" so a deployment that composed providers without the policy
// keeps working exactly as it did.
func (h Handlers) oidcProviderEnabled(ctx context.Context, provider string) (bool, error) {
	if h.oidcProvidersEnabledFn == nil {
		return true, nil
	}
	enabled, err := h.oidcProvidersEnabledFn(ctx)
	if err != nil {
		return false, err
	}
	for _, p := range enabled {
		if p.Key == provider {
			return true, nil
		}
	}
	return false, nil
}
