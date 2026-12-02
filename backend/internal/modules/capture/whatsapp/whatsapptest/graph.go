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

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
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
}

// New starts the fake and returns it with a client that reaches it.
func New(t *testing.T) (*Graph, *whatsapp.Client) {
	t.Helper()
	g := &Graph{
		Numbers: map[string][]whatsapp.PhoneNumber{}, Subscribed: map[string][]string{},
		Tokens: map[string]Token{}, PageSize: 2, SubscribeCalls: map[string]int{},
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

func (g *Graph) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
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
		g.subscribe(w, token, account)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (g *Graph) subscribedApps(w http.ResponseWriter, account string) {
	type appData struct {
		App struct {
			ID string `json:"id"`
		} `json:"whatsapp_business_api_data"`
	}
	list := struct {
		Data []appData `json:"data"`
	}{Data: []appData{}}
	for _, app := range g.Subscribed[account] {
		var entry appData
		entry.App.ID = app
		list.Data = append(list.Data, entry)
	}
	writeJSON(w, list)
}

func (g *Graph) subscribe(w http.ResponseWriter, token Token, account string) {
	g.SubscribeCalls[account]++
	if g.FailSubscribe > 0 {
		g.FailSubscribe--
		graphError(w, http.StatusInternalServerError, 2, "Service temporarily unavailable")
		return
	}
	if !g.IgnoreSubscribe && !slices.Contains(g.Subscribed[account], token.App) {
		g.Subscribed[account] = append(g.Subscribed[account], token.App)
	}
	writeJSON(w, map[string]bool{"success": true})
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
