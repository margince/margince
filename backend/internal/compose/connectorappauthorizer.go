// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Resolving the installation's OAuth app at the moment it is used, for both
// vendors.
//
// A connector used to hold a client built at boot from the process environment,
// which is why an app set through Settings could not be connected: the registry
// registered a vendor's connectors only where the environment carried the pair,
// so a stored app reached a transport with no connector behind it and the
// surface answered its declared 501. Resolving per call is what lets the same
// connector serve either source, and lets a changed app take effect without a
// restart.
//
// Only the token half lives here. Building a consent URL cannot report an error
// — AuthCodeURL takes no context — so it stays with the transport, which
// resolves the app itself and builds a concrete client from it.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/gcal"
	"github.com/margince/margince/backend/internal/modules/capture/gdocs"
	"github.com/margince/margince/backend/internal/modules/capture/gmail"
	"github.com/margince/margince/backend/internal/modules/capture/googleconn"
	"github.com/margince/margince/backend/internal/modules/capture/graph"
	"github.com/margince/margince/backend/internal/modules/capture/graphcal"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// appResolver reports the installation's STORED app for one vendor: the app,
// and whether there was one to find. Named because several constructions and
// two Server fields have to spell the same shape, and an unnamed one drifts.
type appResolver func(ctx context.Context) (capture.ConnectorApp, bool, error)

// errNoGoogleApp and errNoMicrosoftApp are what a connector reports when neither
// source can supply the installation's app. Each wraps the shared auth-rejected
// sentinel so the registry parks the connection instead of retrying a call that
// cannot start: no amount of backoff produces an app nobody has configured.
var (
	errNoGoogleApp = fmt.Errorf(
		"capture: this installation has no Google OAuth app configured; "+
			"set the client id and secret under Settings, Capture: %w",
		connector.ErrAuthRejected,
	)
	errNoMicrosoftApp = fmt.Errorf(
		"capture: this installation has no Microsoft OAuth app configured; "+
			"set the Entra client id and secret under Settings, Capture: %w",
		connector.ErrAuthRejected,
	)
)

// resolveApp picks the client one call will use: the deployment's app where it
// composed one, the installation's stored app otherwise.
//
// A boot source locks the stored app, so the stored app may not read first.
// A stored app left from before is ignored, not deleted. A stored app that
// cannot be read is an error, not an absence: its vault root key moved.
//
// Generic over the vendor's client type, so both vendors share this one rule.
func resolveApp[T comparable](
	ctx context.Context, resolve appResolver, env T, build func(capture.ConnectorApp) T, absent error,
) (T, error) {
	var zero T
	if env != zero {
		return env, nil
	}
	if resolve != nil {
		app, stored, err := resolve(ctx)
		if err != nil {
			return zero, err
		}
		if stored {
			return build(app), nil
		}
	}
	return zero, absent
}

// googleAppAuthorizer performs the token half of the Google handshake against
// the app the installation is using AT THE MOMENT OF THE CALL.
type googleAppAuthorizer struct {
	// resolve reports the stored app, read only where the environment composed
	// none.
	resolve appResolver
	// env is the app the deployment composed, or nil where it composed none.
	env googleconn.Authorizer
	// build turns a resolved app into a client for one provider — the one thing
	// that differs between mail and calendar, which own separate OAuth types and
	// request separate scopes.
	build func(capture.ConnectorApp) googleconn.Authorizer
}

//nolint:ireturn // returns the Authorizer seam by design — the caller holds an interface so tests substitute a stub
func (a googleAppAuthorizer) client(ctx context.Context) (googleconn.Authorizer, error) {
	return resolveApp(ctx, a.resolve, a.env, a.build, errNoGoogleApp)
}

func (a googleAppAuthorizer) Exchange(ctx context.Context, code, redirectURI string) (oauthflow.TokenGrant, error) {
	c, err := a.client(ctx)
	if err != nil {
		return oauthflow.TokenGrant{}, err
	}
	return c.Exchange(ctx, code, redirectURI)
}

