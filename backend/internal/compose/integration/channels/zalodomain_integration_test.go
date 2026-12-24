// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
)

const zaloDomainPath = "/v1/channel-connections/zalo-oa/domain-verification"

// fetchZaloFile asks for the file as Zalo does: with no session cookie, at the
// root of the host.
func fetchZaloFile(t *testing.T, e *telegramEnv, code string) (int, string) {
	t.Helper()
	resp, err := e.TS.Client().Get(e.TS.URL + "/zalo_verifier" + code + ".html")
	if err != nil {
		t.Fatalf("fetching the file: %v", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("closing the file: %v", err)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the file: %v", err)
	}
	return resp.StatusCode, string(body)
}

func TestTheFileAnAdminSavesIsWhatZaloFetches(t *testing.T) {
	t.Parallel()
	e := setupZalo(t)
	const code = "VzQC6wkaBK1jshzBv_ibOnRbZKpwcbmMDpG"
	if status, _ := fetchZaloFile(t, e, code); status != http.StatusNotFound {
		t.Fatalf("with nothing saved the file answered %d, want 404", status)
	}

	var saved connectorsapi.ZaloDomainVerification
	pasted := `<meta property="zalo-platform-site-verification" content="` + code + `" />`
	if status := e.Call(t, http.MethodPut, zaloDomainPath, map[string]any{"value": pasted}, nil, &saved); status != http.StatusOK {
		t.Fatalf("saving Zalo's tag answered %d", status)
	}
	if saved.FileName == nil || *saved.FileName != "zalo_verifier"+code+".html" {
		t.Fatalf("saved %+v, want the file Zalo names", saved)
	}
	var read connectorsapi.ZaloDomainVerification
	if status := e.Call(t, http.MethodGet, zaloDomainPath, nil, nil, &read); status != http.StatusOK || read.FileName == nil || *read.FileName != *saved.FileName {
		t.Fatalf("reading it back answered %d %+v", status, read)
	}

	status, body := fetchZaloFile(t, e, code)
	if status != http.StatusOK || !strings.Contains(body, `content="`+code+`"`) {
		t.Fatalf("the saved file answered %d %q", status, body)
	}
	if status, _ := fetchZaloFile(t, e, "AnotherAppsCode1"); status != http.StatusNotFound {
		t.Errorf("another code answered %d; only the saved one may be served", status)
	}

	if status := e.Call(t, http.MethodPut, zaloDomainPath, map[string]any{}, nil, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("a body without value answered %d, want 422", status)
	}
	if status, _ := fetchZaloFile(t, e, code); status != http.StatusOK {
		t.Errorf("a body without value stopped the file: it answered %d", status)
	}

	var cleared connectorsapi.ZaloDomainVerification
	if status := e.Call(t, http.MethodPut, zaloDomainPath, map[string]any{"value": ""}, nil, &cleared); status != http.StatusOK || cleared.FileName != nil {
		t.Fatalf("clearing answered %d %+v", status, cleared)
	}
	if status, _ := fetchZaloFile(t, e, code); status != http.StatusNotFound {
		t.Errorf("a cleared file answered %d, want 404", status)
	}
}

func TestABootSetCodeIsServedAndLockedOnTheScreen(t *testing.T) {
	t.Parallel()
	const code = "BootSetZaloCode_42"
	boot := apptest.LoadEnv(t, []string{"MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER=" + code})
	e := setupZaloWith(t, compose.WithConfig(boot))

	status, body := fetchZaloFile(t, e, code)
	if status != http.StatusOK || !strings.Contains(body, `content="`+code+`"`) {
		t.Fatalf("the boot-set file answered %d %q", status, body)
	}
	var read connectorsapi.ZaloDomainVerification
	if status := e.Call(t, http.MethodGet, zaloDomainPath, nil, nil, &read); status != http.StatusOK || read.Locks == nil || len(*read.Locks) != 1 {
		t.Fatalf("reading it answered %d %+v, want the boot source's lock", status, read)
	}
	if status := e.Call(t, http.MethodPut, zaloDomainPath, map[string]any{"value": "zalo"}, nil, nil); status != http.StatusConflict {
		t.Errorf("unreadable text over a boot-set code answered %d, want the lock's 409", status)
	}
}

// The file is answered in front of the mux, so the mux's own answers to every
// other one-segment path are untouched.
func TestTheMuxStillAnswersThePathsBesideTheFile(t *testing.T) {
	t.Parallel()
	e := setupZalo(t)
	client := *e.TS.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	get := func(path string) (int, string) {
		resp, err := client.Get(e.TS.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		if err := resp.Body.Close(); err != nil {
			t.Errorf("closing %s: %v", path, err)
		}
		return resp.StatusCode, resp.Header.Get("Location")
	}
	if status, location := get("/v1"); status/100 != 3 || location != "/v1/" {
		t.Errorf("GET /v1 answered %d to %q, want the mux's redirect to /v1/", status, location)
	}
	if status, _ := get("/no-such-page"); status != http.StatusNotFound {
		t.Errorf("GET /no-such-page answered %d, want the mux's 404", status)
	}
}
