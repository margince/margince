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
	"fmt"
	"math/big"
	"slices"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WhatsAppGrant is what a finished Embedded Signup gave: the business's token
// and the WhatsApp Business Accounts it may manage.
type WhatsAppGrant struct {
	Token    string   `json:"token"`
	Accounts []string `json:"accounts"`
	// Coexistence says the number stays in use in the WhatsApp Business app,
	// so it is not registered again.
	Coexistence bool `json:"coexistence,omitempty"`
}

// WhatsAppSignupNumber is one number the grant reaches, with its account.
type WhatsAppSignupNumber struct {
	WABAID string
	Number whatsapp.PhoneNumber
}

// WhatsAppSignupRequest is the number the admin picked and who reads it.
type WhatsAppSignupRequest struct {
	WABAID, PhoneNumberID string
	ReaderTeam            ids.UUID
}

// registrationPINRange makes a PIN of six digits, as Meta's two-step
// verification requires.
var registrationPINRange = big.NewInt(1_000_000)

// ExchangeWhatsAppSignup trades the login dialog's code for the business's
// token and reads the accounts it may manage. A token with no account is
// refused, because no number could be connected with it.
func (s *ChannelStore) ExchangeWhatsAppSignup(ctx context.Context, app whatsapp.SignupApp, code, redirectURI string, coexistence bool) (WhatsAppGrant, error) {
	if err := s.readyForWhatsAppSetup(ctx, principal.ActionCreate); err != nil {
		return WhatsAppGrant{}, err
	}
	token, err := s.whatsappGraph.ExchangeCode(ctx, app, code, redirectURI)
	if err != nil {
		return WhatsAppGrant{}, setupFailure(err)
	}
	accounts, err := s.whatsappGraph.GrantedAccounts(ctx, app, token)
	if err != nil {
		return WhatsAppGrant{}, setupFailure(err)
	}
	if len(accounts) == 0 {
		return WhatsAppGrant{}, &WhatsAppSetupError{Code: SetupPermissionMissing}
	}
	return WhatsAppGrant{Token: token, Accounts: accounts, Coexistence: coexistence}, nil
}

// WhatsAppSignupNumbers lists the numbers of every account the grant reaches.
func (s *ChannelStore) WhatsAppSignupNumbers(ctx context.Context, app whatsapp.SignupApp, grant WhatsAppGrant) ([]WhatsAppSignupNumber, error) {
	if err := s.readyForWhatsAppSetup(ctx, principal.ActionCreate); err != nil {
		return nil, err
	}
	var out []WhatsAppSignupNumber
	for _, account := range grant.Accounts {
		numbers, err := s.whatsappGraph.PhoneNumbers(ctx, whatsapp.Caller{Token: grant.Token, AppSecret: app.Secret}, account)
		if err != nil {
			return nil, setupFailure(err)
		}
		for _, n := range numbers {
			out = append(out, WhatsAppSignupNumber{WABAID: account, Number: n})
		}
	}
	return out, nil
}

// ConnectWhatsAppSignup connects a number the grant reaches. It seals the
// token, the app's secret and a new registration PIN with the connection, then
// subscribes the app with webhookURL as the account's callback address and
// registers the number with the PIN. A failed step on Meta's side disconnects
// the number again, so a retry starts from nothing.
func (s *ChannelStore) ConnectWhatsAppSignup(ctx context.Context, app whatsapp.SignupApp, grant WhatsAppGrant, req WhatsAppSignupRequest, webhookURL string) (WhatsAppConnection, string, WhatsAppSetup, error) {
	if err := s.readyForWhatsAppSetup(ctx, principal.ActionCreate); err != nil {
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
		AccessToken: grant.Token, AppSecret: app.Secret, ReaderTeam: req.ReaderTeam,
	}
	if err := s.refuseBeforeMeta(ctx, connect); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	pin, err := newRegistrationPIN()
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	conn, verifyToken, err := s.connectWhatsApp(ctx, connect, pin)
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if err := s.finishWhatsAppSignup(ctx, caller, app.ID, connect, grant.Coexistence, whatsapp.Webhook{CallbackURL: webhookURL, VerifyToken: verifyToken}, pin); err != nil {
		if undo := s.DisconnectWhatsApp(ctx, conn.ID); undo != nil {
			s.log.ErrorContext(ctx, "capture: removing a whatsapp number whose signup failed", "connection", conn.ID, "err", undo)
		}
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	return conn, verifyToken, WhatsAppSetup{Number: numbers[at], SubscribedNow: true}, nil
}

// finishWhatsAppSignup makes the subscription with this installation's webhook
// address, confirms it, and registers the number unless it stays in the
// WhatsApp Business app.
func (s *ChannelStore) finishWhatsAppSignup(ctx context.Context, caller whatsapp.Caller, appID string, req ConnectWhatsAppRequest, coexistence bool, hook whatsapp.Webhook, pin string) error {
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
	if coexistence {
		return nil
	}
	if err := s.whatsappGraph.RegisterNumber(ctx, caller, req.PhoneNumberID, pin); err != nil {
		return setupFailure(err)
	}
	return nil
}

func newRegistrationPIN() (string, error) {
	n, err := rand.Int(rand.Reader, registrationPINRange)
	if err != nil {
		return "", fmt.Errorf("capture: making a registration PIN: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
