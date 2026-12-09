// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsappsignup

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// Outcome is where Meta's return lands the admin, as the landing address names
// it. Each failure has its own, so the screen names the next step.
type Outcome string

const (
	Ready  Outcome = "ready"
	Denied Outcome = "denied"
	// NoCode is a return from Meta with neither a code nor an error.
	NoCode Outcome = "no_code"
	// NoAccess is an admin who may no longer connect channels.
	NoAccess     Outcome = "no_access"
	ReadOnlySeat Outcome = "read_only_seat"
	// NoApp is an installation whose Meta app or its configuration id is gone.
	NoApp Outcome = "no_app"
	// CodeRefused is a code Meta would not trade: expired, used, or for another app.
	CodeRefused     Outcome = "code_refused"
	MetaUnreachable Outcome = "meta_unreachable"
	// NoAccount is a login that gave Margince no WhatsApp Business Account.
	NoAccount Outcome = "no_account"
	// Failed is a fault of this installation; its log line holds the cause.
	Failed Outcome = "failed"
)

// Outcomes is every outcome the landing address can name. The browser's
// SIGNUP_OUTCOMES mirrors it, and backend/gates holds the two equal.
func Outcomes() []string {
	return []string{
		string(Ready), string(Denied), string(NoCode), string(NoAccess), string(ReadOnlySeat),
		string(NoApp), string(CodeRefused), string(MetaUnreachable), string(NoAccount), string(Failed),
	}
}

// failureLines is the log line of each outcome that connects nothing.
var failureLines = map[Outcome]string{
	Denied:          "whatsapp signup: the admin canceled Meta's login",
	NoCode:          "whatsapp signup: Meta returned without a code",
	NoAccess:        "whatsapp signup: the admin may no longer connect channels",
	ReadOnlySeat:    "whatsapp signup: the admin's seat cannot write",
	NoApp:           "whatsapp signup: no Meta app with an Embedded Signup configuration id",
	CodeRefused:     "whatsapp signup: Meta refused to trade the code",
	MetaUnreachable: "whatsapp signup: Meta could not be reached",
	NoAccount:       "whatsapp signup: the login granted no WhatsApp Business Account",
	Failed:          "whatsapp signup: this installation could not finish the signup",
}

// Classify names the outcome of a failed step from its error.
func Classify(err error) Outcome {
	refused, isSetup := errors.AsType[*capture.WhatsAppSetupError](err)
	switch {
	case errors.Is(err, apperrors.ErrPermissionDenied), errors.Is(err, apperrors.ErrNotFound):
		return NoAccess
	case errors.Is(err, ErrNoApp):
		return NoApp
	case !isSetup:
		return Failed
	case refused.Code == capture.SetupPermissionMissing:
		return NoAccount
	case refused.Code == capture.SetupUnreachable:
		return MetaUnreachable
	default:
		return CodeRefused
	}
}

// Land logs an outcome that connected nothing, then returns the admin to the
// Messaging accounts page with the outcome on its address.
func Land(w http.ResponseWriter, r *http.Request, publicBaseURL string, outcome Outcome, cause error) {
	logOutcome(r.Context(), outcome, cause)
	landing := strings.TrimRight(publicBaseURL, "/") + "/#/settings/integrations/telegram?" + url.Values{"whatsapp_signup": {string(outcome)}}.Encode()
	http.Redirect(w, r, landing, http.StatusFound)
}

// logOutcome writes the line of an outcome that connected nothing, with its
// cause. A fault of this installation is an error; the rest the admin can fix.
func logOutcome(ctx context.Context, outcome Outcome, cause error) {
	line, failed := failureLines[outcome]
	switch {
	case !failed:
		return
	case outcome == Failed:
		slog.ErrorContext(ctx, line, "outcome", string(outcome), "err", cause)
	default:
		slog.WarnContext(ctx, line, "outcome", string(outcome), "err", cause)
	}
}

// Steps are the callback's steps once the state and the browser are checked.
type Steps struct {
	// Authorize acts as the admin with the authority they hold now.
	Authorize func(context.Context) (context.Context, error)
	App       func(context.Context) (whatsapp.SignupApp, error)
	Exchange  func(context.Context, whatsapp.SignupApp, string) (capture.WhatsAppGrant, error)
	Hold      func(context.Context, whatsapp.SignupApp, capture.WhatsAppGrant) error
}

// Finish runs the steps for Meta's return and names where it lands, with the
// error that stopped it. Meta's error or a missing code stops it before any.
func Finish(ctx context.Context, metaError, code *string, steps Steps) (Outcome, error) {
	if metaError != nil && *metaError != "" {
		return Denied, nil
	}
	if code == nil || *code == "" {
		return NoCode, nil
	}
	ctx, err := steps.Authorize(ctx)
	if err != nil {
		return Classify(err), err
	}
	if !auth.SeatAdmitsWrites(ctx) {
		return ReadOnlySeat, nil
	}
	app, err := steps.App(ctx)
	if err != nil {
		return Classify(err), err
	}
	grant, err := steps.Exchange(ctx, app, *code)
	if err != nil {
		return Classify(err), err
	}
	if err := steps.Hold(ctx, app, grant); err != nil {
		return Failed, err
	}
	return Ready, nil
}
