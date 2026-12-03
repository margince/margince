// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Where a connector's OAuth app credentials live.
//
// One app per provider per installation, supplied by whoever operates it — the
// vendor issues the pair, and every mailbox or calendar a rep connects rides it.
// It was the process environment (MARGINCE_GMAIL_CLIENT_ID / _CLIENT_SECRET,
// MARGINCE_GRAPH_CLIENT_ID / _CLIENT_SECRET), which meant setting up capture
// took shell access to the server and a restart, and there was no way for the
// contact who owns the Google project or the Entra registration to do it
// themselves.
//
// The SECRET is sealed in the key vault and this row records the ref. The client
// ID is stored in the clear, deliberately: it travels in every authorization
// redirect a browser makes, so treating it as a secret would be a fiction that
// costs an operator the ability to see which app their installation is using.
//
// The environment wins. A pair the deployment exports is the app every connect
// uses, and a write of the stored app is refused while it is set. It is never
// copied into the vault. The pair is several boot settings, such as
// MARGINCE_GMAIL_CLIENT_ID and MARGINCE_GMAIL_CLIENT_SECRET. One stored value
// cannot carry those, so this row stays a settings entry and compose holds the
// lock.
//
// The core vendors and every extension unit's app share one set of mechanics.
// What differs is declared in appKinds and unitKind below. That is the storage
// key, the vendor's name, the client id's shape, and whether a directory pins it.

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// AppProvider names a vendor whose OAuth app this installation may hold.
//
// The connector names (`gmail`, `gcal`, `graph`, `graphcal`) are deliberately
// NOT these: one Google app backs both Gmail and Calendar, and one Entra
// registration backs both Outlook mail and Outlook calendar. Keying storage by
// connector would let one installation hold two Google projects and hand a rep
// whichever their first consent happened to reach.
type AppProvider string

// Application providers remain separate from the connectors that use their credentials.
const (
	// AppProviderGoogle is the Google Cloud OAuth client behind Gmail and
	// Google Calendar.
	AppProviderGoogle AppProvider = "google"
	// AppProviderMicrosoft is the Entra app registration behind Outlook mail
	// and Outlook calendar.
	AppProviderMicrosoft AppProvider = "microsoft"
	AppProviderSlack     AppProvider = "slack"
	// AppProviderMeta is the Meta app every customer authorizes through
	// WhatsApp Embedded Signup. Its client id is the Meta app id.
	AppProviderMeta AppProvider = "meta"
)

// GoogleAppKey, MicrosoftAppKey and SlackAppKey identify stored application credentials.
// Reads and writes use the same key to share their lock.
const (
	GoogleAppKey    = "capture.google_app"
	MicrosoftAppKey = "capture.microsoft_app"
	SlackAppKey     = "capture.slack_app"
	MetaAppKey      = "capture.meta_app"
)

// ConnectorApp is one installation's OAuth app for one provider, as stored.
//
// A struct rather than separate entries because the halves are useless apart: a
// client id with no secret cannot refresh a token, and a secret with no id
// cannot be presented. Storing them together means a reader cannot see a
// half-configured app that no code path would accept.
type ConnectorApp struct {
	SigningSecretSet bool   `json:"signing_secret_set,omitempty"`
	SigningSecret    string `json:"-"`
	// ClientID is the vendor's public identifier for the app.
	ClientID string `json:"client_id,omitempty"`
	// ClientSecretRef addresses the sealed secret in the key vault. AS STORED
	// it is a ref and never the secret, and no surface returns it.
	//
	// ConnectorAppStore.Credentials reuses this field for the UNSEALED secret,
	// which is where the caller looks for it — nothing downstream re-reads a ref
	// it was handed, and a second struct differing in one field's MEANING is how
	// a ref reaches a vendor. The rule is one-directional: a value that came out
	// of Credentials is never written back.
	ClientSecretRef string `json:"client_secret_ref,omitempty"`
	// Tenant pins a Microsoft app to ONE Entra directory. Empty means the
	// app authorizes any company, which is what a multi-tenant
	// registration is for. Google apps carry none and validation refuses one:
	// a field that silently does nothing is worse than an absent one, because
	// an operator who fills it in believes they narrowed something.
	Tenant string `json:"tenant,omitempty"`
	// ConfigID is the Embedded Signup configuration a Meta app opens its login
	// dialog with. Only a Meta app has one; validation refuses it elsewhere.
	ConfigID string `json:"config_id,omitempty"`
}

