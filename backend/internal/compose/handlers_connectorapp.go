// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The installation's connector OAuth apps: read whether one is held, store or
// rotate it, remove it. Thin transport — capture's store owns the RBAC gate, the
// validation, the sealing and the audit-only write.
//
// One handler set for every vendor. Which vendor a request is about is the path,
// and what differs between them — the environment's client id, the callback URLs
// to register — is looked up per provider rather than branched on here.

import (
	"context"
	"errors"
	"net/http"

	"github.com/margince/margince/backend/internal/compose/programsettings"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// connectorAppReadActor names the boot-style system read in the audit trail when
// the connect transport resolves the installation's app. A system actor because
// no human asked for the credential — a human asked to connect a mailbox, and
// this is the configuration that makes that possible.
const connectorAppReadActor = "connector-app-read"

// connectorAppComposition is what this process composed for one vendor, half
// of what a read reports. The environment's app wins and locks the stored one.
// A read of the database alone would describe an app no connect uses.
type connectorAppComposition struct {
	// envClientID is the app the DEPLOYMENT composed, empty when it composed
	// none.
	//
	// The same reading GET /installation/setup already takes. A write lands in
	// one place, and is refused while this is set.
	envClientID string
	// redirectURIs are the callback URLs an operator must register on the
	// vendor's OAuth client, derived from the functions that BUILD them rather
	// than restated here — a second spelling of a URL whose whole job is to be
	// byte-identical to what the vendor receives is the drift this avoids.
	redirectURIs []identityapi.ConnectorAppRedirectUri
	// envTenant is the directory the DEPLOYMENT pinned its app to, empty for one
	// that authorizes any company and for a vendor with no directories.
	//
	// Carried beside the client id rather than left out: the connector
	// authorizes against it, so a read that dropped it would show an operator an
	// app pinned to nothing while their mailboxes consent inside one directory.
	envTenant string
}

type connectorAppHandlers struct {
	// store is nil on a role that composed no vault: the surface then answers
	// 503, because an installation with nowhere to seal a secret is missing
	// something its operator can supply — see vaultMissing.
	store *capture.ConnectorAppStore
	// composed carries each vendor's env-composed half. A vendor absent from
	// the map composed nothing, which is not the same as being unknown.
	composed map[capture.AppProvider]connectorAppComposition
	// unitCallbackAPIBase and unitCallbackPublicBase build a unit app's
	// callback URL from the bases the consent flow itself builds it from.
	unitCallbackAPIBase, unitCallbackPublicBase string
	// extensions is the composition whose units may declare an OAuth app.
	extensions *Extensions
}

// composeEnvApp records the app THIS process was composed with for one vendor.
// Called by each vendor's capture option, so the read reports the same
// two-source resolution the connect transport performs.
//
// A vendor with no directories passes an empty tenant, which is what it means.
func (h *connectorAppHandlers) composeEnvApp(p capture.AppProvider, clientID, tenant string) {
	c := h.entry(p)
	c.envClientID, c.envTenant = clientID, tenant
	h.composed[p] = c
}

// addRedirectURI publishes one callback URL an operator must register on a
// vendor's OAuth client. Appended in the order the options run, which is the
// order an operator registers them; a map would randomize the rows between boots
// of the same binary.
func (h *connectorAppHandlers) addRedirectURI(
	p capture.AppProvider, purpose identityapi.ConnectorAppRedirectUriPurpose, url string,
) {
	c := h.entry(p)
	c.redirectURIs = append(c.redirectURIs, identityapi.ConnectorAppRedirectUri{Purpose: purpose, Url: url})
	h.composed[p] = c
}

// entry reads one vendor's composed half, creating the map on first write. The
// zero Server composes nothing, and a nil map reads fine — only a write needs
// one.
func (h *connectorAppHandlers) entry(p capture.AppProvider) connectorAppComposition {
	if h.composed == nil {
		h.composed = map[capture.AppProvider]connectorAppComposition{}
	}
	return h.composed[p]
}

func (h connectorAppHandlers) GetOauthApp(w http.ResponseWriter, r *http.Request, provider string) {
	p, ok := h.ready(w, r, provider, principal.ActionRead)
	if !ok {
		return
	}
	view, err := h.view(r.Context(), p)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, view)
}

