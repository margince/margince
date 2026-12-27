// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestASessionCookieWriteMustComeFromOurOwnOrigin(t *testing.T) {
	t.Parallel()
	const host = "crm.example.com"
	cases := map[string]struct {
		method, path string
		headers      map[string]string
		noCookie     bool
		refused      bool
	}{
		"same origin":                   {http.MethodPost, "/v1/users", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://" + host}, false, false},
		"typed or extension initiated":  {http.MethodPost, "/v1/users", map[string]string{"Sec-Fetch-Site": "none"}, false, false},
		"non-browser client":            {http.MethodPost, "/v1/users", nil, false, false},
		"old browser, own origin":       {http.MethodPost, "/v1/users", map[string]string{"Origin": "https://" + host}, false, false},
		"sibling host of the same site": {http.MethodPost, "/v1/users", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://blog.example.com"}, false, true},
		"cross-site":                    {http.MethodPost, "/oauth/authorize", map[string]string{"Sec-Fetch-Site": "cross-site"}, false, true},
		"old browser, foreign origin":   {http.MethodDelete, "/v1/users/1", map[string]string{"Origin": "https://blog.example.com"}, false, true},
		"sign-out from a sibling":       {http.MethodPost, "/v1/auth/logout", map[string]string{"Sec-Fetch-Site": "same-site"}, false, true},
		"a read is not a write":         {http.MethodGet, "/v1/users", map[string]string{"Sec-Fetch-Site": "same-site"}, false, false},
		"no session cookie":             {http.MethodPost, "/v1/users", map[string]string{"Sec-Fetch-Site": "cross-site"}, true, false},
		"the anonymous public surface":  {http.MethodPost, "/v1/public/forms/x", map[string]string{"Sec-Fetch-Site": "same-site"}, false, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(tc.method, "https://"+host+tc.path, nil)
			for key, value := range tc.headers {
				r.Header.Set(key, value)
			}
			if !tc.noCookie {
				r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "stands-in-for-a-token"})
			}
			rec := httptest.NewRecorder()
			if got := refuseForeignCookieWrite(rec, r); got != tc.refused {
				t.Fatalf("refused = %v, want %v", got, tc.refused)
			}
			if tc.refused && rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
		})
	}
}

// The guard sits in front of the installation lookup, so a refused request
// reaches no store and no handler.
func TestTheMiddlewareRefusesAForeignCookieWriteBeforeAnythingElse(t *testing.T) {
	t.Parallel()
	reached := false
	h := Handlers{}.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	r := httptest.NewRequest(http.MethodPost, "https://crm.example.com/v1/users", nil)
	r.Header.Set("Sec-Fetch-Site", "same-site")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "stands-in-for-a-token"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden || reached {
		t.Fatalf("status = %d, handler reached = %v; want 403 and not reached", rec.Code, reached)
	}
}
