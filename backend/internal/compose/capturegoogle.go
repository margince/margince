// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The Google half of the capture wiring: the deployment's Gmail OAuth app, the
// two OAuth clients it mints (mail and calendar), and the registries that carry
// them. Split from capture.go, which owns the Sink and the provider-agnostic
// registry — one concept per file, and the Google app is the one piece of that
// wiring an operator supplies rather than the product deciding.

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/gmailsignature"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/gcal"
	"github.com/margince/margince/backend/internal/modules/capture/gdocs"
	"github.com/margince/margince/backend/internal/modules/capture/gmail"
	"github.com/margince/margince/backend/internal/modules/capture/googleconn"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

// GmailConfig is the composed Gmail OAuth app for a deployment (RC-8): one app
// per deployment, supplied by whoever operates it (EP05.8 — per-workspace apps
// are a follow-up). ClientID+ClientSecret enable the background sync (token
// refresh); StateKey+PublicBaseURL additionally enable the connect/callback
// transport (the signed state and the redirect target).
type GmailConfig struct {
	ClientID     string
	ClientSecret string
	StateKey     string
	// PublicBaseURL is the canonical public/front origin (the SPA): the
	// post-consent landing, and the default callback base for a same-origin
	// deployment.
	PublicBaseURL string
	// APIBaseURL is the api's externally-reachable base, used only for the
	// callback redirect_uri. Empty for a same-origin deployment (the callback
	// rides PublicBaseURL); a split dev stack sets it to the api URL.
	APIBaseURL string
	// Transport carries every call to Google: the token exchange, the refresh
	// and the APIs. Nil is net/http's default; a test answers Google through it.
	Transport http.RoundTripper
}

// httpClient is the client every Google call rides, or nil for each client's
// own bounded default when no transport was composed.
func (c GmailConfig) httpClient() *http.Client {
	if c.Transport == nil {
		return nil
	}
	return googleconn.BoundedClientOver(c.Transport)
}

// canSync reports whether the connector can be registered + polled (token
// refresh needs the client id/secret).
func (c GmailConfig) canSync() bool { return c.ClientID != "" && c.ClientSecret != "" }

// minStateKeyLen is the floor for the OAuth state-signing HMAC key; a shorter
// key would make the signed state cheaply forgeable.
const minStateKeyLen = 32

// canConnect reports whether the human-facing connect/callback transport can
// run: it needs the sync creds plus the deployment prerequisites below.
func (c GmailConfig) canConnect() bool {
	return c.canSync() && c.canSignState()
}

// canSignState reports the prerequisites that are the DEPLOYMENT's rather than
// the Google app's: a callback URL, and a state key of at least minStateKeyLen
// bytes (a weak key is refused, not silently accepted).
//
// Split out because the app's credentials may now arrive at RUNTIME, from the
// stored setting, while these two cannot — nothing sets a signing key through
// the UI. So the transport mounts on these alone and asks for the app when a
// request needs one. Gating the mount on the credentials as well is what would
// leave a stored-app installation with an unbuilt signer: `oauthApp` would
// answer with the app, the 501 gate would pass, and the flow would HMAC its
// state with an empty key — silently bypassing the floor this very function
// exists to enforce.
func (c GmailConfig) canSignState() bool {
	return len(c.StateKey) >= minStateKeyLen && c.PublicBaseURL != ""
}

// Enabled reports whether this DEPLOYMENT composed a complete connect/callback
// transport of its own, exported so a caller (cmd) can log accurately rather
// than guessing from the client id alone.
//
// No longer the condition WithGmailCapture gates on: the option mounts on
// canSignState alone, because the app may arrive at runtime from the stored
// setting. So a false answer here means "the environment did not supply one",
// never "the surface is unavailable" — a boot line must say the first.
func (c GmailConfig) Enabled() bool { return c.canConnect() }

