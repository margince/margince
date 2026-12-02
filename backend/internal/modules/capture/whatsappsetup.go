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
	"net/http"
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

// WhatsAppSetupError is a setup step Meta refused, with what the admin does
// about it. Code and Detail reach the client; the cause stays in the log.
type WhatsAppSetupError struct {
	Status int
	Code   string
	Detail string
	cause  error
}

func (e *WhatsAppSetupError) Error() string { return "capture: whatsapp setup: " + e.Code }

func (e *WhatsAppSetupError) Unwrap() error { return e.cause }

func setupRefusal(code, detail string, cause error) error {
	return &WhatsAppSetupError{Status: http.StatusUnprocessableEntity, Code: code, Detail: detail, cause: cause}
}

// setupFailure turns a Graph error into the step's answer.
func setupFailure(err error) error {
	var graph *whatsapp.GraphError
	switch {
	case errors.Is(err, whatsapp.ErrAuth):
		return setupRefusal("whatsapp_token_rejected",
			"Meta rejected the access token: it expired or was revoked. Create a new system-user token and try again.", err)
	case errors.Is(err, whatsapp.ErrPermission):
		return setupRefusal("whatsapp_permission_missing",
			"The access token lacks a permission for this account. Grant whatsapp_business_management and whatsapp_business_messaging for this WhatsApp Business Account, then try again.", err)
	case whatsapp.IsRetryable(err):
		return &WhatsAppSetupError{Status: http.StatusBadGateway, Code: "whatsapp_unreachable",
			Detail: "Meta could not be reached. Nothing was changed. Try again in a minute.", cause: err}
	case errors.As(err, &graph) && graph.Code == graphCodeNoObject:
		return setupRefusal("whatsapp_account_not_readable",
			"This access token cannot read that WhatsApp Business Account. Check the account id, and that the token belongs to the business that owns the account.", err)
	default:
		return setupRefusal("whatsapp_setup_refused",
			"Meta refused the setup request. Check the account id and the token's permissions, then try again.", err)
	}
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
		return WhatsAppSetup{}, setupRefusal("whatsapp_number_not_in_account",
			"That phone number is not in this WhatsApp Business Account for this token. Look up the numbers again and pick one from the list.", nil)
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
		return WhatsAppSetup{}, &WhatsAppSetupError{Status: http.StatusBadGateway, Code: "whatsapp_subscription_unconfirmed",
			Detail: "Meta accepted the subscription but does not list it yet. Nothing in Margince was changed. Try again in a minute."}
	}
	setup.SubscribedNow = true
	return setup, nil
}
