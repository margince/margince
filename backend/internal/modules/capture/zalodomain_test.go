// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/config/configtest"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const zaloTestCode = "VzQC6wkaBK1jshzBv_ibOnRbZKpwcbmMDpG"

func TestEveryFormZaloShowsReadsAsTheCodeInTheFileName(t *testing.T) {
	for _, pasted := range []string{
		zaloTestCode,
		"zalo_verifier" + zaloTestCode + ".html",
		"  /zalo_verifier" + zaloTestCode + ".html\n",
		"https://crm.example.com/zalo_verifier" + zaloTestCode + ".html",
		`<meta property="zalo-platform-site-verification" content="` + zaloTestCode + `" />`,
		`<meta property='zalo-platform-site-verification' content='` + zaloTestCode + `'>`,
	} {
		if code, err := ReadZaloVerifier(pasted); err != nil || code != zaloTestCode {
			t.Errorf("ReadZaloVerifier(%q) = %q, %v; want %q", pasted, code, err, zaloTestCode)
		}
	}
}

func TestABareCodeOrTagContentKeepsTheFilePrefixItCarries(t *testing.T) {
	const code = "zalo_verifierABCDEFGH"
	for _, pasted := range []string{
		code,
		`<meta property="zalo-platform-site-verification" content="` + code + `" />`,
		"zalo_verifier" + code + ".html",
	} {
		if got, err := ReadZaloVerifier(pasted); err != nil || got != code {
			t.Errorf("ReadZaloVerifier(%q) = %q, %v; want %q", pasted, got, err, code)
		}
	}
}

func TestAnEmptyValueStopsServingTheFile(t *testing.T) {
	if code, err := ReadZaloVerifier("   "); err != nil || code != "" {
		t.Errorf("ReadZaloVerifier(blank) = %q, %v; want no code", code, err)
	}
}

func TestAValueWithNoZaloCodeIsRefused(t *testing.T) {
	for _, pasted := range []string{
		"zalo",
		"zalo_verifier.html",
		"zalo_verifier../../etc/passwd.html",
		`<meta property="zalo-platform-site-verification" content="" />`,
		"zalo_verifier" + strings.Repeat("a", 129) + ".html",
		"code with spaces in it",
	} {
		if code, err := ReadZaloVerifier(pasted); !errors.Is(err, ErrZaloVerifierUnreadable) {
			t.Errorf("ReadZaloVerifier(%q) = %q, %v; want it refused", pasted, code, err)
		}
	}
}

func TestABootSourceMustSetACodeOrNothing(t *testing.T) {
	if err := validZaloVerifier(""); err != nil {
		t.Errorf("an empty code is refused: %v", err)
	}
	if err := validZaloVerifier("zalo_verifier" + zaloTestCode + ".html"); err == nil {
		t.Error("a whole file name was taken as the code, so the served path would carry the name twice")
	}
}

// zaloFile sits in front of an empty mux, whose answers are what a request the
// file does not serve must get.
func zaloFile(code func(context.Context) (string, error), perMinute int) ZaloDomainFile {
	registry := ratelimit.NewRegistry()
	return zaloDomainFileOn(code, func(name string, kind ratelimit.Kind, _ int, span time.Duration) *ratelimit.Limiter {
		return registry.New(name, kind, perMinute, span)
	}, http.NewServeMux())
}

func assertTheMuxsOwnAnswer(t *testing.T, rec *httptest.ResponseRecorder, method, path string) {
	t.Helper()
	want := httptest.NewRecorder()
	http.NewServeMux().ServeHTTP(want, httptest.NewRequest(method, path, nil))
	if rec.Code != want.Code || rec.Body.String() != want.Body.String() || rec.Header().Get("Content-Type") != want.Header().Get("Content-Type") {
		t.Errorf("%s %s answered %d %q, want the mux's own %d %q", method, path, rec.Code, rec.Body, want.Code, want.Body)
	}
}

