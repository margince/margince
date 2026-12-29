// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/oidctoken"
	"github.com/margince/margince/backend/internal/compose/oidctoken/oidctokentest"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
)

func TestGoogleSignInConfigEnabled(t *testing.T) {
	complete := GoogleSignInConfig{
		ClientID: "cid", ClientSecret: "secret", StateKey: "0123456789012345678901234567890123",
		RedirectBase: "https://app.example.com", PostLoginURL: "/", FailureURL: "/#/login?oidc=failed",
	}
	if !complete.Enabled() {
		t.Fatal("expected Enabled() true for a fully configured GoogleSignInConfig")
	}

	incomplete := complete
	incomplete.StateKey = ""
	if incomplete.Enabled() {
		t.Fatal("expected Enabled() false when the state key is missing")
	}
	if got := incomplete.MissingFields(); len(got) != 1 || got[0] != "state key (>=32B)" {
		t.Fatalf("MissingFields() = %v", got)
	}
}

func TestWithGoogleSignInAbsentIsNoOp(t *testing.T) {
	opt := WithGoogleSignIn(GoogleSignInConfig{})
	if opt == nil {
		t.Fatal("WithGoogleSignIn must always return a valid Option, even unconfigured")
	}
	var s Server
	opt(&s, nil) // must not panic on a zero config

	req := httptest.NewRequest(http.MethodGet, "/v1/auth/capabilities", nil)
	rec := httptest.NewRecorder()
	s.GetAuthCapabilities(rec, req)
	var body struct {
		OidcProviders []struct{ Key string } `json:"oidc_providers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(body.OidcProviders) != 0 {
		t.Fatalf("an unconfigured GoogleSignInConfig must not report any oidc_providers, got %+v", body.OidcProviders)
	}
}

func TestWithGoogleSignInCompleteMountsAndReportsCapability(t *testing.T) {
	opt := WithGoogleSignIn(GoogleSignInConfig{
		ClientID: "cid", ClientSecret: "secret", StateKey: "0123456789012345678901234567890123",
		RedirectBase: "https://app.example.com", PostLoginURL: "/", FailureURL: "/#/login?oidc=failed",
	})
	var s Server
	opt(&s, nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/auth/capabilities", nil)
	rec := httptest.NewRecorder()
	s.GetAuthCapabilities(rec, req)
	var body struct {
		OidcProviders []struct{ Key, Label string } `json:"oidc_providers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(body.OidcProviders) != 1 || body.OidcProviders[0].Key != "google" {
		t.Fatalf("oidc_providers = %+v, want one entry keyed google", body.OidcProviders)
	}

	startReq := httptest.NewRequest(http.MethodGet, "/v1/auth/oidc/google/start", nil)
	startRec := httptest.NewRecorder()
	s.StartOidcSignIn(startRec, startReq, "google", identityapi.StartOidcSignInParams{})
	if startRec.Code != http.StatusFound {
		t.Fatalf("StartOidcSignIn status = %d, want 302 (the route the capability just advertised must actually be mounted)", startRec.Code)
	}
}

