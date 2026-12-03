// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package whatsappsignup holds a finished WhatsApp Embedded Signup login until
// the admin picks a number. The business's token rides in a cookie sealed with
// a key derived from the connector state key. Nothing is written to the
// database before the pick.
package whatsappsignup

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	// Path scopes the signup's cookies to its routes.
	Path = "/v1/channel-connections/whatsapp/signup"
	// cookieName holds the pending grant. SameSite=Strict, so only the app's
	// own requests carry it.
	cookieName = "whatsapp_signup"
	// label derives the cookie's key from the state key and binds the sealed
	// value to this use.
	label = "margince whatsapp signup grant"
	// keyBytes is the AES-256 key the label derives.
	keyBytes = 32
)

// ErrNoApp is an installation without a Meta app that names an Embedded Signup
// configuration. The app lookup answers it, and a held login then has expired.
var ErrNoApp = errors.New("whatsappsignup: no Meta app with an Embedded Signup configuration is stored")

// Session keeps a finished login in a sealed cookie. The cookie names the
// admin, the company, the Meta app and an expiry, and each is checked before
// the grant is used.
type Session struct {
	key     []byte
	ttl     time.Duration
	now     func() time.Time
	company func(context.Context) (ids.UUID, error)
	app     func(context.Context) (whatsapp.SignupApp, error)
}

// New derives the cookie key from stateKey. A login is held for ttl.
func New(stateKey []byte, ttl time.Duration, now func() time.Time,
	company func(context.Context) (ids.UUID, error), app func(context.Context) (whatsapp.SignupApp, error),
) (*Session, error) {
	key, err := hkdf.Key(sha256.New, stateKey, nil, label, keyBytes)
	if err != nil {
		return nil, fmt.Errorf("whatsappsignup: deriving the cookie key: %w", err)
	}
	return &Session{key: key, ttl: ttl, now: now, company: company, app: app}, nil
}

type pending struct {
	User    ids.UUID              `json:"user"`
	Company ids.UUID              `json:"company"`
	App     string                `json:"app"`
	Exp     int64                 `json:"exp"`
	Grant   capture.WhatsAppGrant `json:"grant"`
}

// Hold seals grant for user into the cookie.
func (s *Session) Hold(ctx context.Context, w http.ResponseWriter, user ids.UUID, app string, grant capture.WhatsAppGrant) error {
	company, err := s.company(ctx)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(pending{ // #nosec G117 -- sealed before it leaves the server.
		User: user, Company: company, App: app, Exp: s.now().Add(s.ttl).Unix(), Grant: grant,
	})
	if err != nil {
		return fmt.Errorf("whatsappsignup: encoding the pending signup: %w", err)
	}
	sealed, err := keyvault.SealWithKey(s.key, []byte(label), plain)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: base64.RawURLEncoding.EncodeToString(sealed), Path: Path,
		MaxAge: int(s.ttl / time.Second), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
	return nil
}

// Pending opens the cookie and checks it belongs to the signed-in admin of
// this company, is unexpired, and names the Meta app still in use.
func (s *Session) Pending(r *http.Request) (whatsapp.SignupApp, capture.WhatsAppGrant, error) {
	ctx := r.Context()
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	held, ok := s.open(cookie.Value)
	actor, signedIn := principal.Actor(ctx)
	if !ok || !signedIn || actor.UserID != held.User || s.now().Unix() > held.Exp {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	company, err := s.company(ctx)
	if err != nil {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, err
	}
	if company != held.Company {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	app, err := s.app(ctx)
	if errors.Is(err, ErrNoApp) || err == nil && app.ID != held.App {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	if err != nil {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, err
	}
	return app, held.Grant, nil
}

func (s *Session) open(value string) (pending, bool) {
	sealed, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return pending{}, false
	}
	plain, err := keyvault.OpenWithKey(s.key, []byte(label), sealed)
	if err != nil {
		return pending{}, false
	}
	var held pending
	if err := json.Unmarshal(plain, &held); err != nil {
		return pending{}, false
	}
	return held, true
}

// Clear removes the cookie with the attributes it was set with.
func (s *Session) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Path: Path, MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}
