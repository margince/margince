// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
)

func TestASetupRefusalReachesTheClientWithItsCodeAndNotMetasText(t *testing.T) {
	cases := []struct {
		cause  error
		status int
		code   string
	}{
		{errors.Join(whatsapp.ErrAuth, &whatsapp.GraphError{Code: 190, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_token_rejected"},
		{errors.Join(whatsapp.ErrPermission, &whatsapp.GraphError{Code: 200, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_permission_missing"},
		{errors.Join(whatsapp.ErrRejected, &whatsapp.GraphError{Code: 100, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_account_not_readable"},
		{errors.Join(whatsapp.ErrRejected, &whatsapp.GraphError{Code: 131000, Message: "secret meta text"}), http.StatusUnprocessableEntity, "whatsapp_setup_refused"},
		{fmt.Errorf("transport: %w", whatsapp.ErrUnreachable), http.StatusBadGateway, "whatsapp_unreachable"},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeChannelErr(rec, httptest.NewRequest(http.MethodPost, "/v1/channel-connections/whatsapp", nil), setupFailure(tc.cause))
			body := rec.Body.String()
			if rec.Code != tc.status || !strings.Contains(body, `"code":"`+tc.code+`"`) {
				t.Errorf("answered %d %s, want %d with code %s", rec.Code, body, tc.status, tc.code)
			}
			if strings.Contains(body, "secret meta text") {
				t.Errorf("the answer carries Meta's own message: %s", body)
			}
		})
	}
}

// Meta's own words never reach the client, so the log is the only place an
// operator can read why Meta refused.
func TestASetupRefusalLogsMetasCause(t *testing.T) {
	var logged bytes.Buffer
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(restore) })

	cause := errors.Join(whatsapp.ErrAuth, &whatsapp.GraphError{Code: 190, Message: "Error validating access token"})
	writeChannelErr(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/channel-connections/whatsapp", nil), setupFailure(cause))

	line := logged.String()
	if !strings.Contains(line, "code 190") || !strings.Contains(line, "Error validating access token") || !strings.Contains(line, SetupTokenRejected) {
		t.Errorf("the refusal logged %q, want Meta's code, Meta's message and the code %s", line, SetupTokenRejected)
	}
}

// The admin learns which webhook field to turn on, as no other sign shows that
// replies typed in the Business app are missed.
func TestACoexistenceNumberWithoutAppRepliesNamesTheFieldToTurnOn(t *testing.T) {
	rec := httptest.NewRecorder()
	writeChannelErr(rec, httptest.NewRequest(http.MethodPost, "/", nil), &tokenAcceptedError{&WhatsAppSetupError{Code: SetupEchoesOff}})
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `"code":"`+SetupEchoesOff+`"`) || !strings.Contains(body, "smb_message_echoes") {
		t.Errorf("answered %d %s, want 422 with code %s naming smb_message_echoes", rec.Code, body, SetupEchoesOff)
	}
}

// A number on its own app is told the fix that works for it, and that
// nothing changed.
func TestARenewalOfANumberOnItsOwnAppNamesReplaceCredentials(t *testing.T) {
	rec := httptest.NewRecorder()
	writeChannelErr(rec, httptest.NewRequest(http.MethodPost, "/", nil), &WhatsAppSetupError{Code: SetupNumberOnOwnApp})
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || !strings.Contains(body, `"code":"`+SetupNumberOnOwnApp+`"`) || !strings.Contains(body, "Replace credentials") {
		t.Errorf("answered %d %s, want 409 with code %s naming Replace credentials", rec.Code, body, SetupNumberOnOwnApp)
	}
}

func TestASignupAnswersARenewalWith200AndANewNumberWith201(t *testing.T) {
	if got := signupStatus(WhatsAppSetup{Renewed: true}); got != http.StatusOK {
		t.Errorf("a renewal answers %d, want 200", got)
	}
	if got := signupStatus(WhatsAppSetup{}); got != http.StatusCreated {
		t.Errorf("a new number answers %d, want 201", got)
	}
}

func TestTheSetupNamesTheNumbersPlatformFromPlatformTypeAndIsOnBizApp(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		number whatsapp.PhoneNumber
		want   string
	}{
		{whatsapp.PhoneNumber{PlatformType: "CLOUD_API"}, PlatformCloudAPI},
		{whatsapp.PhoneNumber{PlatformType: "CLOUD_API", IsOnBizApp: true}, PlatformCoexistence},
		{whatsapp.PhoneNumber{PlatformType: "ON_PREMISE"}, PlatformNeither},
		{whatsapp.PhoneNumber{PlatformType: "NOT_APPLICABLE"}, PlatformNeither},
		// A number in the WhatsApp Business app that no Coexistence signup put on the Cloud API.
		{whatsapp.PhoneNumber{PlatformType: "NOT_APPLICABLE", IsOnBizApp: true}, PlatformNeither},
		{whatsapp.PhoneNumber{}, PlatformNeither},
	} {
		if got := numberPlatform(tc.number); got != tc.want {
			t.Errorf("platform_type %q with is_on_biz_app %v reads as %q, want %q", tc.number.PlatformType, tc.number.IsOnBizApp, got, tc.want)
		}
	}
}

func TestOnlyAnAnswerMadeWithTheTokenCountsAsMetaAcceptingIt(t *testing.T) {
	subscription := errors.New("whatsapp: subscribing the app was refused")
	var answered error = &tokenAcceptedError{subscription}
	for name, tc := range map[string]struct {
		check    error
		accepted bool
	}{
		"the check passed":             {nil, true},
		"a later step failed":          {answered, true},
		"a later step failed, wrapped": {fmt.Errorf("checking the number: %w", answered), true},
		"meta never answered":          {subscription, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := metaAcceptedToken(tc.check); got != tc.accepted {
				t.Fatalf("metaAcceptedToken(%v) = %v, want %v", tc.check, got, tc.accepted)
			}
		})
	}
	if !errors.Is(answered, subscription) {
		t.Fatal("a check Meta answered hid the step that failed")
	}
}
