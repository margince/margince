// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package zalotest is a fake of Zalo's token refresh and OA profile calls, so
// tests run the real client against a local server.
package zalotest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
)

// Grant is what one pair of tokens was issued for.
type Grant struct {
	OAID, AppID, AppSecret string
}

// Zalo is the fake. Fields may be changed between calls; the fake locks
// around every request.
type Zalo struct {
	mu sync.Mutex
	// Access maps each live access token to the OA it reads.
	Access map[string]string
	// Refresh maps each unspent refresh token to its grant. A refresh spends
	// it, as Zalo does.
	Refresh map[string]Grant
	// ExpiresIn is the lifetime in seconds of the access tokens a refresh issues.
	ExpiresIn int
	// Down drops every call unanswered, and RefreshDown only the refresh.
	Down, RefreshDown bool
	issued            int
	refreshes         int
	requests          int
	// latest is the access token the last refresh of each OA issued.
	latest map[string]string
	t      *testing.T
}

// New starts the fake and returns it with a client that reaches it.
func New(t *testing.T) (*Zalo, *zalo.Client) {
	t.Helper()
	z := &Zalo{Access: map[string]string{}, Refresh: map[string]Grant{}, ExpiresIn: 90000, latest: map[string]string{}, t: t}
	srv := httptest.NewServer(http.HandlerFunc(z.serve))
	t.Cleanup(srv.Close)
	return z, zalo.NewClient(srv.Client(), srv.URL, srv.URL)
}

// Grant makes access and refresh a pair the OA admin pasted for g.
func (z *Zalo) Grant(g Grant, access, refresh string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.Access[access] = g.OAID
	z.Refresh[refresh] = g
}

// Refreshes counts the refresh calls Zalo answered with a new pair.
func (z *Zalo) Refreshes() int {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.refreshes
}

// Requests counts every call that reached the fake, answered or not.
func (z *Zalo) Requests() int {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.requests
}

// Issued returns the access token the last refresh issued for oaID, which is
// what a checked connect seals.
func (z *Zalo) Issued(oaID string) string {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.latest[oaID]
}

func (z *Zalo) serve(w http.ResponseWriter, r *http.Request) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.requests++
	if z.Down {
		z.hangUp(w)
		return
	}
	switch r.URL.Path {
	case "/v2.0/oa/getoa":
		z.profile(w, r)
	case "/v4/oa/access_token":
		if z.RefreshDown {
			z.hangUp(w)
			return
		}
		z.refresh(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (z *Zalo) profile(w http.ResponseWriter, r *http.Request) {
	oa, ok := z.Access[r.Header.Get("access_token")]
	if !ok {
		writeJSON(w, map[string]any{zaloError: -216, "message": "Access token is invalid"})
		return
	}
	writeJSON(w, map[string]any{zaloError: 0, "message": "Success", "data": map[string]any{"oa_id": oa, "name": "OA " + oa}})
}

func (z *Zalo) refresh(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	token := r.PostForm.Get("refresh_token")
	g, ok := z.Refresh[token]
	if !ok || g.AppID != r.PostForm.Get("app_id") || g.AppSecret != r.Header.Get("secret_key") {
		writeJSON(w, map[string]any{zaloError: -14014, "error_name": "Invalid refresh token"})
		return
	}
	delete(z.Refresh, token)
	z.issued++
	z.refreshes++
	access, refresh := fmt.Sprintf("zalo-access-%d", z.issued), fmt.Sprintf("zalo-refresh-%d", z.issued)
	z.Access[access] = g.OAID
	z.Refresh[refresh] = g
	z.latest[g.OAID] = access
	writeJSON(w, map[string]any{"access_token": access, "refresh_token": refresh, "expires_in": strconv.Itoa(z.ExpiresIn)})
}

// zaloError is the field Zalo answers its error code in.
const zaloError = "error"

// hangUp drops the connection without an answer, as an unreachable Zalo does.
func (z *Zalo) hangUp(w http.ResponseWriter) {
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		z.t.Errorf("zalotest: taking over the connection to drop it: %v", err)
		return
	}
	if err := conn.Close(); err != nil {
		z.t.Errorf("zalotest: dropping the connection: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, v map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	//craft:ignore swallowed-errors a fake server's write fails only when the test client left, and the client's own error reports that
	_ = json.NewEncoder(w).Encode(v)
}
