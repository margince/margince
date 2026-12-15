// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package whatsapptest is a fake of Meta's Graph API for the WhatsApp setup
// calls, so tests run the real client against a local server.
package whatsapptest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// Version is the Graph version the fake serves.
const Version = "v99.0"

// Token is one access token the fake knows: the app it was issued for and the
// accounts it may read.
type Token struct {
	App      string
	Accounts []string
	// Expired answers every call with Meta's expired-token error.
	Expired bool
	// NoManagement answers every call with Meta's missing-permission error.
	NoManagement bool
	// Secret is the secret of the token's app, which an appsecret_proof must
	// be made with.
	Secret string
	// ExpiresAt and DataAccessExpiresAt are what debug_token answers; zero
	// answers 0, Meta's word for never.
	ExpiresAt, DataAccessExpiresAt time.Time
}

// Graph is a fake Graph API. Fields may be changed between calls; the fake
// locks around every request.
type Graph struct {
	mu sync.Mutex
	// Numbers holds each account's numbers in Meta's order.
	Numbers map[string][]whatsapp.PhoneNumber
	// Subscribed holds each account's subscribed app ids.
	Subscribed map[string][]string
	Tokens     map[string]Token
	// PageSize is how many numbers one page holds.
	PageSize int
	// FailSubscribe answers the next N subscription POSTs with a 500.
	FailSubscribe int
	// IgnoreSubscribe accepts a subscription and does not list it.
	IgnoreSubscribe bool
	// SubscribeCalls counts the subscription POSTs per account.
	SubscribeCalls map[string]int
	// Overrides holds the callback address each account's subscription sends
	// its events to, when one was given.
	Overrides map[string]whatsapp.Webhook
	// CheckCallback is Meta's call to an override address with its verify
	// token. A false answer refuses the subscription, as Meta does.
	CheckCallback func(whatsapp.Webhook) bool
	// Apps holds each app's secret, for the code exchange and debug_token.
	Apps map[string]string
	// AppCallbacks holds each app's own callback address for account events.
	AppCallbacks map[string]string
	// AppFields holds the webhook fields each app takes for account events.
	AppFields map[string][]string
	// AppInactive lists each app whose subscription to account events Meta
	// answers with active false.
	AppInactive map[string]bool
	// AppNames holds each app's name as the App Dashboard shows it.
	AppNames map[string]string
	// Unavailable answers every call with a 503, as when Meta is down.
	Unavailable bool
	// Codes maps a login dialog's code to the token it is traded for. A code
	// works once.
	Codes map[string]string
	// Registered holds each registered number's PIN.
	Registered map[string]string
	// FailRegister answers the next N registrations with a refusal.
	FailRegister int
	// BeforeCall runs ahead of every answer, so a test can change state while
	// a check waits on Meta.
	BeforeCall func()
}

// New starts the fake and returns it with a client that reaches it.
func New(t *testing.T) (*Graph, *whatsapp.Client) {
	t.Helper()
	g := &Graph{
		Numbers: map[string][]whatsapp.PhoneNumber{}, Subscribed: map[string][]string{},
		Tokens: map[string]Token{}, PageSize: 2, SubscribeCalls: map[string]int{},
		Overrides: map[string]whatsapp.Webhook{}, Apps: map[string]string{}, AppCallbacks: map[string]string{},
		AppFields: map[string][]string{}, AppInactive: map[string]bool{}, AppNames: map[string]string{}, Codes: map[string]string{}, Registered: map[string]string{},
	}
	srv := httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(srv.Close)
	return g, whatsapp.NewClient(srv.Client(), srv.URL, Version, whatsapp.WithoutDialGuardForTest())
}

// Subscriptions returns the subscription POSTs made for account.
func (g *Graph) Subscriptions(account string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.SubscribeCalls[account]
}

// Registration returns the PIN a number was registered with, if it was.
func (g *Graph) Registration(phone string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	pin, ok := g.Registered[phone]
	return pin, ok
}

