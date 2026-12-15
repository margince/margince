// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The admin's check of a WhatsApp number against Meta. The number must be in
// the account the token reads. The token's app must be subscribed to that
// account's webhooks. Meta is called before anything is written. A check of a
// live connection changes nothing on it, so a failed call leaves it working.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// graphCodeNoObject is Meta's code for an object that does not exist or that
// the token may not read.
const graphCodeNoObject = 100

// graphCodePINMismatch is Meta's code for a registration whose PIN is not the
// two-step PIN the number already has.
const graphCodePINMismatch = 133005

// WhatsAppSetup is what Meta confirmed about one number.
type WhatsAppSetup struct {
	Number whatsapp.PhoneNumber
	// SubscribedNow says this check made the subscription. False means the app
	// was already subscribed, as for a second number of the same account.
	SubscribedNow bool
	// Platform is one of the Platform values: where Meta lists the number.
	Platform string
	// Renewed says a signup gave a connected number its token, in place of
	// connecting the number anew.
	Renewed bool
	// app is the Meta app the token was issued for.
	app string
}

// The platforms the setup check names. A number on neither gets no messages
// here until it is registered for the Cloud API or onboarded with Coexistence.
const (
	PlatformCloudAPI    = "cloud_api"
	PlatformCoexistence = "coexistence"
	PlatformNeither     = "neither"
)

// numberPlatform reads the platform Meta lists the number on. A Coexistence
// number is on the Cloud API and in the WhatsApp Business app at once.
func numberPlatform(n whatsapp.PhoneNumber) string {
	switch {
	case n.PlatformType != cloudAPIPlatform:
		return PlatformNeither
	case n.IsOnBizApp:
		return PlatformCoexistence
	default:
		return PlatformCloudAPI
	}
}

// The codes of the setup steps Meta can refuse. writeWhatsAppSetupErr gives
// each its status and the admin's remedy.
const (
	//nolint:gosec // G101: an error code, not a credential
	SetupAppSecretMismatch       = "whatsapp_app_secret_mismatch"
	SetupTokenRejected           = "whatsapp_token_rejected"
	SetupPermissionMissing       = "whatsapp_permission_missing"
	SetupAccountNotReadable      = "whatsapp_account_not_readable"
	SetupNumberNotInAccount      = "whatsapp_number_not_in_account"
	SetupSubscriptionUnconfirmed = "whatsapp_subscription_unconfirmed"
	SetupUnreachable             = "whatsapp_unreachable"
	SetupRefused                 = "whatsapp_setup_refused"
	SetupTwoStepPINSet           = "whatsapp_two_step_pin_set"
	// SetupAccountReceivedElsewhere: another installation receives the account's events.
	SetupAccountReceivedElsewhere = "whatsapp_account_received_elsewhere"
	// SetupAccountTakenOver: a live account's events now go to another installation.
	SetupAccountTakenOver = "whatsapp_account_taken_over"
	// SetupEchoesOff: a Coexistence number whose app does not take the replies
	// typed in the WhatsApp Business app.
	SetupEchoesOff = "whatsapp_echoes_off"
	// SetupNumberOnOwnApp: Connect with Meta again picked a number a signup
	// through another Meta app connected, which only Replace credentials renews.
	SetupNumberOnOwnApp = "whatsapp_number_on_own_app"
	// SetupNumberEnteredByHand: Connect with Meta again picked a number whose
	// token was pasted; the signup's token would end it.
	SetupNumberEnteredByHand = "whatsapp_number_entered_by_hand"
	// SetupSelectionChanged: the number's connection is not the one the signup
	// picker listed, because another admin connected or disconnected it since.
	SetupSelectionChanged = "whatsapp_selection_changed"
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
	case isGraph && graph.Code == graphCodePINMismatch:
		code = SetupTwoStepPINSet
	case isGraph && graph.Code == graphCodeNoObject && strings.Contains(graph.Message, "appsecret_proof"):
		code = SetupAppSecretMismatch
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
	numbers, err := s.whatsappGraph.PhoneNumbers(ctx, whatsapp.Caller{Token: token}, wabaID)
	if err != nil {
		return nil, setupFailure(err)
	}
	return numbers, nil
}

