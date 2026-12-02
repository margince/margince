// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The admin's check of a WhatsApp number against Meta: the number is in the
// account the token reads, and the token's app is subscribed to that account's
// webhooks. Meta is called before anything is written, and a check of a live
// connection changes nothing on it, so a failed call leaves a working
// connection as it was.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// graphCodeNoObject is Meta's code for an object that does not exist or that
// the token may not read.
const graphCodeNoObject = 100

// WhatsAppSetup is what Meta confirmed about one number.
type WhatsAppSetup struct {
	Number whatsapp.PhoneNumber
	// SubscribedNow says this check made the subscription. False means the app
	// was already subscribed, as for a second number of the same account.
	SubscribedNow bool
}

// The codes of the setup steps Meta can refuse. writeWhatsAppSetupErr gives
// each its status and the admin's remedy.
const (
	SetupTokenRejected           = "whatsapp_token_rejected"
	SetupPermissionMissing       = "whatsapp_permission_missing"
	SetupAccountNotReadable      = "whatsapp_account_not_readable"
	SetupNumberNotInAccount      = "whatsapp_number_not_in_account"
	SetupSubscriptionUnconfirmed = "whatsapp_subscription_unconfirmed"
	SetupUnreachable             = "whatsapp_unreachable"
	SetupRefused                 = "whatsapp_setup_refused"
)

// WhatsAppSetupError is a setup step Meta refused. Code is one of the Setup
// codes; the cause stays in the log and never reaches the client.
type WhatsAppSetupError struct {
	Code  string
	cause error
}

func (e *WhatsAppSetupError) Error() string { return "capture: whatsapp setup: " + e.Code }

func (e *WhatsAppSetupError) Unwrap() error { return e.cause }

// setupFailure turns a Graph error into the step's code.
func setupFailure(err error) error {
	code := SetupRefused
	switch graph, isGraph := errors.AsType[*whatsapp.GraphError](err); {
	case errors.Is(err, whatsapp.ErrAuth):
		code = SetupTokenRejected
	case errors.Is(err, whatsapp.ErrPermission):
		code = SetupPermissionMissing
	case whatsapp.IsRetryable(err):
		code = SetupUnreachable
	case isGraph && graph.Code == graphCodeNoObject:
		code = SetupAccountNotReadable
	}
	return &WhatsAppSetupError{Code: code, cause: err}
}

// WithWhatsAppGraph returns a copy of the store that checks numbers through client.
func (s *ChannelStore) WithWhatsAppGraph(client *whatsapp.Client) *ChannelStore {
	next := *s
	next.whatsappGraph = client
	return &next
}

// LookupWhatsAppNumbers lists the numbers of the account that the token reads,
// so the admin picks one instead of typing its id.
func (s *ChannelStore) LookupWhatsAppNumbers(ctx context.Context, wabaID, token string) ([]whatsapp.PhoneNumber, error) {
	if err := s.readyForWhatsAppSetup(ctx, principal.ActionCreate); err != nil {
		return nil, err
	}
	if strings.TrimSpace(wabaID) == "" || strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("enter the WhatsApp Business Account id and the access token: %w", apperrors.ErrInvalidArgument)
	}
	numbers, err := s.whatsappGraph.PhoneNumbers(ctx, token, wabaID)
	if err != nil {
		return nil, setupFailure(err)
	}
	return numbers, nil
}

// VerifyAndConnectWhatsApp checks the number and the subscription with Meta,
// then connects the number as ConnectWhatsApp does. The display number is
// Meta's. A refusal leaves nothing written, and a retry finds a subscription
// the first attempt made and does not make it again.
func (s *ChannelStore) VerifyAndConnectWhatsApp(ctx context.Context, req ConnectWhatsAppRequest) (WhatsAppConnection, string, WhatsAppSetup, error) {
	if err := s.readyForWhatsAppSetup(ctx, principal.ActionCreate); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if strings.TrimSpace(req.WABAID) == "" || strings.TrimSpace(req.PhoneNumberID) == "" || strings.TrimSpace(req.AccessToken) == "" {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, fmt.Errorf("enter the account id, pick a number and enter the access token: %w", apperrors.ErrInvalidArgument)
	}
	setup, err := s.ensureWhatsAppSetup(ctx, req.AccessToken, req.WABAID, req.PhoneNumberID)
	if err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if setup.Number.DisplayPhoneNumber != "" {
		req.DisplayPhone = setup.Number.DisplayPhoneNumber
	}
	conn, verifyToken, err := s.ConnectWhatsApp(ctx, req)
	return conn, verifyToken, setup, err
}

// CheckWhatsAppSetup runs the same check for a live connection with its sealed
// token, and subscribes the app when the subscription is missing. The
// connection itself is not changed, whatever Meta answers.
func (s *ChannelStore) CheckWhatsAppSetup(ctx context.Context, id ids.UUID) (WhatsAppConnection, WhatsAppSetup, error) {
	if err := s.readyForWhatsAppSetup(ctx, principal.ActionUpdate); err != nil {
		return WhatsAppConnection{}, WhatsAppSetup{}, err
	}
	conn, token, err := s.unsealWhatsApp(ctx, id, whatsappAccessTokenRef)
	if err != nil {
		return WhatsAppConnection{}, WhatsAppSetup{}, err
	}
	setup, err := s.ensureWhatsAppSetup(ctx, string(token), conn.WABAID, conn.PhoneNumberID)
	return conn, setup, err
}

func (s *ChannelStore) readyForWhatsAppSetup(ctx context.Context, action principal.Action) error {
	if err := requireBusinessAdmin(ctx, action); err != nil {
		return err
	}
	if s.whatsappGraph == nil {
		return ErrChannelWiringIncomplete
	}
	return nil
}

// ensureWhatsAppSetup confirms the number is in the account, then that the
// token's app is subscribed to the account. The subscription is per account, so
// the second number of an account finds it in place.
func (s *ChannelStore) ensureWhatsAppSetup(ctx context.Context, token, wabaID, phoneID string) (WhatsAppSetup, error) {
	numbers, err := s.whatsappGraph.PhoneNumbers(ctx, token, wabaID)
	if err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	at := slices.IndexFunc(numbers, func(n whatsapp.PhoneNumber) bool { return n.ID == phoneID })
	if at < 0 {
		return WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupNumberNotInAccount}
	}
	setup := WhatsAppSetup{Number: numbers[at]}
	app, err := s.whatsappGraph.TokenApp(ctx, token)
	if err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	subscribed, err := s.whatsappGraph.SubscribedApps(ctx, token, wabaID)
	if err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	if slices.Contains(subscribed, app) {
		return setup, nil
	}
	if err := s.whatsappGraph.SubscribeApp(ctx, token, wabaID); err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	if subscribed, err = s.whatsappGraph.SubscribedApps(ctx, token, wabaID); err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	if !slices.Contains(subscribed, app) {
		return WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupSubscriptionUnconfirmed}
	}
	setup.SubscribedNow = true
	return setup, nil
}