// ListOauthApps implements (GET /installation/oauth-apps): the core vendors,
// then every composed unit's app by provider.
func (h connectorAppHandlers) ListOauthApps(w http.ResponseWriter, r *http.Request) {
	if !h.admit(w, r, principal.ActionRead) {
		return
	}
	providers := capture.AppProviders()
	for _, app := range h.extensions.oauthApps() {
		providers = append(providers, capture.AppProvider(app.Provider))
	}
	list := identityapi.ConnectorAppList{Data: make([]identityapi.ConnectorApp, 0, len(providers))}
	for _, p := range providers {
		view, err := h.view(r.Context(), p)
		if err != nil {
			httperr.Write(w, r, err)
			return
		}
		list.Data = append(list.Data, view)
	}
	httperr.WriteJSON(w, http.StatusOK, list)
}

// view reads one vendor's app and renders it, with a unit app's title, unit
// and callback URL in place of the core vendors' environment half.
func (h connectorAppHandlers) view(ctx context.Context, p capture.AppProvider) (identityapi.ConnectorApp, error) {
	status, err := h.store.Read(ctx, p)
	if err != nil {
		return identityapi.ConnectorApp{}, err
	}
	unit, app, isUnitApp := h.extensions.oauthApp(string(p))
	composed := h.composed[p]
	if isUnitApp {
		composed = connectorAppComposition{}
		if uri := extOAuthCallbackURL(h.unitCallbackAPIBase, h.unitCallbackPublicBase, app.Provider); uri != "" {
			composed.redirectURIs = []identityapi.ConnectorAppRedirectUri{
				{Purpose: identityapi.ConnectorAppRedirectUriPurposeExtensionConnect, Url: uri},
			}
		}
	}
	view := connectorAppView(p, status, composed)
	if isUnitApp {
		view.Title, view.Unit = &app.Title, optionalString(string(unit.Name))
	}
	locks := []commonapi.SettingLock{}
	// Built here, not by Locks: a connector app is no registered setting.
	if lock, ok := h.envLock(ctx, p); ok {
		locks = append(locks, commonapi.SettingLock{Key: lock.Key, Origin: settingOrigin(lock.Origin)})
	}
	view.Locks = &locks
	return view, nil
}