func savedCode(code string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return code, nil }
}

func serveFile(f ZaloDomainFile, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestTheSavedFileIsServedWithItsCodeInZalosTag(t *testing.T) {
	rec := serveFile(zaloFile(savedCode(zaloTestCode), 60), http.MethodGet, "/zalo_verifier"+zaloTestCode+".html")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("answered %d %q, want 200 text/html", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), `<meta property="zalo-platform-site-verification" content="`+zaloTestCode+`" />`) {
		t.Errorf("the file does not carry the code in Zalo's tag:\n%s", rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("a cached copy would outlive a changed code")
	}
}

func TestAHeadRequestAnswersWithoutTheFile(t *testing.T) {
	rec := serveFile(zaloFile(savedCode(zaloTestCode), 60), http.MethodHead, "/zalo_verifier"+zaloTestCode+".html")
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("answered %d with %d bytes, want 200 and no body", rec.Code, rec.Body.Len())
	}
}

func TestEveryOtherRequestGetsTheMuxsOwnAnswer(t *testing.T) {
	read := 0
	counting := func(context.Context) (string, error) { read++; return zaloTestCode, nil }
	f := zaloFile(counting, 60)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/zalo_verifierAnotherCode123.html"},
		{http.MethodGet, "/favicon.ico"},
		{http.MethodGet, "/zalo_verifier" + zaloTestCode + ".html/../x"},
		{http.MethodGet, "/zalo_verifier" + zaloTestCode},
		{http.MethodGet, "/zalo_verifierabc.html"},
		{http.MethodPost, "/zalo_verifier" + zaloTestCode + ".html"},
	} {
		assertTheMuxsOwnAnswer(t, serveFile(f, tc.method, tc.path), tc.method, tc.path)
	}
	if read != 1 {
		t.Errorf("read the saved code %d times; only a well-formed file name may cost a read", read)
	}
}

func TestNoFileIsServedWhileNoCodeIsSaved(t *testing.T) {
	path := "/zalo_verifier" + zaloTestCode + ".html"
	assertTheMuxsOwnAnswer(t, serveFile(zaloFile(savedCode(""), 60), http.MethodGet, path), http.MethodGet, path)
}

func TestAFailedReadIsNotAMissingFile(t *testing.T) {
	failing := func(context.Context) (string, error) { return "", errors.New("database down") }
	rec := serveFile(zaloFile(failing, 60), http.MethodGet, "/zalo_verifier"+zaloTestCode+".html")
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "database down") {
		t.Errorf("answered %d %q, want a 503 that does not quote the cause", rec.Code, rec.Body)
	}
}

func TestACallerOverItsShareGetsTheMuxsAnswerWithoutARead(t *testing.T) {
	read := 0
	counting := func(context.Context) (string, error) { read++; return zaloTestCode, nil }
	f := zaloFile(counting, 1)
	path := "/zalo_verifier" + zaloTestCode + ".html"
	if rec := serveFile(f, http.MethodGet, path); rec.Code != http.StatusOK {
		t.Fatalf("first call answered %d", rec.Code)
	}
	assertTheMuxsOwnAnswer(t, serveFile(f, http.MethodGet, path), http.MethodGet, path)
	if read != 1 {
		t.Errorf("read the saved code %d times; a throttled call may not cost a read", read)
	}
}

func TestTheMuxsRedirectsStillAnswerBehindTheFile(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("/v1/", http.NotFoundHandler())
	registry := ratelimit.NewRegistry()
	f := zaloDomainFileOn(savedCode(zaloTestCode), registry.New, mux)
	want := httptest.NewRecorder()
	mux.ServeHTTP(want, httptest.NewRequest(http.MethodGet, "/v1", nil))
	rec := serveFile(f, http.MethodGet, "/v1")
	if rec.Code/100 != 3 || rec.Code != want.Code || rec.Header().Get("Location") != "/v1/" {
		t.Errorf("GET /v1 answered %d to %q, want the mux's own %d to /v1/", rec.Code, rec.Header().Get("Location"), want.Code)
	}
}