func (g *Graph) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.BeforeCall != nil {
		g.BeforeCall()
	}
	if g.Unavailable {
		graphError(w, http.StatusServiceUnavailable, 2, "Service temporarily unavailable")
		return
	}
	switch strings.TrimPrefix(r.URL.Path, "/"+Version) {
	case "/oauth/access_token":
		g.exchange(w, r)
		return
	case "/debug_token":
		g.debugToken(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/"+Version+"/")
	if app, isApp := strings.CutSuffix(path, "/subscriptions"); isApp {
		g.appSubscriptions(w, r, app)
		return
	}
	if !strings.Contains(path, "/") && g.appToken(r, path) {
		writeJSON(w, map[string]string{"id": path, "name": g.AppNames[path]})
		return
	}
	token, ok := g.Tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	switch {
	case !ok || token.Expired:
		graphError(w, http.StatusUnauthorized, 190, "Error validating access token")
		return
	case token.NoManagement:
		graphError(w, http.StatusForbidden, 200, "Permissions error")
		return
	case !proofMatches(r.URL.Query().Get("appsecret_proof"), token, r):
		graphError(w, http.StatusBadRequest, 100, "Invalid appsecret_proof provided in the API argument")
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/"+Version), "/"), "/")
	switch {
	case len(parts) == 1 && parts[0] == "app":
		writeJSON(w, map[string]string{"id": token.App})
	case len(parts) != 2:
		w.WriteHeader(http.StatusNotFound)
	case parts[1] == "register" && r.Method == http.MethodPost:
		g.register(w, r, token, parts[0])
	case !slices.Contains(token.Accounts, parts[0]):
		graphError(w, http.StatusBadRequest, 100, "Unsupported get request")
	default:
		g.serveAccount(w, r, token, parts[0], parts[1])
	}
}

// serveAccount answers one edge of an account the token may read.
func (g *Graph) serveAccount(w http.ResponseWriter, r *http.Request, token Token, account, edge string) {
	switch {
	case edge == "phone_numbers" && r.Method == http.MethodGet:
		g.numbersPage(w, r, account)
	case edge == "subscribed_apps" && r.Method == http.MethodGet:
		g.subscribedApps(w, account)
	case edge == "subscribed_apps" && r.Method == http.MethodPost:
		g.subscribe(w, r, token, account)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (g *Graph) subscribedApps(w http.ResponseWriter, account string) {
	type appData struct {
		App struct {
			ID string `json:"id"`
		} `json:"whatsapp_business_api_data"`
		Override string `json:"override_callback_uri,omitempty"`
	}
	list := struct {
		Data []appData `json:"data"`
	}{Data: []appData{}}
	for _, app := range g.Subscribed[account] {
		var entry appData
		entry.App.ID = app
		entry.Override = g.Overrides[account].CallbackURL
		list.Data = append(list.Data, entry)
	}
	writeJSON(w, list)
}

func (g *Graph) subscribe(w http.ResponseWriter, r *http.Request, token Token, account string) {
	g.SubscribeCalls[account]++
	if g.FailSubscribe > 0 {
		g.FailSubscribe--
		graphError(w, http.StatusInternalServerError, 2, "Service temporarily unavailable")
		return
	}
	var hook struct {
		URI   string `json:"override_callback_uri"`
		Token string `json:"verify_token"`
	}
	if r.ContentLength > 0 && !httperr.Decode(w, r, &hook) {
		return
	}
	if hook.URI != "" {
		webhook := whatsapp.Webhook{CallbackURL: hook.URI, VerifyToken: hook.Token}
		if g.CheckCallback != nil && !g.CheckCallback(webhook) {
			graphError(w, http.StatusBadRequest, 2200, "Callback verification failed")
			return
		}
		g.Overrides[account] = webhook
	}
	if !g.IgnoreSubscribe && !slices.Contains(g.Subscribed[account], token.App) {
		g.Subscribed[account] = append(g.Subscribed[account], token.App)
	}
	writeJSON(w, map[string]bool{"success": true})
}

// exchange trades a known code once for its token, if the app's id, secret
// and the redirect address are sent.
func (g *Graph) exchange(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("grant_type") == "client_credentials" {
		g.appAccessToken(w, q.Get("client_id"), q.Get("client_secret"))
		return
	}
	token, known := g.Codes[q.Get("code")]
	secret, app := g.Apps[q.Get("client_id")]
	if !known || !app || secret != q.Get("client_secret") || q.Get("redirect_uri") == "" {
		graphError(w, http.StatusBadRequest, 100, "Invalid verification code format.")
		return
	}
	delete(g.Codes, q.Get("code"))
	writeJSON(w, map[string]string{"access_token": token, "token_type": "bearer"})
}

// appAccessToken answers an app token of the form id|secret for an app's own
// pair. It gives Meta's refusals for an unknown app or a wrong secret.
func (g *Graph) appAccessToken(w http.ResponseWriter, appID, secret string) {
	known, ok := g.Apps[appID]
	switch {
	case !ok:
		graphError(w, http.StatusBadRequest, 101, "Error validating application. Invalid application ID.")
	case known != secret:
		graphError(w, http.StatusBadRequest, 1, "Error validating client secret.")
	default:
		writeJSON(w, map[string]string{"access_token": appID + "|" + secret, "token_type": "bearer"})
	}
}

// appSubscriptions answers an app's own webhook subscriptions, to that app's
// token of the form id|secret.
func (g *Graph) appSubscriptions(w http.ResponseWriter, r *http.Request, app string) {
	if !g.appToken(r, app) {
		graphError(w, http.StatusBadRequest, 190, "Invalid OAuth access token")
		return
	}
	type field struct {
		Name string `json:"name"`
	}
	type entry struct {
		Object      string  `json:"object"`
		CallbackURL string  `json:"callback_url"`
		Active      bool    `json:"active"`
		Fields      []field `json:"fields"`
	}
	list := struct {
		Data []entry `json:"data"`
	}{Data: []entry{}}
	callback, hasCallback := g.AppCallbacks[app]
	names, hasFields := g.AppFields[app]
	if hasCallback || hasFields {
		fields := make([]field, 0, len(names))
		for _, name := range names {
			fields = append(fields, field{Name: name})
		}
		list.Data = append(list.Data, entry{Object: "whatsapp_business_account", CallbackURL: callback, Active: !g.AppInactive[app], Fields: fields})
	}
	writeJSON(w, list)
}

// appToken reports whether the request carries app's own token.
func (g *Graph) appToken(r *http.Request, app string) bool {
	appID, secret, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), "|")
	known, ok := g.Apps[appID]
	return ok && appID == app && known == secret
}

// debugToken answers which app issued the input token and the accounts it
// manages, to an app token of the form id|secret.
func (g *Graph) debugToken(w http.ResponseWriter, r *http.Request) {
	appID, _, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), "|")
	if !g.appToken(r, appID) {
		graphError(w, http.StatusBadRequest, 190, "Invalid OAuth access token")
		return
	}
	token, ok := g.Tokens[r.URL.Query().Get("input_token")]
	type scope struct {
		Scope   string   `json:"scope"`
		Targets []string `json:"target_ids"`
	}
	type data struct {
		AppID               string  `json:"app_id"`
		IsValid             bool    `json:"is_valid"`
		ExpiresAt           int64   `json:"expires_at"`
		DataAccessExpiresAt int64   `json:"data_access_expires_at"`
		Scopes              []scope `json:"granular_scopes"`
	}
	answer := data{
		AppID: token.App, IsValid: ok && !token.Expired,
		ExpiresAt: unixOrZero(token.ExpiresAt), DataAccessExpiresAt: unixOrZero(token.DataAccessExpiresAt),
	}
	if !token.NoManagement {
		answer.Scopes = append(answer.Scopes, scope{Scope: "whatsapp_business_management", Targets: token.Accounts})
	}
	writeJSON(w, struct {
		Data data `json:"data"`
	}{answer})
}