// Configured reports whether both halves are present, which is the only state
// the connector can act on.
func (a ConnectorApp) Configured() bool {
	return a.ClientID != "" && a.ClientSecretRef != ""
}

// appVendor is everything that differs between one vendor's app and another's,
// apart from where it is stored.
//
// The list is the whole difference: everything else — sealing, rotation,
// retiring the superseded blob, the RBAC gate, the field ceilings — is shared.
// Separate from appKind because the settings entries are DEFINED with this
// vendor's validator, so a vendor that named its own entry would be a cycle.
type appVendor struct {
	// name is the company an operator-facing message names, so a refusal says
	// "a Microsoft app needs…" rather than naming an internal key.
	name string
	// console names where the operator copies the fields from, and appears in
	// the refusals below: "check the console" is useless to somebody who has two
	// of them open.
	console string
	// validateClientID refuses a value that is not this vendor's client id. It
	// takes the vendor so a refusal can name the console the operator is
	// copying from — "check the console" is useless to somebody who has two of
	// them open.
	validateClientID func(appVendor, string) error
	// directoryPinned reports whether Tenant means anything for this vendor.
	directoryPinned bool
	// signupConfigured reports whether ConfigID means anything for this vendor.
	signupConfigured bool
	// connectors names the capture connectors this one app authorizes. One
	// Google project backs Gmail, Google Calendar and Google Docs. One Entra
	// registration backs Outlook mail and calendar. So the app is keyed by
	// vendor, not by connector.
	//
	// Held here because a refresh token belongs to the client that issued it:
	// replacing the client id makes every connection under these names
	// unrefreshable, and this is the list of what a replacement would strand.
	connectors []string
}

// appKind is one vendor together with where its app is stored: a core vendor's
// own settings entry, or a unit app's key in UnitAppsSetting.
type appKind struct {
	appVendor
	entry *settings.Entry[ConnectorApp]
	// unitKey is set, and entry nil, for an extension unit's app: its key in
	// UnitAppsSetting.
	unitKey string
}

// settingKey is the key a write to this app locks and an invalid value names.
func (k appKind) settingKey() string {
	if k.entry != nil {
		return k.entry.Key()
	}
	return UnitAppsSetting.Key()
}

func (k appKind) read(ctx context.Context, s *settings.Store) (ConnectorApp, error) {
	if k.entry != nil {
		return settings.Get(ctx, s, k.entry)
	}
	apps, err := settings.Get(ctx, s, UnitAppsSetting)
	return apps[k.unitKey], err
}

func (k appKind) readTx(ctx context.Context, tx pgx.Tx) (ConnectorApp, error) {
	if k.entry != nil {
		return settings.GetTx(ctx, tx, k.entry)
	}
	apps, err := settings.GetTx(ctx, tx, UnitAppsSetting)
	return apps[k.unitKey], err
}

// writeTx stores next, or removes the app when next is empty. The caller holds
// the settings lock on settingKey, so a unit app's read-modify-write of the
// shared map cannot lose another unit's concurrent write.
func (k appKind) writeTx(ctx context.Context, s *settings.Store, tx pgx.Tx, next ConnectorApp) error {
	if k.entry != nil {
		return settings.SetTx(ctx, s, tx, k.entry, next)
	}
	apps, err := settings.GetTx(ctx, tx, UnitAppsSetting)
	if err != nil {
		return err
	}
	apps = maps.Clone(apps)
	if apps == nil {
		apps = map[string]ConnectorApp{}
	}
	if next == (ConnectorApp{}) {
		delete(apps, k.unitKey)
	} else {
		apps[k.unitKey] = next
	}
	return settings.SetTx(ctx, s, tx, UnitAppsSetting, apps)
}