func asChannelAdmin(grant principal.ObjectGrant) context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:admin",
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			Objects:  map[string]principal.ObjectGrant{channelConnectionObject: grant},
		},
	})
}

func lockedDomainHandlers(t *testing.T, base string) ChannelHandlers {
	t.Helper()
	return domainHandlers(t, base, "MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER="+zaloTestCode)
}

func domainHandlers(t *testing.T, base string, env ...string) ChannelHandlers {
	t.Helper()
	cfg := configtest.MustLoadEnv(t, []config.Any{ZaloDomainVerifier}, env...)
	locks := func(ctx context.Context, surface []config.Any) *[]commonapi.SettingLock {
		var out []commonapi.SettingLock
		for _, s := range surface {
			if origin, locked := cfg.Locked(ctx, s.Key()); locked {
				out = append(out, commonapi.SettingLock{Key: s.Key(), Origin: commonapi.SettingOrigin{Name: origin.Name}})
			}
		}
		return &out
	}
	return ChannelHandlers{webhookBaseURL: base}.WithZaloDomainSettings(ZaloDomainSettings{Config: cfg, Locks: locks})
}

func callDomain(ctx context.Context, t *testing.T, h ChannelHandlers, method, body string) (int, connectorsapi.ZaloDomainVerification, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(ctx, method, "/v1/channel-connections/zalo-oa/domain-verification", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if method == http.MethodPut {
		h.UpdateZaloDomainVerification(rec, r)
	} else {
		h.GetZaloDomainVerification(rec, r)
	}
	var out connectorsapi.ZaloDomainVerification
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, out, rec.Body.String()
}

func TestTheFileIsAddressedAtTheRootOfTheApisHost(t *testing.T) {
	h := lockedDomainHandlers(t, "https://crm.example.com/margince-api")
	status, got, _ := callDomain(asChannelAdmin(principal.ObjectGrant{Read: true}), t, h, http.MethodGet, "")
	if status != http.StatusOK || got.FileName == nil || got.FileUrl == nil {
		t.Fatalf("answered %d %+v", status, got)
	}
	if want := "https://crm.example.com/zalo_verifier" + zaloTestCode + ".html"; *got.FileUrl != want {
		t.Errorf("fileUrl = %s, want %s: Zalo fetches the file from the root of the domain", *got.FileUrl, want)
	}
	if got.Locks == nil || len(*got.Locks) != 1 || (*got.Locks)[0].Origin.Name != "MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER" {
		t.Errorf("locks = %+v, want the boot source named", got.Locks)
	}
}

func TestWithNoPublicAddressTheFileHasANameButNoAddress(t *testing.T) {
	status, got, _ := callDomain(asChannelAdmin(principal.ObjectGrant{Read: true}), t, lockedDomainHandlers(t, ""), http.MethodGet, "")
	if status != http.StatusOK || got.FileName == nil || got.FileUrl != nil {
		t.Errorf("answered %d %+v, want a name and no address", status, got)
	}
}

func TestOnlyAChannelAdminReadsTheCode(t *testing.T) {
	status, got, _ := callDomain(asChannelAdmin(principal.ObjectGrant{}), t, lockedDomainHandlers(t, ""), http.MethodGet, "")
	if status != http.StatusForbidden || got.FileName != nil {
		t.Errorf("a caller without channel_connection.read got %d %+v", status, got)
	}
}

func TestAPastedValueWithNoCodeIsRefusedOnItsField(t *testing.T) {
	writer := asChannelAdmin(principal.ObjectGrant{Read: true, Update: true})
	status, _, body := callDomain(writer, t, domainHandlers(t, ""), http.MethodPut, `{"value":"zalo"}`)
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, `"zalo_verifier_unreadable"`) || !strings.Contains(body, `"value"`) {
		t.Errorf("answered %d %s, want 422 zalo_verifier_unreadable on value", status, body)
	}
}

