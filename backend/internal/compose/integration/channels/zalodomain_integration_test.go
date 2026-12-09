// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"io"
	"net/http"
	"strings"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
	e := setupZalo(t)
	const code = "VzQC6wkaBK1jshzBv_ibOnRbZKpwcbmMDpG"
	if status, _ := fetchZaloFile(t, e, code); status != http.StatusNotFound {
		t.Fatalf("with nothing saved the file answered %d, want 404", status)
	}

	var saved crmcontracts.ZaloDomainVerification
	pasted := `<meta property="zalo-platform-site-verification" content="` + code + `" />`
	if status := e.Call(t, http.MethodPut, zaloDomainPath, map[string]any{"value": pasted}, nil, &saved); status != http.StatusOK {
		t.Fatalf("saving Zalo's tag answered %d", status)
	}
	if saved.FileName == nil || *saved.FileName != "zalo_verifier"+code+".html" {
		t.Fatalf("saved %+v, want the file Zalo names", saved)
	}
	var read crmcontracts.ZaloDomainVerification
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

	var cleared crmcontracts.ZaloDomainVerification
	if status := e.Call(t, http.MethodPut, zaloDomainPath, map[string]any{"value": ""}, nil, &cleared); status != http.StatusOK || cleared.FileName != nil {
		t.Fatalf("clearing answered %d %+v", status, cleared)
	}
	if status, _ := fetchZaloFile(t, e, code); status != http.StatusNotFound {
		t.Errorf("a cleared file answered %d, want 404", status)
	}
}