var (
	slackVendor = appVendor{name: "Slack", console: "the Slack app configuration", validateClientID: appVendor.validateOpaqueClientID}
	metaVendor  = appVendor{
		name: "Meta", console: "the Meta App Dashboard", validateClientID: appVendor.validateOpaqueClientID, signupConfigured: true,
	}
	googleVendor = appVendor{
		name:             "Google",
		console:          "the Google Cloud console",
		validateClientID: appVendor.validateGoogleClientID,
		connectors:       []string{providerGmail, providerGcal, providerGdocs},
	}
	microsoftVendor = appVendor{
		name:             "Microsoft",
		console:          "the Entra app registration",
		validateClientID: appVendor.validateEntraClientID,
		directoryPinned:  true,
		connectors:       []string{"graph", "graphcal"},
	}
)

// GoogleAppSetting and MicrosoftAppSetting hold each installation's app.
//
// Gated by capture_settings, the object that already governs what this
// installation captures and from where. A second object would be a distinction
// the role matrix does not make, and every object costs a backfill migration
// that has to reach installations that already exist.
//
// AsInstallationIdentity pairs each with the data reset: `vault_secret` is in
// preservedResetTables, so the sealed secret survives a reset — and an unmarked
// ref row would not, which would leave the ciphertext orphaned and the
// installation's mail integration broken by an operation that was supposed to
// clear tenant DATA. The two halves have to agree.
//
// AsSecretReference keeps the ref out of `audit_log`, which is admin-readable
// over /audit-log and exportable. It redacts the client id along with it, which
// is a real cost — the trail records that the app changed and not to what — and
// the alternative is a capability handle in the one place an installation hands
// out wholesale.
var (
	SlackAppSetting  = settings.Define[ConnectorApp](SlackAppKey, captureSettingsObject, "update", ConnectorApp{}, slackVendor.validate).AsInstallationIdentity().AsSecretReference()
	MetaAppSetting   = settings.Define[ConnectorApp](MetaAppKey, captureSettingsObject, "update", ConnectorApp{}, metaVendor.validate).AsInstallationIdentity().AsSecretReference()
	GoogleAppSetting = settings.Define[ConnectorApp](
		GoogleAppKey, captureSettingsObject, "update", ConnectorApp{},
		googleVendor.validate,
	).AsInstallationIdentity().AsSecretReference()

	MicrosoftAppSetting = settings.Define[ConnectorApp](
		MicrosoftAppKey, captureSettingsObject, "update", ConnectorApp{},
		microsoftVendor.validate,
	).AsInstallationIdentity().AsSecretReference()
)

// UnitAppsKey stores every extension unit's OAuth app, keyed by
// "<unit>/<provider>". One entry for all of them because the units are an
// installation's choice and the settings catalog is fixed at build time. The
// unit is in the key for a later unit that declares the same provider. That
// unit must never receive the client secret of another unit's vendor.
const UnitAppsKey = "capture.unit_apps"

// UnitAppsSetting is the unit apps' entry, under the same object, identity and
// redaction rules as GoogleAppSetting and for the same reasons.
var UnitAppsSetting = settings.Define[map[string]ConnectorApp](
	UnitAppsKey, captureSettingsObject, "update", map[string]ConnectorApp{},
	validateUnitApps,
).AsInstallationIdentity().AsSecretReference()

// unitVendor holds the vendor rules a unit app follows. The name is the unit's
// Title, filled in per app by unitKind.
var unitVendor = appVendor{
	console:          "the vendor's developer console",
	validateClientID: appVendor.validateOpaqueClientID,
}

// UnitApp is a composed unit's declaration of one OAuth app, as the store
// needs it.
type UnitApp struct {
	Unit  string
	Title string
}

// unitKind is the appKind of one unit's app.
func unitKind(p AppProvider, app UnitApp) appKind {
	vendor := unitVendor
	vendor.name = app.Title
	return appKind{appVendor: vendor, unitKey: app.Unit + "/" + string(p)}
}

func validateUnitApps(apps map[string]ConnectorApp) error {
	for key, app := range apps {
		unit, provider, ok := strings.Cut(key, "/")
		if !ok || unit == "" || provider == "" || len(key) > maxAppFieldBytes {
			return fmt.Errorf("capture: a unit app is stored under an unusable key %q; want <unit>/<provider>", key)
		}
		if app == (ConnectorApp{}) {
			return fmt.Errorf("capture: the %s unit app is stored empty; remove it instead", provider)
		}
		if err := unitKind(AppProvider(provider), UnitApp{Unit: unit, Title: provider}).validate(app); err != nil {
			return err
		}
	}
	return nil
}