// SetOauthApp implements (PUT /installation/oauth-apps/{provider}).
//
// 204 and no body, deliberately: the only thing a caller could want back is the
// secret they just sent, and echoing it would put it in a response body that
// proxies log and browsers cache.
func (h connectorAppHandlers) SetOauthApp(w http.ResponseWriter, r *http.Request, provider string) {
	p, ok := h.ready(w, r, provider, principal.ActionUpdate)
	if !ok {
		return
	}
	var body identityapi.ConnectorAppInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	if err := h.locked(r.Context(), p); err != nil {
		httperr.Write(w, r, err)
		return
	}
	err := h.store.Store(r.Context(), p, capture.AppInput{
		ClientID: body.ClientId, ClientSecret: sent(body.ClientSecret), Tenant: sent(body.Tenant),
		SigningSecret: sent(body.SigningSecret), ConfigID: sent(body.ConfigId),
	})
	if err != nil {
		if errors.Is(err, capture.ErrNoVault) {
			httperr.ServiceUnavailable(w, r, err.Error())
			return
		}
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h connectorAppHandlers) DeleteOauthApp(w http.ResponseWriter, r *http.Request, provider string) {
	p, ok := h.ready(w, r, provider, principal.ActionUpdate)
	if !ok {
		return
	}
	if err := h.locked(r.Context(), p); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := h.store.Remove(r.Context(), p); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ready answers every precondition the three verbs share, in the order that
// keeps each status code from becoming an oracle: the GRANT first, then whether
// this build knows the vendor, then whether anything can seal a secret.
//
// Without the grant first the wiring answers before any authorization does: a
// seat with no capture grant would get 503 where no vault exists and 403 where
// one does, so anybody with a session could read off whether a vault root key is
// configured. The same reasoning puts the unknown-vendor 404 behind it.
func (h connectorAppHandlers) ready(
	w http.ResponseWriter, r *http.Request, provider string, action principal.Action,
) (capture.AppProvider, bool) {
	if !h.authorize(w, r, action) {
		return "", false
	}
	p, err := h.knownAppProvider(provider)
	if err != nil {
		httperr.Write(w, r, err)
		return "", false
	}
	if !h.vaulted(w, r) {
		return "", false
	}
	return p, true
}

// admit is ready for the list, which names no vendor.
func (h connectorAppHandlers) admit(w http.ResponseWriter, r *http.Request, action principal.Action) bool {
	return h.authorize(w, r, action) && h.vaulted(w, r)
}

// knownAppProvider reads a core vendor or a composed unit's app off the wire.
func (h connectorAppHandlers) knownAppProvider(provider string) (capture.AppProvider, error) {
	if _, _, ok := h.extensions.oauthApp(provider); ok {
		return capture.AppProvider(provider), nil
	}
	return capture.ParseAppProvider(provider)
}

func (h connectorAppHandlers) authorize(w http.ResponseWriter, r *http.Request, action principal.Action) bool {
	// HUMAN ONLY, and asked here rather than per-handler because every route on
	// this surface carries x-agent-access: human-only. An agent holding a
	// borrowed passport with capture_settings.read would otherwise read back
	// the installation's client id, its pinned directory and its callback URLs
	// — none of them secret on their own, and together a description of the
	// identity boundary the operator configured.
	if err := auth.RequireHuman(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return false
	}
	if err := auth.Require(r.Context(), capture.SettingsObject, action); err != nil {
		httperr.Write(w, r, err)
		return false
	}
	return true
}

func (h connectorAppHandlers) vaulted(w http.ResponseWriter, r *http.Request) bool {
	if h.store == nil {
		// 503, not 501. The store is nil for exactly one reason — compose builds
		// it inside WithKeyvault, so a role that composes no vault has none — and
		// that is an installation lacking somewhere to seal a secret, which is
		// the operator's to fix. 501 would say this BUILD does not implement the
		// operation, sending an integrator to look for a newer version that
		// cannot help.
		httperr.ServiceUnavailable(w, r, capture.ErrNoVault.Error())
		return false
	}
	return true
}

// envAppSettings are the boot settings each vendor's environment app is read
// from, by the client id that names it.
var envAppSettings = map[capture.AppProvider]struct {
	key      string
	clientID *config.Setting[string]
}{
	capture.AppProviderGoogle:    {key: capture.GoogleAppKey, clientID: programsettings.GmailClientID},
	capture.AppProviderMicrosoft: {key: capture.MicrosoftAppKey, clientID: programsettings.GraphClientID},
}

// locked refuses a change to an app the deployment composed. That app is the
// one every connect uses, so a stored one would be saved and never read. The
// lock comes after the grant and the body, and before the value is judged.
func (h connectorAppHandlers) locked(ctx context.Context, p capture.AppProvider) error {
	if lock, ok := h.envLock(ctx, p); ok {
		return lock
	}
	return nil
}

// envLock is the lock the deployment's app puts on the stored one, named by
// the client id's source. A read reports it and a write is refused with it.
func (h connectorAppHandlers) envLock(ctx context.Context, p capture.AppProvider) (config.LockedError, bool) {
	if h.composed[p].envClientID == "" {
		return config.LockedError{}, false
	}
	app := envAppSettings[p]
	origin, set := loadedConfig(ctx).Locked(ctx, app.clientID.Key())
	if !set {
		origin = config.Origin{Source: config.SourceEnv, Name: app.clientID.Env()}
	}
	return config.LockedError{Key: app.key, Origin: origin}, true
}

// sent reads an omitted string field as empty.
//
// The write-only fields arrive as pointers because the schema marks
// `client_secret` writeOnly, which is what keeps it out of every generated
// response type. Absent becomes empty, and the store refuses empty BY NAME
// rather than sealing a zero-length secret that would authenticate nothing
// while reading as configured.
func sent(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// connectorAppView answers WHICH app this installation will actually use, split
// from the transport so the rule can be read and tested on its own.
//
// The environment's app wins, as it does at the moment of a connect. The
// stored app answers only where the environment composed none.
//
// `configured` answers "can this vendor be connected at all", which is a
// different question from where the app came from: it is true for both
// sources. `source` names the one in use, so the environment reads as the lock
// on the stored app.
func connectorAppView(
	p capture.AppProvider, stored capture.ConnectorAppStatus, composed connectorAppComposition,
) identityapi.ConnectorApp {
	app := identityapi.ConnectorApp{
		Provider:     string(p),
		Configured:   stored.Configured,
		ClientId:     stored.ClientID,
		Tenant:       optionalString(stored.Tenant),
		ConfigId:     optionalString(stored.ConfigID),
		Source:       identityapi.ConnectorAppSourceNone,
		RedirectUris: composed.redirectURIs,
	}
	switch {
	case composed.envClientID != "":
		app.Source = identityapi.ConnectorAppSourceEnvironment
		app.Configured = true
		app.ClientId = composed.envClientID
		// The environment's OWN directory, never the stored app's: pairing one
		// app's id with another's directory would send an operator to check a
		// registration that is not the one in use.
		app.Tenant = optionalString(composed.envTenant)
	case stored.Configured:
		app.Source = identityapi.ConnectorAppSourceStored
	}
	// An empty LIST and not null: the field is contract-required, and a client
	// that has to test for null before iterating is one the contract lied to.
	if app.RedirectUris == nil {
		app.RedirectUris = []identityapi.ConnectorAppRedirectUri{}
	}
	return app
}
