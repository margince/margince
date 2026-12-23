// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"errors"
	"testing"
	"time"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
)

// The Meta app is told by its id, so a secret reset in Meta changes nothing. A
// number with no app id is a signup only when it keeps a token end.
func TestARenewalIsDecidedByTheMetaAppsIDNotItsSecret(t *testing.T) {
	app := whatsapp.SignupApp{ID: "meta-app", Secret: "reset-secret"}
	end := time.Date(2027, 2, 12, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		stored whatsappSecrets
		ends   *time.Time
		want   WhatsAppRenewal
		code   string
	}{
		{"a signup through the app, before the secret reset", whatsappSecrets{AppID: app.ID, AppSecret: "old-secret"}, &end, RenewalRenews, ""},
		{"a signup through the app with a token that never ends", whatsappSecrets{AppID: app.ID, AppSecret: app.Secret}, nil, RenewalRenews, ""},
		{"a signup through another app with the same secret", whatsappSecrets{AppID: "other-app", AppSecret: app.Secret}, &end, RenewalOwnApp, SetupNumberOnOwnApp},
		{"a signup stored before app ids were kept", whatsappSecrets{AppSecret: "old-secret"}, &end, RenewalRenews, ""},
		{"a number entered by hand with the app's secret", whatsappSecrets{AppSecret: app.Secret}, nil, RenewalEnteredByHand, SetupNumberEnteredByHand},
		{"a number entered by hand with its own secret", whatsappSecrets{AppSecret: "own-secret"}, nil, RenewalEnteredByHand, SetupNumberEnteredByHand},
	} {
		got := whatsappRenewalOf(WhatsAppConnection{TokenExpiresAt: tc.ends}, tc.stored, app)
		if got != tc.want {
			t.Errorf("%s: renewal %q, want %q", tc.name, got, tc.want)
		}
		if !connectorsapi.WhatsAppSignupNumberRenewal(got).Valid() {
			t.Errorf("%s: renewal %q is not a value the contract lists", tc.name, got)
		}
		refused, isSetup := errors.AsType[*WhatsAppSetupError](got.refusal())
		if tc.code == "" && got.refusal() != nil || tc.code != "" && (!isSetup || refused.Code != tc.code) {
			t.Errorf("%s: refusal %v, want code %q", tc.name, got.refusal(), tc.code)
		}
	}
}