// VerifyAndConnectWhatsApp checks the number, the token and app secret pair,
// and the subscription with Meta, then connects the number as ConnectWhatsApp
// does. The display number is Meta's. A refusal leaves nothing written in
// Margince, and a retry finds the subscription the first attempt made.
func (s *ChannelStore) VerifyAndConnectWhatsApp(ctx context.Context, req ConnectWhatsAppRequest) (WhatsAppConnection, string, WhatsAppSetup, error) {
	if err := s.readyToSubscribe(ctx, principal.ActionCreate); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	if err := s.refuseBeforeMeta(ctx, req); err != nil {
		return WhatsAppConnection{}, "", WhatsAppSetup{}, err
	}
	setup, err := s.ensureWhatsAppSetup(ctx, whatsapp.Caller{Token: req.AccessToken, AppSecret: req.AppSecret}, req.WABAID, req.PhoneNumberID, nil)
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
// token, and subscribes the app when the subscription is missing. The new
// subscription sends the account's events to webhookURL, checked with the
// connection's verify token. An account whose events go to another address
// was taken over by another installation's later signup, and is refused. Only
// Meta's verdict on the token changes the connection (recordWhatsAppTokenVerdict).
func (s *ChannelStore) CheckWhatsAppSetup(ctx context.Context, id ids.UUID, webhookURL string) (WhatsAppConnection, WhatsAppSetup, error) {
	if err := s.readyToSubscribe(ctx, principal.ActionUpdate); err != nil {
		return WhatsAppConnection{}, WhatsAppSetup{}, err
	}
	// Two checks of one number never overlap, and a check that lost its lease records nothing.
	// The lease keeps a pool slot through Meta's calls; on a two-connection pool a form that will not wait answers busy.
	var conn WhatsAppConnection
	var setup WhatsAppSetup
	held, err := s.db.WithWorkLease(ctx, "capture:whatsapp_check", id, slog.Default(), func(owned context.Context) error {
		var checkErr error
		conn, setup, checkErr = s.checkWhatsAppToken(owned, id, webhookURL)
		return checkErr
	})
	if err == nil && !held {
		err = apperrors.ErrConflict
	}
	if err != nil {
		return WhatsAppConnection{}, WhatsAppSetup{}, err
	}
	return conn, setup, nil
}

// whatsappVerdictWrite bounds the write of a token verdict once the request is gone.
const whatsappVerdictWrite = 5 * time.Second

// checkWhatsAppToken asks Meta with the sealed token and records its verdict.
func (s *ChannelStore) checkWhatsAppToken(ctx context.Context, id ids.UUID, webhookURL string) (WhatsAppConnection, WhatsAppSetup, error) {
	conn, token, version, err := s.unsealWhatsAppRef(ctx, id, whatsappAccessTokenRef)
	if err != nil {
		return WhatsAppConnection{}, WhatsAppSetup{}, err
	}
	setup, err := s.checkWhatsAppWith(ctx, id, conn, string(token), webhookURL)
	// Meta's verdict on the token holds even when the admin left before the check ended.
	verdictCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), whatsappVerdictWrite)
	defer cancel()
	status, verdictErr := s.recordWhatsAppTokenVerdict(verdictCtx, id, version, err)
	if verdictErr != nil && err == nil {
		return WhatsAppConnection{}, WhatsAppSetup{}, verdictErr
	}
	if verdictErr != nil {
		// Meta's refusal and its remedy still reach the admin; the unrecorded status is logged.
		slog.ErrorContext(ctx, "whatsapp token verdict not recorded", "connection", id, "err", verdictErr)
	}
	if err != nil {
		return WhatsAppConnection{}, WhatsAppSetup{}, err
	}
	if status != "" {
		conn.Status = status
	}
	return conn, setup, nil
}