func (a googleAppAuthorizer) AccessToken(ctx context.Context, refreshToken string) (string, error) {
	c, err := a.client(ctx)
	if err != nil {
		return "", err
	}
	return c.AccessToken(ctx, refreshToken)
}

// graphAppAuthorizer is the Microsoft twin. It carries a third method the Google
// pair does not — Refresh — because Microsoft rotates the refresh token on every
// redemption and asks for the grant's own scopes, and that call has to reach the
// same resolved app as the other two.
type graphAppAuthorizer struct {
	resolve appResolver
	env     graph.Authorizer
	build   func(capture.ConnectorApp) graph.Authorizer
}

//nolint:ireturn // returns the Authorizer seam by design — the caller holds an interface so tests substitute a stub
func (a graphAppAuthorizer) client(ctx context.Context) (graph.Authorizer, error) {
	return resolveApp(ctx, a.resolve, a.env, a.build, errNoMicrosoftApp)
}

func (a graphAppAuthorizer) Exchange(ctx context.Context, code, redirectURI string) (oauthflow.TokenGrant, error) {
	c, err := a.client(ctx)
	if err != nil {
		return oauthflow.TokenGrant{}, err
	}
	return c.Exchange(ctx, code, redirectURI)
}

func (a graphAppAuthorizer) AccessToken(ctx context.Context, refreshToken string) (string, error) {
	c, err := a.client(ctx)
	if err != nil {
		return "", err
	}
	return c.AccessToken(ctx, refreshToken)
}

func (a graphAppAuthorizer) Refresh(
	ctx context.Context, refreshToken string, granted []string,
) (oauthflow.TokenRefresh, error) {
	c, err := a.client(ctx)
	if err != nil {
		return oauthflow.TokenRefresh{}, err
	}
	return c.Refresh(ctx, refreshToken, granted)
}

// newGmailAuthorizer builds the mail connector's per-call authorizer: the
// environment's app where there is one, the stored app otherwise.
//
// Its clients share one token cache, so a mailbox reuses its access token for
// the token's lifetime. A stored app builds a new client per call.
func newGmailAuthorizer(resolve appResolver, c GmailConfig) googleAppAuthorizer {
	tokens := oauthflow.NewTokenCache(time.Now, memberMailboxTokenLimit)
	var env googleconn.Authorizer
	if c.canSync() {
		env = newGmailOAuth(c, tokens)
	}
	return googleAppAuthorizer{
		resolve: resolve,
		env:     env,
		build: func(app capture.ConnectorApp) googleconn.Authorizer {
			return gmail.NewOAuth(gmail.OAuthConfig{
				ClientID: app.ClientID, ClientSecret: app.ClientSecretRef, Scopes: gmailScopes, HTTPClient: c.httpClient(), Tokens: tokens,
			})
		},
	}
}

// memberMailboxTokenLimit bounds a process's cache of member mailbox tokens.
// A token is a few kilobytes, and an evicted one costs a single extra redemption.
const memberMailboxTokenLimit = 4096

// newGcalAuthorizer is the calendar half of Gmail's app, on its own client so no mail scope accretes into its grant.
func newGcalAuthorizer(resolve appResolver, c GmailConfig) googleAppAuthorizer {
	var env googleconn.Authorizer
	if c.canSync() {
		env = newGcalOAuth(c)
	}
	return googleAppAuthorizer{
		resolve: resolve,
		env:     env,
		build: func(app capture.ConnectorApp) googleconn.Authorizer {
			return gcal.NewOAuth(gcal.OAuthConfig{ClientID: app.ClientID, ClientSecret: app.ClientSecretRef, HTTPClient: c.httpClient()})
		},
	}
}