func TestABootSetCodeRefusesAnotherFromTheScreen(t *testing.T) {
	writer := asChannelAdmin(principal.ObjectGrant{Read: true, Update: true})
	status, _, body := callDomain(writer, t, lockedDomainHandlers(t, ""), http.MethodPut, `{"value":"zalo_verifierAnotherCode123.html"}`)
	if status != http.StatusConflict || !strings.Contains(body, "setting_locked_by_boot_source") {
		t.Errorf("answered %d %s, want the lock's 409", status, body)
	}
}

func TestABootSetCodeRefusesUnreadableTextAsLocked(t *testing.T) {
	writer := asChannelAdmin(principal.ObjectGrant{Read: true, Update: true})
	status, _, body := callDomain(writer, t, lockedDomainHandlers(t, ""), http.MethodPut, `{"value":"zalo"}`)
	if status != http.StatusConflict || !strings.Contains(body, "setting_locked_by_boot_source") {
		t.Errorf("answered %d %s, want the lock's 409 before the value is read", status, body)
	}
}

func TestSavingTheCodeNeedsTheUpdateRight(t *testing.T) {
	reader := asChannelAdmin(principal.ObjectGrant{Read: true})
	for _, value := range []string{"zalo_verifierAnotherCode123.html", "zalo"} {
		status, _, _ := callDomain(reader, t, domainHandlers(t, ""), http.MethodPut, `{"value":"`+value+`"}`)
		if status != http.StatusForbidden {
			t.Errorf("a reader without channel_connection.update saving %q got %d, want 403", value, status)
		}
	}
}

func TestAnAgentCannotSaveTheCode(t *testing.T) {
	agent := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:helper",
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{
			channelConnectionObject: {Read: true, Update: true},
		}},
	})
	status, _, body := callDomain(agent, t, domainHandlers(t, ""), http.MethodPut, `{"value":"zalo"}`)
	if status != http.StatusForbidden {
		t.Errorf("an agent with the update grant got %d %s, want the human-only 403", status, body)
	}
}

func TestARoleWithNoStoredSettingsServesNoCode(t *testing.T) {
	status, _, _ := callDomain(asChannelAdmin(principal.ObjectGrant{Read: true, Update: true}), t, ChannelHandlers{}, http.MethodPut, `{"value":""}`)
	if status != http.StatusServiceUnavailable {
		t.Errorf("a save answered %d, want 503", status)
	}
	status, _, _ = callDomain(asChannelAdmin(principal.ObjectGrant{Read: true}), t, ChannelHandlers{}, http.MethodGet, "")
	if status != http.StatusServiceUnavailable {
		t.Errorf("answered %d, want 503", status)
	}
}

func TestABodyWithoutTheValueIsRefusedOnItsField(t *testing.T) {
	writer := asChannelAdmin(principal.ObjectGrant{Read: true, Update: true})
	for _, sent := range []string{`{}`, `{"value":null}`} {
		status, _, body := callDomain(writer, t, domainHandlers(t, ""), http.MethodPut, sent)
		if status != http.StatusUnprocessableEntity || !strings.Contains(body, `"required"`) || !strings.Contains(body, `"value"`) {
			t.Errorf("%s answered %d %s, want 422 required on value", sent, status, body)
		}
	}
}

func TestABootSetCodeRefusesABodyWithoutTheValueAsLocked(t *testing.T) {
	writer := asChannelAdmin(principal.ObjectGrant{Read: true, Update: true})
	status, _, body := callDomain(writer, t, lockedDomainHandlers(t, ""), http.MethodPut, `{}`)
	if status != http.StatusConflict || !strings.Contains(body, "setting_locked_by_boot_source") {
		t.Errorf("answered %d %s, want the lock's 409", status, body)
	}
}