// TransportMountable reports the DEPLOYMENT's half of what WithGmailCapture gates
// the transport on. Exported because cmd mounts the backfill ops beside it and
// prints the boot line: both used to key on Enabled, which meant an installation
// whose app arrived at runtime got no backfill and a boot line saying its
// surface stayed 501 — on a deployment where the surface was serving.
//
// The other half is the vault, which this value cannot see: a config knows
// nothing about what compose was handed. A caller that mounts or logs on this
// alone must ask about the vault too, or it claims a transport that was never
// built.
func (c GmailConfig) TransportMountable() bool { return c.canSignState() }

//nolint:ireturn // returns the gmail.OAuth seam by design (a fakeable interface)
func newGmailOAuth(c GmailConfig, tokens *oauthflow.TokenCache) gmail.OAuth {
	return gmail.NewOAuth(gmail.OAuthConfig{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		Scopes:       gmailScopes,
		HTTPClient:   c.httpClient(),
		Tokens:       tokens,
	})
}

// newGcalOAuth builds the calendar connector's OAuth client on Gmail's app, as its own
// grant. No mail scope accretes into it, and its errors never read as "gmail:".
//
//nolint:ireturn // returns the gcal.OAuth seam by design (a fakeable interface)
func newGcalOAuth(c GmailConfig) gcal.OAuth {
	return gcal.NewOAuth(gcal.OAuthConfig{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		HTTPClient:   c.httpClient(),
	})
}

// newGdocsOAuth builds the Google Docs connector's OAuth client on Gmail's app,
// as its own grant.
//
//nolint:ireturn // returns the gdocs.OAuth seam by design (a fakeable interface)
func newGdocsOAuth(c GmailConfig) gdocs.OAuth {
	return gdocs.NewOAuth(gdocs.OAuthConfig{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		HTTPClient:   c.httpClient(),
	})
}

// newCaptureRegistryWithGoogle registers the Google connectors where the app
// can be resolved from EITHER source: the stored setting this installation
// wrote, or the pair the deployment composed.
//
// The registration used to require the environment's pair, which made the
// stored app unusable rather than merely unread: the transport asks the
// registry whether a connector exists before it will run the consent flow, so
// an installation that set its app through Settings was sent to the declared
// 501 and had no way to connect Gmail at all. A resolver is enough to register
// on, because the connector resolves the app when it uses it.
func newCaptureRegistryWithGoogle(
	pool *pgxpool.Pool,
	vault keyvault.Vault,
	resolve appResolver,
	c GmailConfig,
	cfg CaptureConfig,
) *capture.Registry {
	reg := NewCaptureRegistry(pool, vault, cfg)
	if appReachable(resolve, c.canSync()) {
		google := c.httpClient()
		reg.Register(gmail.New(newGmailAuthorizer(resolve, c), gmail.NewAPIWithQuota(google, "", cfg.GmailMailboxQuota, cfg.GmailProjectQuota)).
			WithBackfillTuning(cfg.historyTuning()).
			WithBounceSink(newBounceSink(pool, cfg.Blob)).WithSharedMailboxes(gmail.SharedAuthConfig{HTTPClient: google}))
		reg.Register(gcal.New(newGcalAuthorizer(resolve, c), gcal.NewAPI(google, "")))
		reg.Register(gdocs.New(newGdocsAuthorizer(resolve, c), gdocs.NewOwner(google, "")).WithDocs(gdocs.NewDocsAPI(google, "")))
	}
	return reg
}

// appReachable reports whether anything in this composition could supply a
// vendor's app. A connector registered on neither looks configured and fails
// every call, a worse answer than the declared 501.
func appReachable(resolve appResolver, env bool) bool {
	return resolve != nil || env
}

// CaptureSyncRegistry is the worker's sweep registry: always non-nil —
// the standing IMAP connector needs no deployment config — with the Google and
// Microsoft connectors added when their OAuth apps are configured. Each vendor
// contributes BOTH its mail and its calendar connector, because one app serves
// both and a calendar that connects but never syncs reads as an empty calendar
// rather than as a broken one. A provider nobody registered simply never
// appears in the dispatcher's provider list.
func CaptureSyncRegistry(pool *pgxpool.Pool, vault keyvault.Vault, c GmailConfig, g GraphConfig, cfg CaptureConfig, log *slog.Logger) *capture.Registry {
	// The worker resolves the STORED app exactly as the api does. Without this
	// a mailbox connected against a stored app would connect and then never
	// sync: the poll would find no Google connector registered and skip it
	// silently, which reads as an empty inbox rather than as a broken one.
	google, microsoft := newConnectorAppResolvers(pool, vault, log)
	reg := newCaptureRegistryWithGoogle(pool, vault, google, c, cfg)
	registerMicrosoftConnectors(reg, microsoft, g, pool, cfg.Blob, cfg.historyTuning())
	return reg
}