// Only a start that asks for the consent screen signs the marker into the
// state cookie the callback reads.
func TestStartSignsTheConsentMarkerOnlyWhenAsked(t *testing.T) {
	const key = "0123456789012345678901234567890123"
	var s Server
	WithGoogleSignIn(GoogleSignInConfig{
		ClientID: "cid", ClientSecret: "secret", StateKey: key,
		RedirectBase: "https://app.example.com", PostLoginURL: "/", FailureURL: "/#/login?oidc=failed",
	})(&s, nil)
	consent := identityapi.StartOidcSignInParamsReturnConsent
	for _, tc := range []struct {
		name   string
		params identityapi.StartOidcSignInParams
		want   bool
	}{
		{"consent screen", identityapi.StartOidcSignInParams{Return: &consent}, true},
		{"sign-in page", identityapi.StartOidcSignInParams{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			s.StartOidcSignIn(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/oidc/google/start", nil), "google", tc.params)
			var token string
			for _, c := range rec.Result().Cookies() {
				if c.Name == "oidc_login_state" {
					token = c.Value
				}
			}
			st, err := loginStateSignerAdapter{s: newLoginStateSigner([]byte(key))}.Verify(token)
			if err != nil {
				t.Fatalf("status %d, state cookie %q: %v", rec.Code, token, err)
			}
			if st.ReturnToConsent != tc.want {
				t.Fatalf("ReturnToConsent = %v, want %v", st.ReturnToConsent, tc.want)
			}
		})
	}
}

// The audience check is shared by every provider — a token minted for another
// app's client id says nothing about who may sign in here, whoever issued it.
func TestTheAudienceCheckRefusesAnotherAppsToken(t *testing.T) {
	match := audienceIs("cid")
	if err := match(oidctoken.Claims{Aud: oidctoken.Audience{"cid"}}); err != nil {
		t.Fatalf("match(correct aud) = %v, want nil", err)
	}
	if err := match(oidctoken.Claims{Aud: oidctoken.Audience{"someone-elses-client"}}); err == nil {
		t.Fatal("expected a mismatch to be rejected")
	}
	if err := match(oidctoken.Claims{}); err == nil {
		t.Fatal("a token naming no audience at all was accepted")
	}
}

func TestGoogleOIDCVerifierAdapterTranslatesClaims(t *testing.T) {
	rig := oidctokentest.NewRig(t)
	v := oidctoken.NewGoogle(rig.JWKSURL(), oidctoken.IdentityResolvedPerRequest).
		WithHTTPClient(rig.Srv.Client()).
		SetClock(func() time.Time { return rig.Base })
	adapter := googleOIDCVerifierAdapter{v: v, matchIdentity: func(oidctoken.Claims) error { return nil }}

	// A Google token typically carries NO groups claim: the adapter must
	// surface the empty list, never an error — a groupless token simply
	// grants nothing.
	tok := rig.Mint(t, oidctokentest.KID, "RS256", map[string]any{
		"sub": "sub-1", "email": "carol@example.com", "given_name": "Carol",
		"picture": "https://lh3.googleusercontent.com/a/carol",
	})
	claims, err := adapter.Verify(context.Background(), tok)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Email != "carol@example.com" || claims.Subject != "sub-1" || !claims.EmailVerified {
		t.Fatalf("email=%q sub=%q verified=%v", claims.Email, claims.Subject, claims.EmailVerified)
	}
	if claims.GivenName != "Carol" {
		t.Fatalf("given name = %q, want the token's given_name claim", claims.GivenName)
	}
	if claims.Picture != "https://lh3.googleusercontent.com/a/carol" {
		t.Fatalf("picture = %q, want the token's picture claim", claims.Picture)
	}
	if len(claims.Groups) != 0 {
		t.Fatalf("groups = %v for a token carrying no groups claim, want none", claims.Groups)
	}

	// And a token that DOES carry one surfaces it verbatim, for the
	// group→role grants downstream.
	grouped := rig.Mint(t, oidctokentest.KID, "RS256", map[string]any{
		"sub": "sub-1", "email": "carol@example.com", "groups": []string{"sales", "leads"},
	})
	claims, err = adapter.Verify(context.Background(), grouped)
	if err != nil {
		t.Fatalf("Verify(grouped): %v", err)
	}
	if groups := claims.Groups; len(groups) != 2 || groups[0] != "sales" || groups[1] != "leads" {
		t.Fatalf("groups = %v, want the token's groups claim passed through", groups)
	}

	if _, err := adapter.Verify(context.Background(), "not-a-jwt"); err == nil {
		t.Fatal("expected an error to pass through for a malformed token")
	}
}

func TestGoogleTokenExchangerAdapterDelegates(t *testing.T) {
	var gotForm url.Values
	var gotContentType string
	var gotParseErr error
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		gotParseErr = r.ParseForm()
		gotForm = r.Form
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id_token":"the.id.token"}`))
	}))
	defer srv.Close()

	adapter := oidcExchangerAdapter{ex: oidcCodeExchanger{ClientID: "cid", ClientSecret: "secret", TokenURL: srv.URL, HTTPClient: srv.Client()}}
	idToken, err := adapter.Exchange(context.Background(), "code", "verifier", "https://app.example.com/cb")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if gotParseErr != nil {
		t.Fatalf("server failed to parse the exchange request's form body: %v", gotParseErr)
	}
	if idToken != "the.id.token" {
		t.Fatalf("idToken = %q", idToken)
	}
	if gotContentType != "application/x-www-form-urlencoded" {
		t.Fatalf("Content-Type = %q", gotContentType)
	}
	if gotForm.Get("code") != "code" || gotForm.Get("code_verifier") != "verifier" ||
		gotForm.Get("redirect_uri") != "https://app.example.com/cb" || gotForm.Get("client_id") != "cid" {
		t.Fatalf("form = %v, want code/code_verifier/redirect_uri/client_id passed through", gotForm)
	}
}

