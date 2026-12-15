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
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// Outcome is where Meta's return lands the admin, as the landing address names
// it. Each failure has its own, so the screen names the next step.
type Outcome string

// The outcomes, as the landing address names them.
const (
	// Ready is a held grant: the admin picks a number next.
	Ready Outcome = "ready"
	// Expired is a return whose signed state ran out or does not verify.
	Expired Outcome = "expired"
	// OtherBrowser is a return to a browser without the nonce cookie of the
	// browser that started the signup.
	OtherBrowser Outcome = "other_browser"
	// Denied is a return that carries Meta's error. The admin canceled the
	// login, or Meta stopped it, as for an app that may not onboard customers.
	Denied Outcome = "denied"
	// NoCode is a return from Meta with neither a code nor an error.
	NoCode Outcome = "no_code"
	// NoAccess is an admin who may no longer connect channels.
	NoAccess     Outcome = "no_access"
	ReadOnlySeat Outcome = "read_only_seat"
	// NoApp is an installation whose Meta app or its configuration id is gone.
	NoApp Outcome = "no_app"
	// CodeRefused is a code Meta would not trade because it ran out or was used.
	CodeRefused Outcome = "code_refused"
	// AppRefused is Meta refusing this installation's Meta app: its secret, its
	// redirect address, or a token it did not issue.
	AppRefused      Outcome = "app_refused"
	MetaUnreachable Outcome = "meta_unreachable"
	// NoAccount is a login that gave Margince no WhatsApp Business Account.
	NoAccount Outcome = "no_account"
	// Failed is a fault of this installation; its log line holds the cause.
	Failed Outcome = "failed"
)

// Outcomes lists the outcomes for the landing address. The browser's
// SIGNUP_OUTCOMES mirrors it, and backend/gates holds the two equal.
func Outcomes() []string {
	return []string{
		string(Ready), string(Expired), string(OtherBrowser), string(Denied), string(NoCode), string(NoAccess),
		string(ReadOnlySeat), string(NoApp), string(CodeRefused), string(AppRefused), string(MetaUnreachable),
		string(NoAccount), string(Failed),
	}
}

// failureLines is the log line of each outcome that connects nothing.
var failureLines = map[Outcome]string{
	Expired:         "whatsapp signup: the signup's state ran out or does not verify",
	OtherBrowser:    "whatsapp signup: Meta returned to a browser that did not start the signup",
	Denied:          "whatsapp signup: Meta's login returned an error",
	NoCode:          "whatsapp signup: Meta returned without a code",
	NoAccess:        "whatsapp signup: the admin may no longer connect channels",
	ReadOnlySeat:    "whatsapp signup: the admin's seat cannot write",
	NoApp:           "whatsapp signup: no Meta app with an Embedded Signup configuration id",
	CodeRefused:     "whatsapp signup: Meta refused to trade the code",
	AppRefused:      "whatsapp signup: Meta refused this installation's Meta app",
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
	case codeSpent(err):
		return CodeRefused
	default:
		return AppRefused
	}
}

// Meta's OAuth subcodes for a code it will not trade because it ran out or was
// already traded. Every other refusal of the exchange names the app's settings.
const (
	subcodeCodeExpired = 36007
	subcodeCodeUsed    = 36009
)