func unixOrZero(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.Unix()
}

// register sets the PIN of a number in an account the token may manage and
// lists it on the Cloud API. A registered number refuses another PIN, as Meta's
// two-step check does.
func (g *Graph) register(w http.ResponseWriter, r *http.Request, token Token, phone string) {
	var body struct {
		Product string `json:"messaging_product"`
		PIN     string `json:"pin"`
	}
	if !httperr.Decode(w, r, &body) {
		return
	}
	if body.Product != "whatsapp" || len(body.PIN) != 6 {
		graphError(w, http.StatusBadRequest, 100, "Invalid parameter")
		return
	}
	owned := slices.ContainsFunc(token.Accounts, func(account string) bool {
		return slices.ContainsFunc(g.Numbers[account], func(n whatsapp.PhoneNumber) bool { return n.ID == phone })
	})
	pin, registered := g.Registered[phone]
	switch {
	case !owned:
		graphError(w, http.StatusBadRequest, 100, "Unsupported post request")
	case g.FailRegister > 0:
		g.FailRegister--
		graphError(w, http.StatusBadRequest, 133005, "Two step verification PIN mismatch")
	case registered && pin != body.PIN:
		graphError(w, http.StatusBadRequest, 133005, "Two step verification PIN mismatch")
	default:
		g.Registered[phone] = body.PIN
		for account, numbers := range g.Numbers {
			for i := range numbers {
				if numbers[i].ID == phone {
					g.Numbers[account][i].PlatformType = "CLOUD_API"
				}
			}
		}
		writeJSON(w, map[string]bool{"success": true})
	}
}

// numbersPage answers one page, with an "after" cursor equal to the index of
// the next number.
func (g *Graph) numbersPage(w http.ResponseWriter, r *http.Request, account string) {
	all := g.Numbers[account]
	start := 0
	if after := r.URL.Query().Get("after"); after != "" {
		start = slices.IndexFunc(all, func(n whatsapp.PhoneNumber) bool { return n.ID == after }) + 1
	}
	end := min(start+g.PageSize, len(all))
	type paging struct {
		Cursors struct {
			After string `json:"after"`
		} `json:"cursors"`
		Next string `json:"next"`
	}
	page := struct {
		Data   []whatsapp.PhoneNumber `json:"data"`
		Paging *paging                `json:"paging,omitempty"`
	}{Data: all[start:end]}
	if end < len(all) {
		page.Paging = &paging{Next: "https://graph.example/next"}
		page.Paging.Cursors.After = all[end-1].ID
	}
	writeJSON(w, page)
}

// proofMatches accepts a call without a proof, as Meta does for an app that
// does not require one, and checks a proof that is sent.
func proofMatches(proof string, token Token, r *http.Request) bool {
	if proof == "" {
		return true
	}
	mac := hmac.New(sha256.New, []byte(token.Secret))
	mac.Write([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
	return hmac.Equal([]byte(proof), []byte(hex.EncodeToString(mac.Sum(nil))))
}

func graphError(w http.ResponseWriter, status, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	type graphErr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	writeJSON(w, struct {
		Error graphErr `json:"error"`
	}{graphErr{Code: code, Message: message}})
}

func writeJSON[T any](w http.ResponseWriter, v T) {
	w.Header().Set("Content-Type", "application/json")
	//craft:ignore swallowed-errors a fake server's write fails only when the test client left, and the client's own error reports that
	_ = json.NewEncoder(w).Encode(v)
}
