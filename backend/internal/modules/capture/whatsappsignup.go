// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// WhatsApp Embedded Signup. The admin logs in to Meta with the installation's
// shared Meta app and picks a business and number there. Margince trades the
// code for the business's token, then connects a number the token may manage.
// The connection comes first, because Meta checks this installation's webhook
// address with the connection's verify token when the app subscribes. A failed
// step on Meta's side removes the connection again.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WhatsAppGrant is what a finished Embedded Signup gave: the business's token,
// the WhatsApp Business Accounts it may manage, and when Meta ends the token.
type WhatsAppGrant struct {
	Token     string     `json:"token"`
	Accounts  []string   `json:"accounts"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// Coexistence says the number stays in use in the WhatsApp Business app,
	// so it is not registered again.
	Coexistence bool `json:"coexistence,omitempty"`
}

// WhatsAppSignupKind is the kind of number an Embedded Signup connected.
type WhatsAppSignupKind string

const (
	// SignupKindCoexistence is a number that stays in the WhatsApp Business app.
	SignupKindCoexistence WhatsAppSignupKind = "coexistence"
	// SignupKindCloudAPI is a number on the Cloud API alone.
	SignupKindCloudAPI WhatsAppSignupKind = "cloud_api"
)

// kind is the kind of number the admin chose to connect with the grant.
func (g WhatsAppGrant) kind() *WhatsAppSignupKind {
	kind := SignupKindCloudAPI
	if g.Coexistence {
		kind = SignupKindCoexistence
	}
	return &kind
}

// WhatsAppSignupNumber is one number the grant reaches, with its account and,
// when the number is connected already, its connection and whether a connect
// renews it.
type WhatsAppSignupNumber struct {
	WABAID     string
	Number     whatsapp.PhoneNumber
	Connection *ids.UUID
	Renewal    WhatsAppRenewal
}

// WhatsAppSignupRequest is the number the admin picked and who reads it.
type WhatsAppSignupRequest struct {
	WABAID, PhoneNumberID string
	ReaderTeam            ids.UUID
	// RenewsConnection is the connection the picker listed for the number, or
	// zero for a number it listed as not connected.
	RenewsConnection ids.UUID
}

// registrationPINRange makes a PIN of six digits, as Meta's two-step
// verification requires.
var registrationPINRange = big.NewInt(1_000_000)

// cloudAPIPlatform is Meta's platform_type of a number registered for the
// Cloud API.
const cloudAPIPlatform = "CLOUD_API"

// signupUndoTimeout bounds the disconnect of a failed signup.
const signupUndoTimeout = 30 * time.Second

// ExchangeWhatsAppSignup trades the login dialog's code for the business's
// token and reads the accounts it may manage. A token with no account is
// refused, because no number could be connected with it.
func (s *ChannelStore) ExchangeWhatsAppSignup(ctx context.Context, app whatsapp.SignupApp, code, redirectURI string, coexistence bool) (WhatsAppGrant, error) {
	if err := s.readyToSubscribe(ctx, principal.ActionCreate); err != nil {
		return WhatsAppGrant{}, err
	}
	token, err := s.whatsappGraph.ExchangeCode(ctx, app, code, redirectURI)
	if err != nil {
		return WhatsAppGrant{}, setupFailure(err)
	}
	granted, err := s.whatsappGraph.GrantedAccounts(ctx, app, token)
	if err != nil {
		return WhatsAppGrant{}, setupFailure(err)
	}
	if len(granted.Accounts) == 0 {
		return WhatsAppGrant{}, &WhatsAppSetupError{Code: SetupPermissionMissing}
	}
	return WhatsAppGrant{Token: token, Accounts: granted.Accounts, ExpiresAt: granted.ExpiresAt, Coexistence: coexistence}, nil
}

// WhatsAppSignupNumbers lists the numbers of every account the grant reaches.
func (s *ChannelStore) WhatsAppSignupNumbers(ctx context.Context, app whatsapp.SignupApp, grant WhatsAppGrant) ([]WhatsAppSignupNumber, error) {
	if err := s.readyForWhatsAppSetup(ctx, principal.ActionCreate); err != nil {
		return nil, err
	}
	var out []WhatsAppSignupNumber
	var phoneIDs []string
	for _, account := range grant.Accounts {
		numbers, err := s.whatsappGraph.PhoneNumbers(ctx, whatsapp.Caller{Token: grant.Token, AppSecret: app.Secret}, account)
		if err != nil {
			return nil, setupFailure(err)
		}
		for _, n := range numbers {
			out = append(out, WhatsAppSignupNumber{WABAID: account, Number: n})
			phoneIDs = append(phoneIDs, n.ID)
		}
	}
	live, err := s.liveChatAccounts(ctx, whatsapp.Provider, phoneIDs...)
	if err != nil {
		return nil, err
	}
	for i := range out {
		id, ok := live[out[i].Number.ID]
		if !ok {
			continue
		}
		renewal, err := s.whatsappRenewal(ctx, id, app)
		if errors.Is(err, apperrors.ErrNotFound) {
			continue // disconnected since the live read, so it connects anew
		}
		if err != nil {
			return nil, err
		}
		out[i].Connection, out[i].Renewal = &id, renewal
	}
	return out, nil
}

// ConnectWhatsAppSignup connects a number the grant reaches, with the token and
// the app's secret sealed. Then it subscribes the app with webhookURL as the
// account's callback address. A number not yet on the Cloud API is registered
// with a new PIN that is used for that call only and kept nowhere. A failed
// step on Meta's side disconnects the number again, so a retry starts from
// nothing.
func (s *ChannelStore) ConnectWhatsAppSignup(ctx context.Context, app whatsapp.SignupApp, grant WhatsAppGrant, req WhatsAppSignupRequest, webhookURL string) (WhatsAppConnection, string, WhatsAppSetup, error) {
	if err := s.readyToSubscribe(ctx, principal.ActionCreate); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if webhookURL == "" {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, ErrChannelWiringIncomplete
	}
	if !slices.Contains(grant.Accounts, req.WABAID) {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupAccountNotReadable}
	}
	caller := whatsapp.Caller{Token: grant.Token, AppSecret: app.Secret}
	numbers, err := s.whatsappGraph.PhoneNumbers(ctx, caller, req.WABAID)
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, setupFailure(err)
	}
	at := slices.IndexFunc(numbers, func(n whatsapp.PhoneNumber) bool { return n.ID == req.PhoneNumberID })
	if at < 0 {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupNumberNotInAccount}
	}
	connect := ConnectWhatsAppRequest{
		WABAID: req.WABAID, PhoneNumberID: req.PhoneNumberID, DisplayPhone: numbers[at].DisplayPhoneNumber,
		AccessToken: grant.Token, AppSecret: app.Secret, TokenExpiresAt: grant.ExpiresAt, AppID: app.ID, SignupKind: grant.kind(), ReaderTeam: req.ReaderTeam,
	}
	live, err := s.liveChatAccounts(ctx, whatsapp.Provider, req.PhoneNumberID)
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	id, connected := live[req.PhoneNumberID]
	if id != req.RenewsConnection {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupSelectionChanged}
	}
	if connected {
		return s.renewWhatsAppSignup(ctx, app, id, connect, numbers[at], webhookURL)
	}
	if err := s.refuseBeforeMeta(ctx, connect); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if err := s.refuseAccountReceivedElsewhere(ctx, caller, app, req.WABAID, webhookURL); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	pin, err := registrationPIN(grant, numbers[at])
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	conn, verifyToken, err := s.ConnectWhatsApp(ctx, connect)
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if err := s.finishWhatsAppSignup(ctx, caller, app.ID, connect, whatsapp.Webhook{CallbackURL: webhookURL, VerifyToken: verifyToken}, pin); err != nil {
		s.undoWhatsAppSignup(ctx, conn.ID)
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	setup := WhatsAppSetup{Number: numbers[at], SubscribedNow: true, Platform: numberPlatform(numbers[at])}
	if pin != "" {
		// Meta listed the number before this signup registered it.
		setup.Platform = PlatformCloudAPI
	}
	return conn, verifyToken, setup, nil
}

// renewWhatsAppSignup gives a connected number the signup's token in place of
// its own, so the connection, its seat, its readers and what it filed stay.
// Meta is asked first, so a refusal leaves the number on its old token. A
// renewal never registers the number: it is on the Cloud API already.
func (s *ChannelStore) renewWhatsAppSignup(ctx context.Context, app whatsapp.SignupApp, id ids.UUID, req ConnectWhatsAppRequest,
	number whatsapp.PhoneNumber, webhookURL string,
) (WhatsAppConnection, string, WhatsAppSetup, error) {
	// A renewal changes the connection, so it needs Update before Meta is asked.
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	current, events, hook, err := s.whatsappHook(ctx, id, webhookURL)
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if current.WABAID != req.WABAID {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupNumberNotInAccount}
	}
	renews := func(conn WhatsAppConnection, stored whatsappSecrets) error {
		return whatsappRenewalOf(conn, stored, app).refusal()
	}
	if err := renews(current, events); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	caller := whatsapp.Caller{Token: req.AccessToken, AppSecret: app.Secret}
	if err := s.refuseAccountReceivedElsewhere(ctx, caller, app, req.WABAID, webhookURL); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if err := s.finishWhatsAppSignup(ctx, caller, app.ID, req, *hook, ""); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	// Replace credentials may have made the number one entered by hand since.
	conn, err := s.rotateWhatsAppCredentials(ctx, id, whatsappRotation{
		AccessToken: req.AccessToken, AppSecret: app.Secret, AppID: app.ID, ExpiresAt: req.TokenExpiresAt, SignupKind: req.SignupKind,
	}, renews)
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	return conn, events.VerifyToken, WhatsAppSetup{Number: number, SubscribedNow: true, Platform: numberPlatform(number), Renewed: true}, nil
}

// refuseAccountReceivedElsewhere refuses a signup for an account whose events
// another address already receives. Meta keeps one override per account, so
// a second installation's signup would take every number of the account from
// the first. A subscription with no override sends the events to the shared
// app's own callback, which may be another installation's.
func (s *ChannelStore) refuseAccountReceivedElsewhere(ctx context.Context, caller whatsapp.Caller, app whatsapp.SignupApp, wabaID, webhookURL string) error {
	current, subscribed, err := s.whatsappGraph.AccountCallback(ctx, caller, wabaID, app.ID)
	if err == nil && subscribed && current == "" {
		current, err = s.whatsappGraph.AppCallback(ctx, app)
	}
	if err != nil {
		return setupFailure(err)
	}
	if receivedElsewhere(current, webhookURL) {
		return &WhatsAppSetupError{Code: SetupAccountReceivedElsewhere}
	}
	return nil
}

// receivedElsewhere reports whether an account's events go to an address set
// and not this installation's webhookURL.
func receivedElsewhere(callback, webhookURL string) bool {
	return callback != "" && callback != webhookURL
}

// undoWhatsAppSignup disconnects a number whose signup failed after it was
// written. It runs apart from the request's cancellation, because a browser
// that left mid-signup must not leave a half-set-up number connected.
func (s *ChannelStore) undoWhatsAppSignup(ctx context.Context, id ids.UUID) {
	undoCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), signupUndoTimeout)
	defer cancel()
	if err := s.DisconnectWhatsApp(undoCtx, id); err != nil {
		s.log.ErrorContext(undoCtx, "capture: removing a whatsapp number whose signup failed", "connection", id, "err", err)
	}
}

// finishWhatsAppSignup makes the subscription with this installation's webhook
// address, confirms it, and registers the number with pin when pin is set.
func (s *ChannelStore) finishWhatsAppSignup(ctx context.Context, caller whatsapp.Caller, appID string, req ConnectWhatsAppRequest, hook whatsapp.Webhook, pin string) error {
	if err := s.whatsappGraph.SubscribeAppTo(ctx, caller, req.WABAID, hook); err != nil {
		return setupFailure(err)
	}
	subscribed, err := s.whatsappGraph.SubscribedApps(ctx, caller, req.WABAID)
	if err != nil {
		return setupFailure(err)
	}
	if !slices.Contains(subscribed, appID) {
		return &WhatsAppSetupError{Code: SetupSubscriptionUnconfirmed}
	}
	if pin == "" {
		return nil
	}
	if err := s.whatsappGraph.RegisterNumber(ctx, caller, req.PhoneNumberID, pin); err != nil {
		return setupFailure(err)
	}
	return nil
}

// registrationPIN makes the PIN a number is registered with, or none when
// Margince does not register it. A Coexistence number stays in the WhatsApp
// Business app. A number Meta lists on the Cloud API is registered already,
// maybe with a PIN Margince never kept.
func registrationPIN(grant WhatsAppGrant, number whatsapp.PhoneNumber) (string, error) {
	if grant.Coexistence || number.PlatformType == cloudAPIPlatform {
		return "", nil
	}
	return newRegistrationPIN()
}

func newRegistrationPIN() (string, error) {
	n, err := rand.Int(rand.Reader, registrationPINRange)
	if err != nil {
		return "", fmt.Errorf("capture: making a registration PIN: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