// WithGmailCapture wires the Gmail OAuth connect/callback/disconnect/list
// transport (api role). It requires the vault (so WithKeyvault must precede it
// in the option list) and a fully-configured app; absent any of those the
// connector surface keeps its declared-but-unimplemented 501 by omission.
//
// It ALSO re-installs the outbound send pre-flight (WithSendAuthority) over the
// richer registry it builds here, upgrading the MAILBOX half of that check: a
// user whose mailbox holds no send scope is refused at request time rather than
// at transmission, where only an operator sees it. The CHANNEL half — a reply on
// a channel this workspace bound no bot for — does not depend on this option;
// WithKeyvault installs it unconditionally (comment below).
// googleBackedConnectors are the connect flows one Google OAuth app serves, in
// the order an operator registers them. Each is a SEPARATE route under its own
// provider key, so registering one does not cover the other.
var googleBackedConnectors = []struct {
	purpose  identityapi.ConnectorAppRedirectUriPurpose
	provider string
}{
	{identityapi.ConnectorAppRedirectUriPurposeMailboxConnect, providerGmail},
	{identityapi.ConnectorAppRedirectUriPurposeCalendarConnect, providerGcal},
	{identityapi.ConnectorAppRedirectUriPurposeDocumentsConnect, providerGdocs},
}