func (s *ChannelStore) checkWhatsAppWith(ctx context.Context, id ids.UUID, conn WhatsAppConnection, token, webhookURL string) (WhatsAppSetup, error) {
	_, events, hook, err := s.whatsappHook(ctx, id, webhookURL)
	if err != nil {
		return WhatsAppSetup{}, err
	}
	caller := whatsapp.Caller{Token: token, AppSecret: events.AppSecret}
	setup, err := s.ensureWhatsAppSetup(ctx, caller, conn.WABAID, conn.PhoneNumberID, hook)
	if err == nil && hook != nil {
		if takenOver := s.refuseAccountTakenOver(ctx, caller, conn.WABAID, setup.app, webhookURL); takenOver != nil {
			err = &tokenAcceptedError{takenOver}
		}
	}
	if err == nil && setup.Platform == PlatformCoexistence {
		if echoesOff := s.refuseEchoesOff(ctx, whatsapp.SignupApp{ID: setup.app, Secret: events.AppSecret}); echoesOff != nil {
			err = &tokenAcceptedError{echoesOff}
		}
	}
	return setup, err
}

// refuseEchoesOff refuses a Coexistence number whose app does not take the
// replies staff type in the WhatsApp Business app. They would never reach
// History, and nothing else tells the admin so.
func (s *ChannelStore) refuseEchoesOff(ctx context.Context, app whatsapp.SignupApp) error {
	echoes, err := s.whatsappGraph.AppSendsEchoes(ctx, app)
	if errors.Is(err, whatsapp.ErrAuth) {
		// The read signs with the app's ID and secret, never the number's token.
		return &WhatsAppSetupError{Code: SetupAppSecretMismatch, cause: err}
	}
	if err != nil {
		return setupFailure(err)
	}
	if !echoes {
		return &WhatsAppSetupError{Code: SetupEchoesOff}
	}
	return nil
}

// refuseAccountTakenOver refuses a live account whose events Meta sends to
// another address. Two installations can pass the signup refusal in the same
// seconds, and the later subscription then replaces the earlier one's address.
func (s *ChannelStore) refuseAccountTakenOver(ctx context.Context, caller whatsapp.Caller, wabaID, appID, webhookURL string) error {
	current, _, err := s.whatsappGraph.AccountCallback(ctx, caller, wabaID, appID)
	if err != nil {
		return setupFailure(err)
	}
	if receivedElsewhere(current, webhookURL) {
		return &WhatsAppSetupError{Code: SetupAccountTakenOver}
	}
	return nil
}

// whatsappHook reads a live number with its sealed webhook secrets, and the
// subscription address webhookURL makes with its verify token. An empty
// webhookURL makes none.
func (s *ChannelStore) whatsappHook(ctx context.Context, id ids.UUID, webhookURL string) (WhatsAppConnection, whatsappSecrets, *whatsapp.Webhook, error) {
	conn, sealed, err := s.unsealWhatsApp(ctx, id, whatsappEventsRef)
	if err != nil {
		return WhatsAppConnection{}, whatsappSecrets{}, nil, err
	}
	var events whatsappSecrets
	if err := json.Unmarshal(sealed, &events); err != nil {
		return WhatsAppConnection{}, whatsappSecrets{}, nil, fmt.Errorf("capture: reading a number's sealed webhook secrets: %w", err)
	}
	if webhookURL == "" {
		return conn, events, nil, nil
	}
	return conn, events, &whatsapp.Webhook{CallbackURL: webhookURL, VerifyToken: events.VerifyToken}, nil
}

