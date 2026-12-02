// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// signupFixture is a session at a fixed instant, for one company and one Meta app.
type signupFixture struct {
	session *whatsappSignupSession
	now     time.Time
	company ids.UUID
	app     whatsapp.SignupApp
}

func newSignupFixture() *signupFixture {
	f := &signupFixture{
		now: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), company: ids.NewV7(),
		app: whatsapp.SignupApp{ID: "meta-app", Secret: "s", ConfigID: "cfg"},
	}
	f.session = &whatsappSignupSession{
		key:     []byte(strings.Repeat("k", 32)),
		now:     func() time.Time { return f.now },
		company: func(context.Context) (ids.UUID, error) { return f.company, nil },
		app:     func(context.Context) (whatsapp.SignupApp, error) { return f.app, nil },
	}
	return f
}

func as(user ids.UUID) context.Context {
	return principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, UserID: user})
}

// held runs hold for user and answers the cookie it set.
func (f *signupFixture) held(t *testing.T, user ids.UUID) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	grant := capture.WhatsAppGrant{Token: "biz-token", Accounts: []string{"w1"}}
	if err := f.session.hold(as(user), rec, user, f.app.ID, grant); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("hold set %d cookies, want 1", len(cookies))
	}
	return cookies[0]
}

func (f *signupFixture) pending(user ids.UUID, cookie *http.Cookie) (capture.WhatsAppGrant, error) {
	req := httptest.NewRequest(http.MethodGet, whatsappSignupPath+"/numbers", nil).WithContext(as(user))
	req.AddCookie(cookie)
	_, grant, err := f.session.Pending(req)
	return grant, err
}

func TestAHeldSignupIsSealedAndOnlyItsAdminReadsIt(t *testing.T) {
	f := newSignupFixture()
	admin := ids.NewV7()
	cookie := f.held(t, admin)
	if strings.Contains(cookie.Value, "biz-token") || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != whatsappSignupPath {
		t.Errorf("cookie %+v: want the token sealed, HttpOnly, Secure, SameSite=Strict and scoped to the signup routes", cookie)
	}
	if grant, err := f.pending(admin, cookie); err != nil || grant.Token != "biz-token" {
		t.Fatalf("the admin's own pending signup = %+v, %v", grant, err)
	}

	tampered := *cookie
	tampered.Value = cookie.Value[:len(cookie.Value)-2] + "AA"
	cases := map[string]func() (capture.WhatsAppGrant, error){
		"another user":    func() (capture.WhatsAppGrant, error) { return f.pending(ids.NewV7(), cookie) },
		"a changed value": func() (capture.WhatsAppGrant, error) { return f.pending(admin, &tampered) },
		"after it expired": func() (capture.WhatsAppGrant, error) {
			f.now = f.now.Add(connectStateTTL + time.Second)
			defer func() { f.now = f.now.Add(-connectStateTTL - time.Second) }()
			return f.pending(admin, cookie)
		},
		"another company": func() (capture.WhatsAppGrant, error) {
			kept := f.company
			f.company = ids.NewV7()
			defer func() { f.company = kept }()
			return f.pending(admin, cookie)
		},
		"a replaced Meta app": func() (capture.WhatsAppGrant, error) {
			kept := f.app
			f.app.ID = "another-app"
			defer func() { f.app = kept }()
			return f.pending(admin, cookie)
		},
	}
	for name, read := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := read(); !errors.Is(err, capture.ErrWhatsAppSignupExpired) {
				t.Errorf("got %v, want the signup treated as expired", err)
			}
		})
	}
}

func TestClearEndsThePendingSignup(t *testing.T) {
	f := newSignupFixture()
	rec := httptest.NewRecorder()
	f.session.Clear(rec)
	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != whatsappSignupCookie || cleared[0].MaxAge >= 0 || cleared[0].Path != whatsappSignupPath {
		t.Errorf("clear set %+v, want the signup cookie removed on its own path", cleared)
	}
}

func TestTheSignupDialogCarriesTheConfigurationAndTheSignedState(t *testing.T) {
	app := whatsapp.SignupApp{ID: "meta-app", Secret: "never-sent", ConfigID: "cfg-1"}
	for _, coexistence := range []bool{false, true} {
		dialog, err := url.Parse(whatsapp.DialogURL(app, "https://crm.example/cb", "signed.state", coexistence))
		if err != nil {
			t.Fatal(err)
		}
		q := dialog.Query()
		if q.Get("client_id") != "meta-app" || q.Get("config_id") != "cfg-1" || q.Get("state") != "signed.state" ||
			q.Get("redirect_uri") != "https://crm.example/cb" || q.Get("response_type") != "code" {
			t.Errorf("dialog query %v lacks the app, configuration, state or redirect", q)
		}
		if strings.Contains(dialog.String(), "never-sent") {
			t.Error("the dialog address carries the app secret")
		}
		if got := strings.Contains(q.Get("extras"), "whatsapp_business_app_onboarding"); got != coexistence {
			t.Errorf("coexistence %v: extras %s", coexistence, q.Get("extras"))
		}
	}
}

func TestASignupStateKeepsItsKindAndRefusesAnotherFlow(t *testing.T) {
	signer := newStateSigner([]byte(strings.Repeat("s", 32)))
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	signed := signer.sign(connectState{User: ids.NewV7(), Provider: whatsappSignupProvider, Nonce: "n", Coexistence: true}, now.Add(connectStateTTL))
	st, err := signer.verify(signed, now)
	if err != nil || st.Provider != whatsappSignupProvider || !st.Coexistence {
		t.Fatalf("verify = %+v, %v; want the signup state with its coexistence choice", st, err)
	}
	if _, err := signer.verify(signed, now.Add(connectStateTTL+time.Minute)); err == nil {
		t.Error("an expired signup state verified")
	}
}
