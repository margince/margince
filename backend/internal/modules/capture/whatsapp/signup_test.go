// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp_test

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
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

// Only the token's own end stops the number; its data access end does not,
// whether it comes first, later or alone. Meta's 0 is never.
func TestAGrantKeepsTheTokensOwnEndAndNotItsDataAccessEnd(t *testing.T) {
	app := whatsapp.SignupApp{ID: "meta-app", Secret: "meta-secret"}
	tokenEnd := time.Date(2027, 2, 12, 9, 0, 0, 0, time.UTC)
	dataEnd := tokenEnd.Add(-24 * time.Hour)
	for _, tc := range []struct {
		name           string
		token, dataAcc time.Time
		want           *time.Time
	}{
		{"a data access end before the token's", tokenEnd, dataEnd, &tokenEnd},
		{"a data access end after the token's", dataEnd, tokenEnd, &dataEnd},
		{"the token's end only", tokenEnd, time.Time{}, &tokenEnd},
		{"never", time.Time{}, time.Time{}, nil},
		{"the data access end only", time.Time{}, dataEnd, nil},
	} {
		graph, client := whatsapptest.New(t)
		graph.Apps[app.ID] = app.Secret
		graph.Tokens["biz"] = whatsapptest.Token{App: app.ID, Accounts: []string{"w2", "w1"}, Secret: app.Secret, ExpiresAt: tc.token, DataAccessExpiresAt: tc.dataAcc}
		grant, err := client.GrantedAccounts(context.Background(), app, "biz")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !slices.Equal(grant.Accounts, []string{"w1", "w2"}) {
			t.Errorf("%s: accounts %v, want w1 and w2", tc.name, grant.Accounts)
		}
		if (grant.ExpiresAt == nil) != (tc.want == nil) || (tc.want != nil && !grant.ExpiresAt.Equal(*tc.want)) {
			t.Errorf("%s: expires %v, want %v", tc.name, grant.ExpiresAt, tc.want)
		}
	}
}
