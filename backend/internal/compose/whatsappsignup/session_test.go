// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsappsignup

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const ttl = 10 * time.Minute

// signupFixture is a session at a fixed instant, for one company and one Meta app.
type signupFixture struct {
	session *Session
	now     time.Time
	company ids.UUID
	app     whatsapp.SignupApp
	appErr  error
}

func newSignupFixture() *signupFixture {
	f := &signupFixture{
		now: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), company: ids.NewV7(),
		app: whatsapp.SignupApp{ID: "meta-app", Secret: "s", ConfigID: "cfg"},
	}
	session, err := New([]byte(strings.Repeat("k", 32)), ttl, func() time.Time { return f.now },
		func(context.Context) (ids.UUID, error) { return f.company, nil },
		func(context.Context) (whatsapp.SignupApp, error) { return f.app, f.appErr })
	if err != nil {
		panic(err)
	}
	f.session = session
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
	if err := f.session.Hold(as(user), rec, user, f.app.ID, grant); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("hold set %d cookies, want 1", len(cookies))
	}
	return cookies[0]
}

func (f *signupFixture) pending(user ids.UUID, cookie *http.Cookie) (capture.WhatsAppGrant, error) {
	req := httptest.NewRequest(http.MethodGet, Path+"/numbers", nil).WithContext(as(user))
	req.AddCookie(cookie)
	_, grant, err := f.session.Pending(req)
	return grant, err
}

func TestAHeldSignupIsSealedAndOnlyItsAdminReadsIt(t *testing.T) {
	f := newSignupFixture()
	admin := ids.NewV7()
	cookie := f.held(t, admin)
	if strings.Contains(cookie.Value, "biz-token") || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != Path {
		t.Errorf("cookie %+v: want the token sealed, HttpOnly, Secure, SameSite=Strict and scoped to the signup routes", cookie)
	}
	if grant, err := f.pending(admin, cookie); err != nil || grant.Token != "biz-token" {
		t.Fatalf("the admin's own pending signup = %+v, %v", grant, err)
	}

	sealed, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	sealed[len(sealed)-1] ^= 0xff
	tampered := *cookie
	tampered.Value = base64.RawURLEncoding.EncodeToString(sealed)
	cases := map[string]func() (capture.WhatsAppGrant, error){
		"another user":    func() (capture.WhatsAppGrant, error) { return f.pending(ids.NewV7(), cookie) },
		"a changed value": func() (capture.WhatsAppGrant, error) { return f.pending(admin, &tampered) },
		"after it expired": func() (capture.WhatsAppGrant, error) {
			f.now = f.now.Add(ttl + time.Second)
			defer func() { f.now = f.now.Add(-ttl - time.Second) }()
			return f.pending(admin, cookie)
		},
		"another company": func() (capture.WhatsAppGrant, error) {
			kept := f.company
			f.company = ids.NewV7()
			defer func() { f.company = kept }()
			return f.pending(admin, cookie)
		},
		"a removed Meta app": func() (capture.WhatsAppGrant, error) {
			f.appErr = ErrNoApp
			defer func() { f.appErr = nil }()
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

// An app lookup that fails says so, because the held login is still good and
// a retry may read it.
func TestAPendingSignupWhoseAppCannotBeReadIsNotExpired(t *testing.T) {
	f := newSignupFixture()
	admin := ids.NewV7()
	cookie := f.held(t, admin)
	outage := errors.New("credential store unreachable")
	f.appErr = outage
	if _, err := f.pending(admin, cookie); !errors.Is(err, outage) {
		t.Errorf("got %v, want the lookup failure passed on", err)
	}
}

func TestClearEndsThePendingSignup(t *testing.T) {
	f := newSignupFixture()
	rec := httptest.NewRecorder()
	f.session.Clear(rec)
	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != cookieName || cleared[0].MaxAge >= 0 || cleared[0].Path != Path {
		t.Errorf("clear set %+v, want the signup cookie removed on its own path", cleared)
	}
}