func TestLoginStateSignerAdapterRoundTrips(t *testing.T) {
	adapter := loginStateSignerAdapter{s: newLoginStateSigner([]byte("0123456789012345678901234567890123"))}
	want := identity.OIDCLoginState{
		Provider: "google", ClientID: "client-1", Nonce: "nonce-1", CodeVerifier: "verifier-1", ReturnToConsent: true,
	}
	got, err := adapter.Verify(adapter.Sign(want, 10*time.Minute))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got != want {
		t.Fatalf("Verify = %+v, want %+v", got, want)
	}

	if _, err := adapter.Verify("not-a-real-token"); err == nil {
		t.Fatal("expected an error to pass through for a malformed token")
	}
}

// The intersection is the whole rule of the provider policy: an admin narrows
// what the deployment composed and can never widen it, because a key nobody
// holds credentials for cannot be made to work by choosing it.
func TestOfferedProvidersOnlyEverNarrowsWhatTheDeploymentComposed(t *testing.T) {
	google := identity.OIDCProviderConfig{Key: "google", Label: "Google"}
	microsoft := identity.OIDCProviderConfig{Key: "microsoft", Label: "Microsoft"}
	configured := []identity.OIDCProviderConfig{google, microsoft}

	for name, tc := range map[string]struct {
		chosen []string
		want   []string
	}{
		// Never chosen is not the same as chose-none: an installation that
		// upgrades into this setting keeps the login screen it had, rather than
		// silently losing every provider on the deploy that introduced it.
		"never chosen offers everything configured": {chosen: nil, want: []string{"google", "microsoft"}},
		"an empty choice offers nothing":            {chosen: []string{}, want: nil},
		"a choice narrows to itself":                {chosen: []string{"google"}, want: []string{"google"}},
		// The reason this is an intersection rather than a lookup: an operator
		// cannot invent a client id from a settings screen, so a key the
		// deployment holds no credentials for must enable nothing at all.
		"a key the deployment never composed enables nothing": {chosen: []string{"okta"}, want: nil},
		"an unknown key alongside a real one narrows to the real one": {
			chosen: []string{"okta", "microsoft"}, want: []string{"microsoft"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, p := range offeredProviders(configured, tc.chosen) {
				got = append(got, p.Key)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("offered %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("offered %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// The client a flow runs on is resolved when the flow runs. The environment's
// pair comes first, because a boot source locks the stored app. Where the
// deployment composed none, the app an admin saves reaches the login screen
// with no restart. A vault that will not open is reported, never read as "no
// app".
func TestGoogleSignInRunsOnTheEnvironmentsPairBeforeTheStoredApp(t *testing.T) {
	ctx := context.Background()
	env := signInClient{ClientID: "env-cid", ClientSecret: "env-secret"}
	verifier := oidctoken.NewGoogle(oidctoken.GoogleJWKSURL, oidctoken.IdentityResolvedPerRequest)
	stored := func(context.Context) (capture.ConnectorApp, bool, error) {
		return capture.ConnectorApp{ClientID: "stored-cid", ClientSecretRef: "stored-secret"}, true, nil
	}
	none := func(context.Context) (capture.ConnectorApp, bool, error) {
		return capture.ConnectorApp{}, false, nil
	}
	sealed := func(context.Context) (capture.ConnectorApp, bool, error) {
		return capture.ConnectorApp{}, false, errors.New("the vault root key moved")
	}

	p, ok, err := googleSignInSource{stored: stored, verifier: verifier}.provider(ctx)
	if err != nil || !ok {
		t.Fatalf("with a stored app: ok=%v err=%v", ok, err)
	}
	if p.Config.ClientID != "stored-cid" {
		t.Errorf("client id = %q, want the stored app's", p.Config.ClientID)
	}
	// The exchanger redeems on the SAME client the browser was sent out with,
	// or the token endpoint refuses a code minted for another app.
	if ex, isAdapter := p.Exchanger.(oidcExchangerAdapter); !isAdapter || ex.ex.ClientSecret != "stored-secret" {
		t.Errorf("exchanger = %#v, want the stored app's secret", p.Exchanger)
	}

	p, ok, err = googleSignInSource{env: env, stored: stored, verifier: verifier}.provider(ctx)
	if err != nil || !ok || p.Config.ClientID != "env-cid" {
		t.Fatalf("with both: ok=%v err=%v client=%q, want the environment's pair over the stored app", ok, err, p.Config.ClientID)
	}

	p, ok, err = googleSignInSource{env: env, stored: none, verifier: verifier}.provider(ctx)
	if err != nil || !ok || p.Config.ClientID != "env-cid" {
		t.Fatalf("without a stored app: ok=%v err=%v client=%q, want the environment's pair", ok, err, p.Config.ClientID)
	}

	if _, ok, err := (googleSignInSource{stored: none, verifier: verifier}).provider(ctx); ok || err != nil {
		t.Fatalf("with no client from any source: ok=%v err=%v, want withheld without error", ok, err)
	}

	if _, _, err := (googleSignInSource{stored: sealed, verifier: verifier}).provider(ctx); err == nil {
		t.Fatal("a stored secret that will not open read as no app, hiding a moved vault key")
	}
}

// A deployment with the state key and the URLs but no pair mounts the routes
// and offers nothing: the button appears the moment a client exists, and until
// then the start route answers as for an absent provider rather than sending a
// browser out with an empty client id. The settings screen still lists the
// provider, because the app card beside it is where it is made to work.
func TestGoogleSignInMountedWithoutAClientIsNotOffered(t *testing.T) {
	var s Server
	WithGoogleSignIn(GoogleSignInConfig{
		StateKey:     "0123456789012345678901234567890123",
		RedirectBase: "https://app.example.com", PostLoginURL: "/", FailureURL: "/#/login?oidc=failed",
	})(&s, nil)

	if got := oidcProviderKeys(t, &s); len(got) != 0 {
		t.Fatalf("oidc_providers = %v, want none while no client exists", got)
	}
	rec := httptest.NewRecorder()
	s.StartOidcSignIn(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/oidc/google/start", nil), "google", identityapi.StartOidcSignInParams{})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("StartOidcSignIn = %d, want 404 for a mounted provider with no client", rec.Code)
	}
	if len(s.configuredProviders) != 1 || s.configuredProviders[0].Key != "google" {
		t.Fatalf("configuredProviders = %+v, want google listed for the settings screen", s.configuredProviders)
	}
	if got := s.signInScreenKeys(context.Background()); got == nil || len(got) != 0 {
		t.Fatalf("sign_in_screen = %#v, want an empty list: listed for the settings screen, not drawn", got)
	}
}

// The policy read's sign_in_screen is the probe's own answer, so it must track
// every provider registered, in either order, and say [] where none is composed.
func TestTheSignInScreenFollowsEveryRegisteredProvider(t *testing.T) {
	google := GoogleSignInConfig{
		ClientID: "gcid", ClientSecret: "gsecret", StateKey: "0123456789012345678901234567890123",
		RedirectBase: "https://app.example.com", PostLoginURL: "/", FailureURL: "/#/login?oidc=failed",
	}
	for name, opts := range map[string][]Option{
		"google-then-microsoft": {WithGoogleSignIn(google), WithMicrosoftSignIn(completeMicrosoftConfig())},
		"microsoft-then-google": {WithMicrosoftSignIn(completeMicrosoftConfig()), WithGoogleSignIn(google)},
	} {
		t.Run(name, func(t *testing.T) {
			var s Server
			for _, opt := range opts {
				opt(&s, nil)
			}
			got := s.signInScreenKeys(context.Background())
			if len(got) != 2 || !slices.Contains(got, "google") || !slices.Contains(got, "microsoft") {
				t.Fatalf("sign_in_screen = %v, want google and microsoft", got)
			}
		})
	}
	var bare Server
	if got := bare.signInScreenKeys(context.Background()); got == nil || len(got) != 0 {
		t.Fatalf("sign_in_screen with no provider composed = %#v, want an empty list", got)
	}
}
