// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture/graph"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// graphWiredHandlers is wiredHandlers (the Gmail app) plus the Microsoft app,
// the both-providers deployment the dispatch has to keep apart.
func graphWiredHandlers() connectorHandlers {
	h := wiredHandlers()
	h.graphOAuth = graph.NewOAuth(graph.OAuthConfig{ClientID: "ms-cid", ClientSecret: "ms-sec", Scopes: []string{"offline_access", "Mail.Read"}})
	h.graphAPI = graph.NewAPI(nil, "")
	return h
}

func TestConnectGraphReturnsMicrosoftAuthorizeURL(t *testing.T) {
	h := graphWiredHandlers()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/connectors/graph/connect", strings.NewReader(`{"share_acknowledged":true}`)).WithContext(humanCtx())

	h.ConnectConnector(rec, req, "graph")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body)
	}
	var resp crmcontracts.ConnectConnectorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.AuthorizeUrl == nil {
		t.Fatal("authorize_url missing")
	}
	u, err := url.Parse(*resp.AuthorizeUrl)
	if err != nil {
		t.Fatalf("authorize_url not a URL: %v", err)
	}
	if u.Host != "login.microsoftonline.com" {
		t.Errorf("authorize host = %q, want login.microsoftonline.com", u.Host)
	}
	// The redirect_uri points back at OUR graph callback, and the state binds
	// the provider so the gmail callback can't complete a graph flow.
	if got := u.Query().Get("redirect_uri"); got != "https://api.test/v1/connectors/graph/callback" {
		t.Errorf("redirect_uri = %q, want the graph callback", got)
	}
	st, err := h.signer.verify(u.Query().Get("state"), time.Now())
	if err != nil {
		t.Fatalf("authorize_url state does not verify: %v", err)
	}
	if st.Provider != "graph" || st.User != ids.MustParse("22222222-2222-2222-2222-222222222222") {
		t.Errorf("state = %+v, want graph + the acting user", st)
	}
}

func TestConnectGraphNotImplementedWhenOnlyGmailWired(t *testing.T) {
	h := wiredHandlers() // gmail app only
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/connectors/graph/connect", strings.NewReader(`{"share_acknowledged":true}`)).WithContext(humanCtx())

	h.ConnectConnector(rec, req, "graph")

	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501 when the Microsoft app is not wired", rec.Code)
	}
}

func TestGcalConnectsAlongsideGraph(t *testing.T) {
	// gcal rides the same Google OAuth app as gmail; wiring the Microsoft
	// (graph) app alongside must not disturb it — the calendar flow still
	// returns its signed authorize URL.
	h := graphWiredHandlers()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/connectors/gcal/connect", strings.NewReader(`{"share_acknowledged":true}`)).WithContext(humanCtx())

	h.ConnectConnector(rec, req, "gcal")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for gcal (body %s)", rec.Code, rec.Body)
	}
}

func TestGraphCallbackRejectsGmailState(t *testing.T) {
	// A state signed for gmail must not complete the graph flow: the provider
	// is bound into the signed tuple.
	h := graphWiredHandlers()
	state := h.signer.sign(connectState{
		User:     ids.MustParse("22222222-2222-2222-2222-222222222222"),
		Provider: "gmail",
		Nonce:    "n",
	}, time.Now().Add(time.Minute))
	code := "the-code"
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/connectors/graph/callback", nil)
	req.AddCookie(&http.Cookie{Name: oauthCSRFCookie, Value: "n", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})

	h.ConnectorOAuthCallback(rec, req, "graph", crmcontracts.ConnectorOAuthCallbackParams{State: state, Code: &code})

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://app.test/#/onboarding/connect/error/graph" {
		t.Errorf("Location = %q, want the error landing (provider mismatch)", loc)
	}
}

func TestGraphCallbackNotImplementedWhenUnwired(t *testing.T) {
	h := wiredHandlers() // gmail only — the graph surface keeps its 501
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/connectors/graph/callback", nil)

	h.ConnectorOAuthCallback(rec, req, "graph", crmcontracts.ConnectorOAuthCallbackParams{})

	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", rec.Code)
	}
}

