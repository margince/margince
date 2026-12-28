// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && browser

package integration

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// Run against the built frontend with Chromium installed. The only credentials
// the browser receives belong to the throwaway installation's bootstrap session.
func TestBrowserFollowsTheReconciledProposal(t *testing.T) {
	e := apptest.SetupAppWithOptions(t, compose.WithReplyDraft(writtenLane{reply: `{"subject":"Re: Proposal","body":"Would you like to discuss the offer?"}`}))
	e.BootstrapWorkspace(t)
	mustCall(t, e, "PUT", "/v1/company", wellFormedCompany(), 200, nil)
	if code := e.Call(t, "PUT", "/v1/onboarding/state", onboardingStateBody(0, "complete"), onboardingHeaders("seller-ready"), nil); code != 200 {
		t.Fatalf("completing onboarding: %d", code)
	}
	user, err := ids.Parse(apptest.SessionUserID(t, e))
	if err != nil {
		t.Fatal(err)
	}
	buyer := createContact(t, e, AnyMap{"full_name": "Proposal Buyer", "source": "manual", "emails": []AnyMap{{"email": "buyer@customer.example", "email_type": "work", "is_primary": true}}})
	contact, err := ids.Parse(buyer.ID)
	if err != nil {
		t.Fatal(err)
	}
	ctx := principal.WithActor(principal.WithCorrelationID(t.Context(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{
			"activity": {Read: true, Create: true, Update: true}, "contact": {Read: true}, "deal": {Read: true, Update: true},
		}},
	})
	store := activities.NewStore(e.DB())
	at := clocktest.Now(t).Add(-time.Hour)
	key := ids.NewV7().String() + "@example.test"
	mail, _, err := store.LogActivity(ctx, activities.LogActivityInput{
		Kind: "email", Direction: new("outbound"), Subject: new("Proposal"), Body: new("Our proposal is attached."), OccurredAt: &at,
		Source: "manual", SourceSystem: new("email"), SourceID: &key, ThreadKey: key, EmailFrom: "ada@example.com", EmailTo: []string{"buyer@customer.example"}, Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	reconcile := compose.NewFollowUpReconciler(e.Pool, slog.Default())
	reviews := func(want int) string {
		t.Helper()
		if err := reconcile.ReconcileWorkspace(principal.SystemActing(t.Context(), "system:overnight")); err != nil {
			t.Fatal(err)
		}
		rows, _, err := store.ListActivities(ctx, activities.ListActivitiesInput{SourceSystem: new(provenance.OvernightReconcileSource), SourceActivityID: new(ids.From[ids.ActivityKind](ids.UUID(mail.Id)))})
		if err != nil || len(rows) != want {
			t.Fatalf("got %d proposal reviews, want %d: %v", len(rows), want, err)
		}
		if want == 0 {
			return ""
		}
		return rows[0].Id.String()
	}
	reviews(0)
	deal, err := ids.Parse(apptest.CreateOpenDeal(t, e, apptest.DiscoverSeededPipeline(t, e)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.RelinkActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(mail.Id)), activities.RelinkActivityInput{EntityType: "deal", EntityID: deal}); err != nil {
		t.Fatal(err)
	}
	task := reviews(1)
	runOfferBrowser(t, e, task, mail.Id.String())
}

func runOfferBrowser(t *testing.T, e *apptest.AppEnv, task, mail string) {
	t.Helper()
	origin, err := url.Parse(e.TS.URL)
	if err != nil {
		t.Fatal(err)
	}
	cookies := map[string]string{}
	for _, c := range e.Client.Jar.Cookies(origin) {
		cookies[c.Name] = c.Value
	}
	session, err := json.Marshal(cookies)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "scripts/offer-browser.mjs", origin.String(), task, mail)
	cmd.Dir = filepath.Join(gatekit.ModuleRoot(t), "..", "frontend")
	if err := gatekit.DeclareInputs(os.Getenv, filepath.Join(cmd.Dir, "scripts", "offer-browser.mjs"), filepath.Join(cmd.Dir, "dist")); err != nil {
		t.Fatal(err)
	}
	cmd.Env = []string{}
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "PLAYWRIGHT_BROWSERS_PATH"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stdin = bytes.NewReader(session)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser: %v\n%s", err, output)
	}
}