func codeSpent(err error) bool {
	graph, isGraph := errors.AsType[*whatsapp.GraphError](err)
	return isGraph && (graph.Subcode == subcodeCodeExpired || graph.Subcode == subcodeCodeUsed)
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
// A refusal from Meta also logs Meta's codes and reason, which its error hides.
// Any return that carries Meta's error logs it, whatever its outcome.
func logOutcome(ctx context.Context, outcome Outcome, cause error) {
	line, failed := failureLines[outcome]
	if !failed {
		return
	}
	var setupCode, metaMessage string
	var metaCause error
	if refused, isSetup := errors.AsType[*capture.WhatsAppSetupError](cause); isSetup {
		setupCode, metaCause = refused.Code, refused.Unwrap()
	}
	if graph, isGraph := errors.AsType[*whatsapp.GraphError](cause); isGraph {
		metaMessage = graph.Message
	}
	var denial MetaDenial
	if denied, isDenial := errors.AsType[*MetaDenial](cause); isDenial {
		denial = *denied
	}
	level := slog.LevelWarn
	if outcome == Failed {
		level = slog.LevelError
	}
	slog.Log(ctx, level, line, "outcome", string(outcome), "err", cause,
		"code", setupCode, "cause", metaCause, "meta_message", metaMessage,
		"meta_error", denial.Name, "meta_error_reason", denial.Reason, "meta_error_description", denial.Description)
}

// MetaReturn is what Meta's dialog put on the return address: a code for a
// finished login, or Meta's error with its reason and description.
type MetaReturn struct {
	Code                                 string
	Error, ErrorReason, ErrorDescription string
}

// The bounds of Meta's error fields in a log line. The contract takes any
// length, so a long text from Meta still lands the admin on the page.
const (
	maxMetaErrorBytes       = 256
	maxMetaDescriptionBytes = 2048
)

// ReturnOf reads Meta's part of the return address, with its error fields cut
// to their bounds; the callback checks the state itself.
func ReturnOf(code, metaError, reason, description *string) MetaReturn {
	read := func(value *string, limit int) string {
		if value == nil {
			return ""
		}
		return textcut.Bytes(*value, limit)
	}
	back := MetaReturn{
		Error: read(metaError, maxMetaErrorBytes), ErrorReason: read(reason, maxMetaErrorBytes),
		ErrorDescription: read(description, maxMetaDescriptionBytes),
	}
	if code != nil {
		back.Code = *code
	}
	return back
}

// denial is Meta's error on the return address, nil when it carries none.
func (b MetaReturn) denial() error {
	if b.Error == "" {
		return nil
	}
	return &MetaDenial{Name: b.Error, Reason: b.ErrorReason, Description: b.ErrorDescription}
}

// MetaDenial is the error Meta returned in place of a code. It holds only what
// Meta put on the address, never the code or the state.
type MetaDenial struct {
	Name, Reason, Description string
}

func (d *MetaDenial) Error() string { return "whatsapp signup: Meta's login returned " + d.Name }

// Admission is how the callback's request fared before any step: the check of
// its signed state, and of this browser's nonce cookie.
type Admission struct {
	// State is the error of the state's check, nil when it verified.
	State error
	// OtherFlow is a verified state another connect flow signed.
	OtherFlow bool
	// Nonce consumes the nonce cookie and says whether it matched the state.
	Nonce func() bool
}

func (a Admission) outcome() (Outcome, error) {
	switch {
	case a.State != nil:
		return Expired, a.State
	case a.OtherFlow:
		return Expired, errors.New("whatsapp signup: the state belongs to another connect flow")
	case !a.Nonce():
		return OtherBrowser, errors.New("whatsapp signup: this browser holds no matching nonce cookie")
	default:
		return Ready, nil
	}
}

// Steps are the callback's steps, after the request is admitted.
type Steps struct {
	Admit Admission
	// Authorize acts as the admin with the authority they hold now.
	Authorize func(context.Context) (context.Context, error)
	App       func(context.Context) (whatsapp.SignupApp, error)
	Exchange  func(context.Context, whatsapp.SignupApp, string) (capture.WhatsAppGrant, error)
	Hold      func(context.Context, whatsapp.SignupApp, capture.WhatsAppGrant) error
}

// Finish runs the steps for Meta's return and names where it lands, with the
// error that stopped it. A request not admitted, Meta's error or a missing code
// stops it before any step. A request not admitted keeps Meta's error beside
// its own, so the log line still names why Meta stopped the login.
func Finish(ctx context.Context, back MetaReturn, steps Steps) (Outcome, error) {
	if outcome, err := steps.Admit.outcome(); outcome != Ready {
		return outcome, errors.Join(err, back.denial())
	}
	if denied := back.denial(); denied != nil {
		return Denied, denied
	}
	if back.Code == "" {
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
	grant, err := steps.Exchange(ctx, app, back.Code)
	if err != nil {
		return Classify(err), err
	}
	if err := steps.Hold(ctx, app, grant); err != nil {
		return Failed, err
	}
	return Ready, nil
}
