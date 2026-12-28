// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package agentaccess

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"testing"
)

// concurrentTokenExchange fires two already-minted authorization codes at
// /oauth/token at once. It cannot use exchange/postToken: only the goroutine
// running the test may call t, so each presentation reports its outcome as a
// value the way presentInParallel's present does for refresh rotation.
func (o *oauthEnv) concurrentTokenExchange(codeA, codeB string) (a, b renewal) {
	formFor := func(code string) string {
		return url.Values{
			"grant_type":    {"authorization_code"},
			"client_id":     {o.clientID},
			"redirect_uri":  {oauthRedirect},
			"code_verifier": {o.verifier},
			"code":          {code},
		}.Encode()
	}
	forms := [2]string{formFor(codeA), formFor(codeB)}
	results := [2]renewal{}

	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := range forms {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-release
			results[i] = o.present(forms[i])
		}(i)
	}
	close(release)
	wg.Wait()
	return results[0], results[1]
}

func TestConcurrentCodeExchangesForOneClientSerialize(t *testing.T) {
	t.Parallel()
	o := setupOAuth(t)

	codeA := o.authorize(t, url.Values{"scope": {"read write"}})
	codeB := o.authorize(t, url.Values{"scope": {"read write"}})

	a, b := o.concurrentTokenExchange(codeA, codeB)

	for name, r := range map[string]renewal{"first exchange": a, "second exchange": b} {
		if r.err != nil {
			t.Fatalf("%s failed on the interleaving rather than the rule: %v", name, r.err)
		}
		if r.status != http.StatusOK {
			t.Fatalf("%s → %d %s, want 200: each code is independently valid, so the "+
				"lock must serialize the pair rather than fail either one", name, r.status, r.body)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(r.body), &payload); err != nil {
			t.Fatalf("%s: decoding the token response: %v", name, err)
		}
		if accessToken, _ := payload["access_token"].(string); accessToken == "" {
			t.Fatalf("%s: response carried no access_token: %s", name, r.body)
		}
	}

	assertOwnerCount(t, o, 2,
		`SELECT count(*) FROM oauth_grant WHERE client_id = $1 AND revoked_at IS NULL`, o.clientID)
}
