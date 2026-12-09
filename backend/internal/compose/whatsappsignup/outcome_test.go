// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsappsignup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// signupSteps act as a full-seat admin, find the Meta app, trade the code and
// hold the grant, each without failing.
func signupSteps() Steps {
	admin := ids.NewV7()
	return Steps{
		Authorize: func(ctx context.Context) (context.Context, error) {
			return principal.WithActor(ctx, principal.Principal{
				Type: principal.PrincipalHuman, ID: "human:" + admin.String(), UserID: admin, SeatType: principal.SeatFull,
			}), nil
		},
		App: func(context.Context) (whatsapp.SignupApp, error) { return whatsapp.SignupApp{ID: "meta-app"}, nil },
		Exchange: func(context.Context, whatsapp.SignupApp, string) (capture.WhatsAppGrant, error) {
			return capture.WhatsAppGrant{Token: "biz", Accounts: []string{"w1"}}, nil
		},
		Hold: func(context.Context, whatsapp.SignupApp, capture.WhatsAppGrant) error { return nil },
	}
}

func refusedExchange(err error) func(Steps) Steps {
	return func(s Steps) Steps {
		s.Exchange = func(context.Context, whatsapp.SignupApp, string) (capture.WhatsAppGrant, error) {
			return capture.WhatsAppGrant{}, err
		}
		return s
	}
}

func TestEachWayASignupStopsLandsOnItsOwnOutcome(t *testing.T) {
	t.Parallel()
	code, denied := "login-code", "access_denied"
	for _, tc := range []struct {
		name            string
		metaError, code *string
		change          func(Steps) Steps
		want            Outcome
	}{
		{name: "a finished login", code: &code, want: Ready},
		{name: "a canceled login", metaError: &denied, code: &code, want: Denied},
		{name: "a return with no code", want: NoCode},
		{name: "an admin who is gone", code: &code, want: NoAccess, change: func(s Steps) Steps {
			s.Authorize = func(ctx context.Context) (context.Context, error) { return ctx, apperrors.ErrNotFound }
			return s
		}},
		{name: "an admin whose authority cannot be read", code: &code, want: Failed, change: func(s Steps) Steps {
			s.Authorize = func(ctx context.Context) (context.Context, error) { return ctx, errors.New("connection reset") }
			return s
		}},
		{name: "a read-only seat", code: &code, want: ReadOnlySeat, change: func(s Steps) Steps {
			s.Authorize = func(ctx context.Context) (context.Context, error) {
				return principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, SeatType: principal.SeatRead}), nil
			}
			return s
		}},
		{name: "a Meta app removed mid-login", code: &code, want: NoApp, change: func(s Steps) Steps {
			s.App = func(context.Context) (whatsapp.SignupApp, error) { return whatsapp.SignupApp{}, ErrNoApp }
			return s
		}},
		{name: "a role that lost the channel grant", code: &code, want: NoAccess, change: refusedExchange(apperrors.ErrPermissionDenied)},
		{name: "a code Meta refused", code: &code, want: CodeRefused, change: refusedExchange(&capture.WhatsAppSetupError{Code: capture.SetupTokenRejected})},
		{name: "Meta out of reach", code: &code, want: MetaUnreachable, change: refusedExchange(&capture.WhatsAppSetupError{Code: capture.SetupUnreachable})},
		{name: "a login that granted no account", code: &code, want: NoAccount, change: refusedExchange(&capture.WhatsAppSetupError{Code: capture.SetupPermissionMissing})},
		{name: "an installation with no credential store", code: &code, want: Failed, change: refusedExchange(capture.ErrChannelWiringIncomplete)},
		{name: "a grant that cannot be held", code: &code, want: Failed, change: func(s Steps) Steps {
			s.Hold = func(context.Context, whatsapp.SignupApp, capture.WhatsAppGrant) error {
				return errors.New("sealing failed")
			}
			return s
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			steps := signupSteps()
			if tc.change != nil {
				steps = tc.change(steps)
			}
			got, cause := Finish(t.Context(), tc.metaError, tc.code, steps)
			if got != tc.want {
				t.Fatalf("outcome = %q (cause %v), want %q", got, cause, tc.want)
			}
		})
	}
}

// Every outcome lands on its own address. Each but Ready logs a line of its
// own, so the server log tells the failures apart as the screen does.
func TestEachOutcomeLandsOnItsAddressAndFailuresLogTheirOwnLine(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	seen := map[string]Outcome{}
	outcomes := Outcomes()
	if len(failureLines) != len(outcomes)-1 {
		t.Fatalf("%d outcomes carry a log line, want every one but Ready (%d)", len(failureLines), len(outcomes)-1)
	}
	for _, name := range outcomes {
		outcome := Outcome(name)
		logged.Reset()
		reply := httptest.NewRecorder()
		Land(reply, httptest.NewRequest(http.MethodGet, Path+"/callback", nil), "https://app.example.test/", outcome, fmt.Errorf("cause of %s", outcome))
		landing, err := url.Parse(reply.Header().Get("Location"))
		if err != nil || reply.Code != http.StatusFound || landing.Host != "app.example.test" {
			t.Fatalf("%s landed %d at %q", outcome, reply.Code, reply.Header().Get("Location"))
		}
		if query := strings.TrimPrefix(landing.Fragment, "/settings/integrations/telegram?"); query != "whatsapp_signup="+string(outcome) {
			t.Errorf("%s landed on %q, want the outcome on the Messaging accounts address", outcome, landing.Fragment)
		}
		line := logged.String()
		if outcome == Ready {
			if line != "" {
				t.Errorf("a finished signup logged %q", line)
			}
			continue
		}
		if !strings.Contains(line, "outcome="+string(outcome)) || !strings.Contains(line, "cause of "+string(outcome)) {
			t.Errorf("%s logged %q, want its outcome and cause", outcome, line)
		}
		if other, twice := seen[failureLines[outcome]]; twice {
			t.Errorf("%s and %s share the log line %q", outcome, other, failureLines[outcome])
		}
		seen[failureLines[outcome]] = outcome
		level := "level=WARN"
		if outcome == Failed {
			level = "level=ERROR"
		}
		if !strings.Contains(line, level) {
			t.Errorf("%s logged %q, want %s", outcome, line, level)
		}
	}
}