// WithGmailCapture mounts the Gmail and Google Calendar connect flow on the
// server: the OAuth clients, the signed state, and the registry the background
// sync shares with them.
//
// It records whether the deployment's Google app is configured at all before it
// gates anything, because the send pre-flight and the setup surface both answer
// from that one fact rather than each deciding for themselves.
func WithGmailCapture(c GmailConfig, cfg CaptureConfig) Option {
	return func(s *Server, pool *pgxpool.Pool) {
		s.gmailAppConfigured = c.canSync() // the send pre-flight's fact, recorded before the gate below
		// The setup surface reads the same fact. Stamped HERE and only here:
		// WithGmailCapture requires the vault and so always runs after
		// WithKeyvault, which means a copy taken there would always read false.
		// OR, never assignment: the Microsoft option writes the same flag, and
		// either vendor's environment app finishes the step. A plain assignment
		// here would reset a Microsoft-only installation to unconfigured on
		// whichever option order ran this one second.
		s.envConnectorApp = s.envConnectorApp || s.gmailAppConfigured
		// The Google-app screen reads the same two-source resolution the connector
		// performs, so it needs the environment's client id and not merely the
		// fact that there is one: an operator checking their console against what
		// this installation actually uses needs the value, and it is not a secret
		// — it rides in every authorization redirect.
		if s.gmailAppConfigured {
			// Google has no directories, so there is no tenant to report.
			s.composeEnvApp(capture.AppProviderGoogle, c.ClientID, "")
		}
		// Published BEFORE the vault gate below, and for the same reason the
		// sign-in URI is published before its own completeness gate: an operator
		// registers both URLs while CREATING the OAuth client, which is before
		// either flow can possibly work. The URL is a property of this
		// deployment's origins rather than of anything the operator has yet
		// configured, and it is not derivable from the sign-in one — that rides a
		// different base on a split deployment.
		// Every connector, under the keys its own routes are served on. Gmail,
		// Calendar and Docs are separate flows sharing one Google app.
		// An operator who registers only one gets redirect_uri_mismatch on the
		// others. The key is `gmail`/`gcal`/`gdocs`, never the sign-in `google`. A SLICE, not a map: this list is a contract array
		// an operator reads top to bottom, and Go randomizes map iteration.
		for _, connector := range googleBackedConnectors {
			if uri := connectorCallbackURL(c.APIBaseURL, c.PublicBaseURL, connector.provider); uri != "" {
				s.addRedirectURI(capture.AppProviderGoogle, connector.purpose, uri)
			}
		}
		// A unit app's callback rides the same two bases, and this option is the
		// one every api composes whatever vendor it serves.
		s.unitCallbackAPIBase, s.unitCallbackPublicBase = c.APIBaseURL, c.PublicBaseURL
		// Without a vault the connect flow can't seal the refresh token, so
		// mounting the endpoints would only fail at the callback — leave the
		// surface its declared 501 instead. (WithKeyvault must precede this.)
		//
		// The APP's credentials are deliberately not part of this condition any
		// more: they may arrive at runtime from the stored setting, and an
		// installation that has one must not be left with an unbuilt signer. What
		// stays required is what only a deployment can supply — the state key and
		// the callback base — so a mounted transport always has a signing key
		// that clears minStateKeyLen.
		if !c.canSignState() || s.vault == nil {
			return
		}
		// The env-composed clients exist only where the ENVIRONMENT actually
		// carries the app. Built unconditionally they are a pair of usable-looking
		// clients holding an empty client id, and gmailApp's fallback would reach
		// for them the moment the stored app is not servable — sending a contact to
		// Google's consent screen with `client_id=`, which fails there rather than
		// here and gives them nothing to act on. Nil is what makes the declared
		// 501 the answer instead.
		var (
			gmailOAuth gmail.OAuth
			gcalOAuth  gcal.OAuth
			gdocsOAuth gdocs.OAuth
		)
		if c.canSync() {
			gmailOAuth, gcalOAuth, gdocsOAuth = newGmailOAuth(c, nil), newGcalOAuth(c), newGdocsOAuth(c)
		}
		cfg.queues = s.queues
		registry := newCaptureRegistryWithGoogle(pool, s.vault, s.googleAppResolver, c, cfg)
		s.ImportHandlers = gmailsignature.ImportHandlers{Source: registry}
		s.connectorHandlers = connectorHandlers{
			registry:      registry,
			authority:     IdentityService(pool),
			oauth:         gmailOAuth,
			gmailAPI:      gmail.NewAPIWithQuota(c.httpClient(), "", cfg.GmailMailboxQuota, cfg.GmailProjectQuota),
			gcalOAuth:     gcalOAuth,
			gcalAPI:       gcal.NewAPI(c.httpClient(), ""),
			gdocsOAuth:    gdocsOAuth,
			gdocsOwner:    gdocs.NewOwner(c.httpClient(), ""),
			googleHTTP:    c.httpClient(),
			signer:        newStateSigner([]byte(c.StateKey)).forInstallation(pool),
			publicBaseURL: c.PublicBaseURL,
			apiBaseURL:    c.APIBaseURL,
			publicOrigin:  s.originStatus,
			// Named here because this literal REPLACES the struct: omitting it is
			// how the stored app became unreachable while every test still passed.
			googleCredentials: s.googleAppResolver,
			// Named for the same reason its twin is: this literal REPLACES the
			// struct, so an omitted resolver is one the next reader cannot see
			// missing.
			microsoftCredentials: s.microsoftAppResolver,
			// Re-derived because this literal replaces the struct: a backfill wired
			// before this option would otherwise leave the connect import unstarted.
			importer: s.importOnConnect(),
		}
		// The send pre-flight reads the registry the connect flow just wrote to
		// — the same one, not a second construction: a mailbox the user connects
		// here must be the mailbox the check asks about. WithKeyvault already
		// wired this same call over the plain registry before this option ran;
		// re-wiring it here is NOT redundant, because this registry is a
		// different, richer object (newCaptureRegistryWithGoogle) — without this
		// line the mailbox half would keep answering off a registry with no
		// Gmail connector. The channel half answers identically off either
		// object: ChannelSendCapable is a pool query, not a connector lookup.
		installSendPreflight(s, pool)
	}
}