// validateOpaqueClientID checks the one shape every vendor shares: a client id
// is a single token. A value with whitespace is the app's display name or a
// label copied beside the id.
func (v appVendor) validateOpaqueClientID(clientID string) error {
	if strings.ContainsFunc(clientID, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return fmt.Errorf("capture: %q does not look like a client id — those are one token with no spaces; check you copied the client ID from %s and not the app's name",
			clientID, v.console)
	}
	return nil
}

// appKinds is the provider table. Declared after the entries it points at, and
// read through appKindFor so an unknown provider is refused in one place.
var appKinds = map[AppProvider]appKind{
	AppProviderSlack:     {appVendor: slackVendor, entry: SlackAppSetting},
	AppProviderGoogle:    {appVendor: googleVendor, entry: GoogleAppSetting},
	AppProviderMicrosoft: {appVendor: microsoftVendor, entry: MicrosoftAppSetting},
	AppProviderMeta:      {appVendor: metaVendor, entry: MetaAppSetting},
}

// ErrUnknownAppProvider is a provider nothing in this build serves. Returned
// rather than defaulted: guessing Google for an unrecognized name would store
// somebody's Entra secret under the Google key.
var ErrUnknownAppProvider = fmt.Errorf(
	"no OAuth app is held for that provider: %w", apperrors.ErrNotFound,
)

// AppProviders reads the vendor table's keys, in a stable order.
//
// Read FROM the table rather than restated beside it: a caller keeping its own
// list would go on reporting two after the table grew, and answer confidently
// while measuring less than it means to.
func AppProviders() []AppProvider {
	out := make([]AppProvider, 0, len(appKinds))
	for p := range appKinds {
		out = append(out, p)
	}
	// Sorted because Go randomizes map iteration and a caller may render this:
	// two boots of one binary must not disagree about the order.
	slices.Sort(out)
	return out
}

// CaptureAppProviders are the vendors whose app authorizes a capture connector,
// so storing one makes a mailbox or calendar connectable.
func CaptureAppProviders() []AppProvider {
	return slices.DeleteFunc(AppProviders(), func(p AppProvider) bool { return len(appKinds[p].connectors) == 0 })
}

// AppSettingKeys are the settings keys the apps are stored under, each a row
// whose client_secret_ref names a sealed secret.
func AppSettingKeys() []string {
	keys := make([]string, 0, len(appKinds))
	for _, p := range AppProviders() {
		keys = append(keys, appKinds[p].entry.Key())
	}
	return keys
}

// ParseAppProvider reads a provider name off the wire, or refuses it.
//
// The refusal is ErrUnknownAppProvider, which the error contract maps to 404:
// the caller named a resource this build does not serve, which is a different
// thing from a malformed request. A default would be worse than either — it
// would store somebody's Entra secret under the Google key.
func ParseAppProvider(name string) (AppProvider, error) {
	p := AppProvider(name)
	if _, err := appKindFor(p); err != nil {
		return "", err
	}
	return p, nil
}

// appKindFor resolves a provider, or refuses it.
func appKindFor(p AppProvider) (appKind, error) {
	k, ok := appKinds[p]
	if !ok {
		return appKind{}, fmt.Errorf("%w: %q", ErrUnknownAppProvider, string(p))
	}
	return k, nil
}

// validate is the settings validator for one vendor's entry.
//
// The empty value is the legitimate default — an installation that has not set
// one up reads as empty — so what is refused is a value that claims to be an
// app while being unusable: one half present without the other, which no code
// path accepts and which would make Configured() and the screen disagree.
func (v appVendor) validate(app ConnectorApp) error {
	if app == (ConnectorApp{}) {
		return nil
	}
	if app.ClientID == "" {
		return fmt.Errorf("capture: a %s app needs its client id; the sealed secret alone cannot be presented", v.name)
	}
	// The same ceiling the store applies before sealing. Stated here too, on the
	// fields this validator can see: a settings write that reached the row by
	// another road would otherwise store a value the store would have refused,
	// and every read would hand it back.
	if len(app.ClientID) > maxAppFieldBytes || len(app.Tenant) > maxAppFieldBytes || len(app.ConfigID) > maxAppFieldBytes {
		return fmt.Errorf("capture: a %s client id, tenant and configuration id are each at most %d bytes", v.name, maxAppFieldBytes)
	}
	if app.ConfigID != "" && !v.signupConfigured {
		return fmt.Errorf("capture: a %s app has no Embedded Signup configuration; the configuration id does nothing here", v.name)
	}
	if app.ClientSecretRef == "" {
		return fmt.Errorf("capture: a %s app needs its client secret; the client id alone cannot refresh a token", v.name)
	}
	if app.Tenant != "" {
		if !v.directoryPinned {
			return fmt.Errorf("capture: a %s app is not pinned to a directory; the tenant field does nothing here", v.name)
		}
		if err := validateEntraTenant(app.Tenant); err != nil {
			return err
		}
	}
	return v.validateClientID(v, app.ClientID)
}