func TestGraphConfigGating(t *testing.T) {
	full := GraphConfig{ClientID: "id", ClientSecret: "sec", StateKey: "0123456789abcdef0123456789abcdef", PublicBaseURL: "https://app"}
	cases := []struct {
		name             string
		cfg              GraphConfig
		canSync, connect bool
	}{
		{"full", full, true, true},
		{"sync only (no state/url)", GraphConfig{ClientID: "id", ClientSecret: "sec"}, true, false},
		{"missing secret", GraphConfig{ClientID: "id"}, false, false},
		{"empty", GraphConfig{}, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.cfg.canSync() != c.canSync {
				t.Errorf("canSync = %v, want %v", c.cfg.canSync(), c.canSync)
			}
			if c.cfg.canConnect() != c.connect {
				t.Errorf("canConnect = %v, want %v", c.cfg.canConnect(), c.connect)
			}
		})
	}
}

func TestWithGraphCaptureWiresSharesOrSkips(t *testing.T) {
	gmailFull := GmailConfig{ClientID: "id", ClientSecret: "sec", StateKey: "0123456789abcdef0123456789abcdef", PublicBaseURL: "https://app"}
	graphFull := GraphConfig{ClientID: "ms-id", ClientSecret: "ms-sec", StateKey: "0123456789abcdef0123456789abcdef", PublicBaseURL: "https://app"}

	// Both apps configured → one shared registry carrying both connectors.
	var s Server
	s.vault = fakeVault{}
	WithGmailCapture(gmailFull, CaptureConfig{})(&s, nil)
	WithGraphCapture(graphFull)(&s, nil)
	if s.graphOAuth == nil {
		t.Fatal("WithGraphCapture(full) with a vault did not wire the graph OAuth app")
	}
	names := registeredNames(s.connectorHandlers.registry.Connectors())
	if !names["gmail"] || !names["graph"] {
		t.Errorf("shared registry connectors = %v, want gmail AND graph registered", names)
	}

	// Graph-only deployment → WithGraphCapture builds the registry itself.
	var s2 Server
	s2.vault = fakeVault{}
	WithGraphCapture(graphFull)(&s2, nil)
	if s2.connectorHandlers.registry == nil || s2.graphOAuth == nil {
		t.Fatal("graph-only WithGraphCapture should build the connect registry")
	}
	if s2.publicBaseURL != "https://app" {
		t.Errorf("graph-only wiring publicBaseURL = %q, want the configured one", s2.publicBaseURL)
	}

	// No vault → no-op (can't seal the refresh token).
	var s3 Server
	WithGraphCapture(graphFull)(&s3, nil)
	if s3.graphOAuth != nil {
		t.Error("WithGraphCapture without a vault should be a no-op")
	}

	// Missing the state key → no-op, surface stays its 501.
	var s4 Server
	s4.vault = fakeVault{}
	WithGraphCapture(GraphConfig{ClientID: "ms-id", ClientSecret: "ms-sec"})(&s4, nil)
	if s4.graphOAuth != nil {
		t.Error("WithGraphCapture without a state key/base URL should be a no-op")
	}
}

func TestCaptureSyncRegistryRegistersConfiguredProviders(t *testing.T) {
	both := CaptureSyncRegistry(nil, nil,
		GmailConfig{ClientID: "id", ClientSecret: "sec"},
		GraphConfig{ClientID: "ms-id", ClientSecret: "ms-sec"}, CaptureConfig{}, nil)
	names := registeredNames(both.Connectors())
	if !names["imap"] || !names["gmail"] || !names["graph"] {
		t.Errorf("connectors = %v, want imap+gmail+graph", names)
	}

	bare := CaptureSyncRegistry(nil, nil, GmailConfig{}, GraphConfig{}, CaptureConfig{}, nil)
	names = registeredNames(bare.Connectors())
	if !names["imap"] || names["gmail"] || names["graph"] {
		t.Errorf("connectors = %v, want imap only when neither app is configured", names)
	}
}

func registeredNames(descs []connector.Descriptor) map[string]bool {
	names := make(map[string]bool, len(descs))
	for _, d := range descs {
		names[d.Name] = true
	}
	return names
}