// newGdocsAuthorizer is the Google Docs half of the same Google app.
func newGdocsAuthorizer(resolve appResolver, c GmailConfig) googleAppAuthorizer {
	var env googleconn.Authorizer
	if c.canSync() {
		env = newGdocsOAuth(c)
	}
	return googleAppAuthorizer{
		resolve: resolve,
		env:     env,
		build: func(app capture.ConnectorApp) googleconn.Authorizer {
			return gdocs.NewOAuth(gdocs.OAuthConfig{ClientID: app.ClientID, ClientSecret: app.ClientSecretRef, HTTPClient: c.httpClient()})
		},
	}
}

// newGraphAuthorizer is the Outlook MAIL half of the installation's Entra app.
//
// The stored app carries its own tenant, which the environment's does not
// inherit: an operator who pinned their registration to one directory pinned the
// app, and reading the deployment's --graph-tenant over it would authorize a
// directory they deliberately excluded.
func newGraphAuthorizer(resolve appResolver, g GraphConfig) graphAppAuthorizer {
	tokens := oauthflow.NewTokenCache(time.Now, memberMailboxTokenLimit)
	var env graph.Authorizer
	if g.canSync() {
		env = newGraphOAuth(g, tokens)
	}
	return graphAppAuthorizer{
		resolve: resolve,
		env:     env,
		build: func(app capture.ConnectorApp) graph.Authorizer {
			return graph.NewOAuth(graph.OAuthConfig{
				ClientID: app.ClientID, ClientSecret: app.ClientSecretRef,
				Tenant: app.Tenant, Scopes: graphScopes, Tokens: tokens,
			})
		},
	}
}

// newGraphCalAuthorizer is the Outlook CALENDAR half of the same registration —
// its own consent asking the calendar permission alone, for the same reason the
// Google pair splits.
func newGraphCalAuthorizer(resolve appResolver, g GraphConfig) graphAppAuthorizer {
	var env graph.Authorizer
	if g.canSync() {
		env = newGraphCalOAuth(g)
	}
	return graphAppAuthorizer{
		resolve: resolve,
		env:     env,
		build: func(app capture.ConnectorApp) graph.Authorizer {
			return graphcal.NewOAuth(graphcal.OAuthConfig{
				ClientID: app.ClientID, ClientSecret: app.ClientSecretRef, Tenant: app.Tenant,
			})
		},
	}
}

// newConnectorAppResolvers reads the installation's stored apps, one resolver
// per vendor.
//
// One constructor for both process roles. The api resolves an app to run a
// contact's consent flow and the worker to refresh a token on the sync poll, and
// those two asking the same question in two hand-written spellings is how they
// would come to disagree about which project this installation is.
func newConnectorAppResolvers(
	pool *pgxpool.Pool, vault keyvault.Vault, log *slog.Logger,
) (google, microsoft appResolver) {
	if pool == nil || vault == nil {
		return nil, nil
	}
	store := capture.NewConnectorAppStore(NewSettingsStore(pool), vault, log)
	return appCredentialsFrom(store, capture.AppProviderGoogle),
		appCredentialsFrom(store, capture.AppProviderMicrosoft)
}

// appCredentialsFrom adapts the store to the resolver shape. Split from the
// constructor so a test can drive the workspace rule against a store it built
// itself.
//
// On a system principal: the caller is usually a rep connecting their own
// mailbox, who holds no capture grant, and on the worker there is no human
// caller at all. The installation's own configuration is not the rep's to be
// entitled to — it is what the server uses to do what they ARE entitled to.
// Same reasoning the model binding is resolved under, and it keeps the object
// gate rather than declaring the entry ungated.
func appCredentialsFrom(store *capture.ConnectorAppStore, p capture.AppProvider) appResolver {
	return func(ctx context.Context) (capture.ConnectorApp, bool, error) {
		app, ok, err := store.Credentials(bootCtx(ctx, connectorAppReadActor), p)
		if errors.Is(err, database.ErrNoWorkspace) || errors.Is(err, database.ErrNotBootstrapped) {
			// With no live company there is no stored app, and answering
			// "no app" keeps that from reading as a failure of the store.
			return capture.ConnectorApp{}, false, nil
		}
		return app, ok, err
	}
}