// refuseBeforeMeta answers the refusals the request and the live rows decide,
// so they leave no subscription on Meta's side. A reader team the admin cannot
// read and the reconnect of a shared seat are refused after the subscription,
// and Margince stores nothing then.
func (s *ChannelStore) refuseBeforeMeta(ctx context.Context, req ConnectWhatsAppRequest) error {
	account := chatAccount{Provider: whatsapp.Provider, Account: req.PhoneNumberID, ReaderTeam: req.ReaderTeam, Required: req.required(), Noun: "phone number"}
	if err := account.validate(); err != nil {
		return err
	}
	return s.refuseLiveAccount(ctx, account)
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

// readyToSubscribe is readyForWhatsAppSetup for a path that trades a code,
// seals a secret or may subscribe the app on Meta. It needs the credential
// store before Meta is called, as nothing could be sealed afterwards without
// one. The number lookups store nothing.
func (s *ChannelStore) readyToSubscribe(ctx context.Context, action principal.Action) error {
	if err := s.readyForWhatsAppSetup(ctx, action); err != nil {
		return err
	}
	if s.vault == nil {
		return fmt.Errorf("configure a credential store for this installation, so the secrets can be sealed: %w", ErrChannelWiringIncomplete)
	}
	return nil
}

// ensureWhatsAppSetup confirms the number is in the account, then that the
// token's app is subscribed to the account. The subscription is per account, so
// the second number of an account finds it in place. A missing subscription is
// made with hook as its delivery address when hook is set.
func (s *ChannelStore) ensureWhatsAppSetup(ctx context.Context, caller whatsapp.Caller, wabaID, phoneID string, hook *whatsapp.Webhook) (WhatsAppSetup, error) {
	numbers, err := s.whatsappGraph.PhoneNumbers(ctx, caller, wabaID)
	if err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	setup, err := s.ensureWhatsAppSubscription(ctx, caller, wabaID, phoneID, numbers, hook)
	if err != nil {
		return WhatsAppSetup{}, &tokenAcceptedError{err}
	}
	return setup, nil
}

// tokenAcceptedError is a check that failed after Meta answered a call made
// with the token, so the token itself works.
type tokenAcceptedError struct{ error }

func (e *tokenAcceptedError) Unwrap() error { return e.error }

// metaAcceptedToken reports whether Meta answered with the token during a
// check that ended in err.
func metaAcceptedToken(err error) bool {
	var accepted *tokenAcceptedError
	return err == nil || errors.As(err, &accepted)
}

// ensureWhatsAppSubscription finds the number among the account's numbers,
// then makes sure the token's app is subscribed to the account.
func (s *ChannelStore) ensureWhatsAppSubscription(ctx context.Context, caller whatsapp.Caller, wabaID, phoneID string,
	numbers []whatsapp.PhoneNumber, hook *whatsapp.Webhook,
) (WhatsAppSetup, error) {
	at := slices.IndexFunc(numbers, func(n whatsapp.PhoneNumber) bool { return n.ID == phoneID })
	if at < 0 {
		return WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupNumberNotInAccount}
	}
	app, err := s.whatsappGraph.TokenApp(ctx, caller)
	if err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	setup := WhatsAppSetup{Number: numbers[at], Platform: numberPlatform(numbers[at]), app: app}
	subscribed, err := s.whatsappGraph.SubscribedApps(ctx, caller, wabaID)
	if err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	if slices.Contains(subscribed, app) {
		return setup, nil
	}
	subscribe := func() error { return s.whatsappGraph.SubscribeApp(ctx, caller, wabaID) }
	if hook != nil {
		subscribe = func() error { return s.whatsappGraph.SubscribeAppTo(ctx, caller, wabaID, *hook) }
	}
	if err := subscribe(); err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	if subscribed, err = s.whatsappGraph.SubscribedApps(ctx, caller, wabaID); err != nil {
		return WhatsAppSetup{}, setupFailure(err)
	}
	if !slices.Contains(subscribed, app) {
		return WhatsAppSetup{}, &WhatsAppSetupError{Code: SetupSubscriptionUnconfirmed}
	}
	setup.SubscribedNow = true
	return setup, nil
}
