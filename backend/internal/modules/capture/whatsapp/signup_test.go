// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
)

func TestTheSignupDialogCarriesTheConfigurationAndTheSignedState(t *testing.T) {
	app := whatsapp.SignupApp{ID: "meta-app", Secret: "never-sent", ConfigID: "cfg-1"}
	for _, coexistence := range []bool{false, true} {
		dialog, err := url.Parse(whatsapp.DialogURL(app, "https://crm.example/cb", "signed.state", coexistence))
		if err != nil {
			t.Fatal(err)
		}
		q := dialog.Query()
		if q.Get("client_id") != "meta-app" || q.Get("config_id") != "cfg-1" || q.Get("state") != "signed.state" ||
			q.Get("redirect_uri") != "https://crm.example/cb" || q.Get("response_type") != "code" {
			t.Errorf("dialog query %v lacks the app, configuration, state or redirect", q)
		}
		if strings.Contains(dialog.String(), "never-sent") {
			t.Error("the dialog address carries the app secret")
		}
		if got := strings.Contains(q.Get("extras"), "whatsapp_business_app_onboarding"); got != coexistence {
			t.Errorf("coexistence %v: extras %s", coexistence, q.Get("extras"))
		}
	}
}
