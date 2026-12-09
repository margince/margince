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

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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

func zaloFile(code func(context.Context) (string, error), perMinute int) ZaloDomainFile {
	registry := ratelimit.NewRegistry()
	return zaloDomainFileOn(code, func(name string, kind ratelimit.Kind, _ int, span time.Duration) *ratelimit.Limiter {
		return registry.New(name, kind, perMinute, span)
	})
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

func TestEveryOtherRequestAnswersTheMuxsOwn404(t *testing.T) {
	read := 0
	counting := func(context.Context) (string, error) { read++; return zaloTestCode, nil }
	f := zaloFile(counting, 60)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/zalo_verifierAnotherCode123.html"},
		{http.MethodGet, "/favicon.ico"},
		{http.MethodGet, "/zalo_verifier" + zaloTestCode},
		{http.MethodGet, "/zalo_verifierabc.html"},
		{http.MethodPost, "/zalo_verifier" + zaloTestCode + ".html"},
	} {
		rec := serveFile(f, tc.method, tc.path)
		if rec.Code != http.StatusNotFound || rec.Body.String() != "404 page not found\n" {
			t.Errorf("%s %s answered %d %q, want the mux's own 404", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
	if read != 1 {
		t.Errorf("read the saved code %d times; only a well-formed file name may cost a read", read)
	}
}

func TestNoFileIsServedWhileNoCodeIsSaved(t *testing.T) {
	rec := serveFile(zaloFile(savedCode(""), 60), http.MethodGet, "/zalo_verifier"+zaloTestCode+".html")
	if rec.Code != http.StatusNotFound {
		t.Errorf("answered %d with no code saved, want 404", rec.Code)
	}
}

func TestAFailedReadIsNotAMissingFile(t *testing.T) {
	failing := func(context.Context) (string, error) { return "", errors.New("database down") }
	rec := serveFile(zaloFile(failing, 60), http.MethodGet, "/zalo_verifier"+zaloTestCode+".html")
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "database down") {
		t.Errorf("answered %d %q, want a 503 that does not quote the cause", rec.Code, rec.Body)
	}
}

func TestOneCallerIsHeldToItsShareOfReads(t *testing.T) {
	f := zaloFile(savedCode(zaloTestCode), 1)
	path := "/zalo_verifier" + zaloTestCode + ".html"
	if rec := serveFile(f, http.MethodGet, path); rec.Code != http.StatusOK {
		t.Fatalf("first call answered %d", rec.Code)
	}
	if rec := serveFile(f, http.MethodGet, path); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("second call answered %d with Retry-After %q, want 429 with a wait", rec.Code, rec.Header().Get("Retry-After"))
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
	cfg := configtest.MustLoadEnv(t, []config.Any{ZaloDomainVerifier}, "MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER="+zaloTestCode)
	locks := func(ctx context.Context, surface []config.Any) *[]crmcontracts.SettingLock {
		var out []crmcontracts.SettingLock
		for _, s := range surface {
			if origin, locked := cfg.Locked(ctx, s.Key()); locked {
				out = append(out, crmcontracts.SettingLock{Key: s.Key(), Origin: crmcontracts.SettingOrigin{Name: origin.Name}})
			}
		}
		return &out
	}
	return ChannelHandlers{webhookBaseURL: base}.WithZaloDomainSettings(ZaloDomainSettings{Config: cfg, Locks: locks})
}

func callDomain(ctx context.Context, t *testing.T, h ChannelHandlers, method, body string) (int, crmcontracts.ZaloDomainVerification, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(ctx, method, "/v1/channel-connections/zalo-oa/domain-verification", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if method == http.MethodPut {
		h.UpdateZaloDomainVerification(rec, r)
	} else {
		h.GetZaloDomainVerification(rec, r)
	}
	var out crmcontracts.ZaloDomainVerification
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
	status, _, body := callDomain(writer, t, lockedDomainHandlers(t, ""), http.MethodPut, `{"value":"zalo"}`)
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

func TestSavingTheCodeNeedsTheUpdateRight(t *testing.T) {
	reader := asChannelAdmin(principal.ObjectGrant{Read: true})
	status, _, _ := callDomain(reader, t, lockedDomainHandlers(t, ""), http.MethodPut, `{"value":"zalo_verifierAnotherCode123.html"}`)
	if status != http.StatusForbidden {
		t.Errorf("a reader without channel_connection.update got %d, want 403", status)
	}
}

func TestARoleWithNoStoredSettingsServesNoCode(t *testing.T) {
	status, _, _ := callDomain(asChannelAdmin(principal.ObjectGrant{Read: true}), t, ChannelHandlers{}, http.MethodGet, "")
	if status != http.StatusNotImplemented {
		t.Errorf("answered %d, want 501", status)
	}
}