// THE WORKER CARRIES A RUNTIME RESOLVER FOR EVERY VENDOR, so a vendor whose app
// exists only in the database still gets its connectors registered.
//
// Precisely what this pins, and no more: that CaptureSyncRegistry hands a
// resolver to both vendors' registrations. appReachable registers on the
// resolver existing, not on it finding an app, so an empty store passes. The
// environment is empty only to take that source away.
//
// That is the seam this ticket is about. The dispatcher walks
// registry.Connectors(), so a vendor the worker never registered is a mailbox
// that connects and is then never enumerated: an empty inbox rather than a
// broken one. Microsoft was registered from environment credentials alone while
// Google resolved a stored app, and nothing failed to say so.
//
// Whether a resolver then RESOLVES is a different question, held elsewhere:
// TestAStoredAppRegistersTheGoogleConnectors over appReachable's sources,
// and TestEveryMicrosoftMethodReachesTheSameResolvedApp end to end through the
// Graph authorizer.
func TestTheWorkerCarriesARuntimeResolverForEveryVendor(t *testing.T) {
	// A pool and a vault, and nothing in the environment: with the environment
	// source gone, a registration can only come from the resolver.
	resolvers := CaptureSyncRegistry(&pgxpool.Pool{}, fakeVault{},
		GmailConfig{}, GraphConfig{}, CaptureConfig{}, nil)

	names := registeredNames(resolvers.Connectors())
	for _, want := range []string{"gmail", "gcal", "graph", "graphcal"} {
		if !names[want] {
			t.Errorf("no %q connector with a resolver available: an installation that configured "+
				"that app in the product connects the mailbox and then nothing pulls it — "+
				"connectors = %v", want, names)
		}
	}
}

// AND REGISTERS NONE OF THEM WHERE NEITHER SOURCE IS THERE — no resolver to
// build one from and nothing in the environment. A connector with no app behind
// it fails every call with "no app configured", which is a worse answer than the
// declared 501: it looks configured and is not.
func TestTheWorkerRegistersNoVendorWithNeitherSource(t *testing.T) {
	names := registeredNames(
		CaptureSyncRegistry(nil, nil, GmailConfig{}, GraphConfig{}, CaptureConfig{}, nil).Connectors())
	for _, unwanted := range []string{"gmail", "gcal", "graph", "graphcal"} {
		if names[unwanted] {
			t.Errorf("registered %q with neither a stored app to resolve nor one in the "+
				"environment — connectors = %v", unwanted, names)
		}
	}
	if !names["imap"] {
		t.Error("the standing IMAP connector needs no app and must be there regardless")
	}
}

// historyGraphAPI answers each well-known folder by its own name and records
// the folders a history estimate counts.
type historyGraphAPI struct {
	graph.API
	counted []string
}

func (a *historyGraphAPI) FolderID(_ context.Context, _, wellKnown string) (string, error) {
	return wellKnown, nil
}

func (a *historyGraphAPI) ListFolders(context.Context, string) ([]connector.NamedContainer, bool, error) {
	return nil, false, nil
}

func (a *historyGraphAPI) CountAfter(_ context.Context, _ string, _ time.Time, folder string) (int, error) {
	a.counted = append(a.counted, folder)
	return 0, nil
}

type tokenOnlyAuthorizer struct{ graph.Authorizer }

func (tokenOnlyAuthorizer) Refresh(context.Context, string, []string) (oauthflow.TokenRefresh, error) {
	return oauthflow.TokenRefresh{AccessToken: "access"}, nil
}

func TestTheOutlookConnectorCountsTheConfiguredHistoryFolders(t *testing.T) {
	api := &historyGraphAPI{}
	c := outlookMailConnector(tokenOnlyAuthorizer{}, api, GraphConfig{HistoryFolders: []string{graph.FolderArchive}}, connector.BackfillTuning{})
	auth, err := json.Marshal(map[string]any{"refresh_token": "refresh", "owner_email": "owner@example.com", "scopes": []string{"read"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.EstimateBackfill(context.Background(), auth, time.Time{}); err != nil {
		t.Fatalf("estimate: %v", err)
	}
	if !slices.Contains(api.counted, graph.FolderArchive) {
		t.Errorf("the estimate counted %v, want the configured Archive folder among them", api.counted)
	}
}