// validateGoogleClientID checks the shape Google issues.
//
// Split from the pairing check so the store can apply it BEFORE sealing a
// secret, without having to hand the validator a fake ref to get past the
// pairing rule — a sentinel passed to dodge a rule is a rule the next reader
// cannot trust.
//
// Checked at all because a pasted value that is not a client id is almost always
// the wrong field off the same credentials screen — the project number or an API
// key — and it would otherwise fail much later, as an opaque invalid_client from
// Google on somebody's first connect attempt.
func (v appVendor) validateGoogleClientID(clientID string) error {
	if !strings.HasSuffix(clientID, googleClientIDSuffix) {
		return fmt.Errorf("capture: %q does not look like a Google OAuth client id (they end in %s) — check you copied the Client ID from %s, and not the project number or an API key beside it",
			clientID, googleClientIDSuffix, v.console)
	}
	return nil
}

// validateEntraClientID checks the shape Entra issues: the Application (client)
// ID is a GUID.
//
// The same mistake in Microsoft's shape: the overview blade shows the
// application id, the object id and the directory id side by side, all three
// GUIDs, and only one of them authenticates. A GUID check cannot tell those
// apart — what it does catch is the other neighbour on that screen, the display
// name, which is what an operator copies when they are reading the page rather
// than the field labels.
func (v appVendor) validateEntraClientID(clientID string) error {
	if !guid.MatchString(clientID) {
		return fmt.Errorf("capture: %q does not look like an Entra application (client) id — those are GUIDs, and this is the Application (client) ID field on %s's Overview, not the app's display name",
			clientID, v.console)
	}
	return nil
}

// validateEntraTenant checks the directory id, which is a GUID like the client
// id — with the three authority aliases refused BY NAME.
//
// `common`, `organizations` and `consumers` are legal values at Microsoft's
// endpoint and each widens the app to a population nobody here vetted. An
// operator who wants that leaves the field empty, which says the same thing
// without an alias a reader has to know to interpret.
func validateEntraTenant(tenant string) error {
	switch strings.ToLower(tenant) {
	case "common", "organizations", "consumers":
		return fmt.Errorf("capture: %q is a Microsoft authority alias, not a directory — leave the tenant empty to authorize any company, which is what that alias means", tenant)
	}
	if !guid.MatchString(tenant) {
		return fmt.Errorf("capture: %q does not look like an Entra directory (tenant) id — those are GUIDs, from the Overview blade of the directory the app is registered in", tenant)
	}
	return nil
}

// googleClientIDSuffix is the tail every Google OAuth client id carries.
const googleClientIDSuffix = ".apps.googleusercontent.com"

// guid is the shape Microsoft issues every identifier in. Anchored, because an
// unanchored match would accept a GUID with anything pasted around it — which is
// exactly what a copy that caught a neighbouring label looks like.
var guid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// appSettingKeyForConnector is the OAuth-app setting a capture connector
// authorizes under, or empty for one no app backs.
//
// Exists so the CONNECT path can take the same lock the app write takes. The
// two guard one invariant from opposite sides — a client id may not change out
// from under a live connection, and a connection may not appear under an id
// that is being replaced — and a lock only one of them holds is not a lock.
func appSettingKeyForConnector(name string) string {
	for _, k := range appKinds {
		if slices.Contains(k.connectors, name) {
			return k.settingKey()
		}
	}
	return ""
}
