// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The A107 boot bootstrap end to end over its CONFIGURED shape: the
// deployment file's seeds section drives the pipeline, the consent
// catalog, and the starter toggles — and the singleton invariant holds
// at the HTTP surface: a second active workspace turns every request
// into the operator-facing 503 availability state, never an auth error.

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/deployconfig"
)

// assertPurposeClass reads back the gate a seeded purpose answers to.
func assertPurposeClass(ctx context.Context, t *testing.T, e *apptest.AppEnv, key, want string) {
	t.Helper()
	var got string
	if err := e.Owner.QueryRow(ctx,
		`SELECT class FROM consent_purpose WHERE key = $1`, key).Scan(&got); err != nil {
		t.Fatalf("reading the %q class: %v", key, err)
	}
	if got != want {
		t.Errorf("purpose %q seeded with class %q, want %q", key, got, want)
	}
}

func TestBootstrapSeedsFollowTheDeploymentConfiguration(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	pwFile := filepath.Join(t.TempDir(), "admin-password")
	if err := os.WriteFile(pwFile, []byte("correct-horse-battery"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := deployconfig.Bootstrap{
		Version:   1,
		Workspace: deployconfig.Workspace{Name: "Configured Company", BaseCurrency: "USD", Timezone: "Europe/Berlin"},
		BootstrapAdmin: &deployconfig.BootstrapAdmin{
			Email: "ops@configured.test", DisplayName: "Ops", PasswordFile: pwFile,
		},
		Seeds: deployconfig.Seeds{
			Pipeline: &deployconfig.PipelineSeed{
				Name: "Projects",
				Stages: []deployconfig.PipelineStage{
					{Name: "Scoping", Probability: 20},
					{Name: "Delivery", Probability: 80},
				},
			},
			ConsentPurposes: []deployconfig.ConsentPurpose{
				{Key: "newsletter", Label: "Newsletter", DoubleOptIn: true},
			},
			StarterAutomations: new(false),
			BookingPage:        new(false),
		},
	}
	if err := compose.EnsureInstallation(context.Background(), e.Pool, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	ctx := context.Background()

	// The configured pipeline: the two open stages plus the module-owned
	// Won/Lost terminal pair, in order.
	rows, err := e.Owner.Query(ctx,
		`SELECT s.name, s.semantic FROM stage s JOIN pipeline p ON p.id = s.pipeline_id
		 WHERE p.name = 'Projects' ORDER BY s.position`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name, semantic string
		if err := rows.Scan(&name, &semantic); err != nil {
			t.Fatal(err)
		}
		got = append(got, name+"/"+semantic)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"Scoping/open", "Delivery/open", "Won/won", "Lost/lost"}
	if len(got) != len(want) {
		t.Fatalf("stages = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("stages = %v, want %v", got, want)
		}
	}

	// The consent catalog: the two module-invariant lanes — transactional and
	// business correspondence, neither of which is consent-gated (ADR-0098 D1)
	// — plus exactly the configured purpose.
	var purposes int
	if err := e.Owner.QueryRow(ctx,
		`SELECT count(*) FROM consent_purpose
		 WHERE key IN ('transactional','business_correspondence','newsletter')`).Scan(&purposes); err != nil {
		t.Fatal(err)
	}
	var total, automations, bookingPages int
	if err := e.Owner.QueryRow(ctx, `SELECT count(*) FROM consent_purpose`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if purposes != 3 || total != 3 {
		t.Fatalf("consent catalog holds %d/%d rows, want transactional + business_correspondence + newsletter", purposes, total)
	}

	// A fresh install must seed the CLASSES, not just the keys. The column
	// defaults to marketing, so a seed that never names a class produces an
	// installation where transactional mail is consent-gated and answering an
	// inbound message is impossible — the strictness reads as correct right up
	// until a rep cannot reply to a customer.
	assertPurposeClass(ctx, t, e, "transactional", "transactional")
	assertPurposeClass(ctx, t, e, "business_correspondence", "business_correspondence")
	// A configured purpose that names no class is marketing: the safe
	// direction for an unclassified lane is the one that asks for consent.
	assertPurposeClass(ctx, t, e, "newsletter", "marketing")

	// The toggles: no starter automations, no booking page.
	if err := e.Owner.QueryRow(ctx, `SELECT count(*) FROM automation`).Scan(&automations); err != nil {
		t.Fatal(err)
	}
	if err := e.Owner.QueryRow(ctx, `SELECT count(*) FROM booking_page`).Scan(&bookingPages); err != nil {
		t.Fatal(err)
	}
	if automations != 0 || bookingPages != 0 {
		t.Fatalf("starter_automations=%d booking_pages=%d, want both 0 (toggled off)", automations, bookingPages)
	}

	// The configured currency is asserted with the other two settings below —
	// they are one act of bootstrap and one place to read it back.
	if status := e.Call(t, "POST", "/v1/auth/login", AnyMap{
		"email": "ops@configured.test", "password": "correct-horse-battery",
	}, nil, nil); status != http.StatusOK {
		t.Fatalf("configured admin login → %d", status)
	}

	// The installation's own settings are seeded from the company the
	// same transaction just created (ADR-0090 §8). Without this, a freshly
	// bootstrapped installation reads its name as the registered default — an
	// empty string — while its workspace row holds the configured one, and
	// nothing else in the system notices the difference.
	for _, want := range []struct{ key, value string }{
		{"installation.name", `"Configured Company"`},
		{"installation.base_currency", `"USD"`},
		{"installation.timezone", `"Europe/Berlin"`},
	} {
		var got string
		if err := e.Pool.QueryRow(context.Background(),
			`SELECT value::text FROM setting WHERE key = $1`, want.key).Scan(&got); err != nil {
			t.Fatalf("reading the seeded %s: %v", want.key, err)
		}
		if got != want.value {
			t.Errorf("%s = %s, want %s — bootstrap must seed it from the configured company",
				want.key, got, want.value)
		}
	}
}

// TestBootstrapSeedsTheAiModelRatePriceSheet proves the boot path
// (compose.EnsureInstallation → ai.SeedWorkspaceDefaultsTx) leaves a fresh
// workspace with one row per WorkspaceSeedRates entry and nothing more.
// A missing sheet would leave every ai_call row of the workspace UNPRICED.
func TestBootstrapSeedsTheAiModelRatePriceSheet(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	ctx := context.Background()

	// The seed day follows the installation's zone, so read it back rather
	// than guess it from the test clock: scheduled rows depend on it.
	var total int
	var seedDay time.Time
	if err := e.Owner.QueryRow(ctx,
		`SELECT count(*), min(effective_date) FROM ai_model_rate`).Scan(&total, &seedDay); err != nil {
		t.Fatal(err)
	}
	want := len(ai.WorkspaceSeedRates(seedDay))
	if total != want {
		t.Fatalf("ai_model_rate rows for the bootstrapped workspace = %d, want %d (len(WorkspaceSeedRates))", total, want)
	}
}

// TestBootstrapSeedsTheDefaultPipelinesExitCriteria proves a new installation
// can move a deal forward from every open stage that has a later one.
func TestBootstrapSeedsTheDefaultPipelinesExitCriteria(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	var blocked, seeded int
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT count(*) FILTER (WHERE crit.n = 0), coalesce(sum(crit.n), 0) FROM stage s
		  JOIN pipeline p ON p.id = s.pipeline_id AND p.is_default
		 CROSS JOIN LATERAL (SELECT count(*) AS n FROM stage_exit_criterion c
		        WHERE c.stage_id = s.id AND c.required AND c.archived_at IS NULL) crit
		 WHERE s.semantic = 'open' AND EXISTS (SELECT 1 FROM stage l WHERE l.pipeline_id = s.pipeline_id
		        AND l.semantic = 'open' AND l.position > s.position)`).Scan(&blocked, &seeded); err != nil {
		t.Fatal(err)
	}
	if blocked != 0 || seeded == 0 {
		t.Fatalf("%d open stages ask for nothing with %d criteria seeded, want none blocked", blocked, seeded)
	}
}

// TestBootBindsWithoutReadingASpentBootstrapSecret is the restart an operator
// who followed ADR-0061 §2 actually performs. The ADR permits deleting the
// bootstrap secret once the company exists, and the deploy entrypoint stops
// writing it at that point — so a boot that resolved the credential eagerly
// would fail on precisely the installations that obeyed the ADR, turning every
// redeploy into a crash loop. The password file is removed here rather than
// merely left stale, because "absent" is the state the container filesystem
// actually presents: /app/secrets carries no VOLUME, so a new container starts
// without it.
func TestBootBindsWithoutReadingASpentBootstrapSecret(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	pwFile := filepath.Join(t.TempDir(), "admin-password")
	if err := os.WriteFile(pwFile, []byte("correct-horse-battery"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := deployconfig.Bootstrap{
		Version:   1,
		Workspace: deployconfig.Workspace{Name: "Spent Secret Company", BaseCurrency: "EUR", Timezone: "Europe/Berlin"},
		BootstrapAdmin: &deployconfig.BootstrapAdmin{
			Email: "ops@spent.test", DisplayName: "Ops", PasswordFile: pwFile,
		},
		Seeds: deployconfig.Seeds{StarterAutomations: new(false), BookingPage: new(false)},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := compose.EnsureInstallation(context.Background(), e.Pool, log, cfg); err != nil {
		t.Fatalf("first boot: %v", err)
	}

	if err := os.Remove(pwFile); err != nil {
		t.Fatalf("retiring the bootstrap secret: %v", err)
	}
	// Same configuration, same process role, second start.
	if err := compose.EnsureInstallation(context.Background(), e.Pool, log, cfg); err != nil {
		t.Fatalf("restart after the bootstrap secret was retired: %v — the boot path read a credential it only needs to CREATE a company, so every redeploy of a bootstrapped installation would crash-loop", err)
	}
}

// TestFirstBootStillFailsLoudlyOnAnUnreadableSecret is the other half: making
// the read lazy must not make it optional. An empty database plus a configured
// bootstrap_admin whose secret cannot be read is an operator error, and it has
// to surface as one rather than as a silently unbootstrapped installation.
func TestFirstBootStillFailsLoudlyOnAnUnreadableSecret(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	cfg := deployconfig.Bootstrap{
		Version:   1,
		Workspace: deployconfig.Workspace{Name: "No Secret Company", BaseCurrency: "EUR", Timezone: "Europe/Berlin"},
		BootstrapAdmin: &deployconfig.BootstrapAdmin{
			Email: "ops@nosecret.test", DisplayName: "Ops",
			PasswordFile: filepath.Join(t.TempDir(), "never-written"),
		},
		Seeds: deployconfig.Seeds{StarterAutomations: new(false), BookingPage: new(false)},
	}
	err := compose.EnsureInstallation(context.Background(), e.Pool,
		slog.New(slog.NewTextHandler(io.Discard, nil)), cfg)
	if err == nil {
		t.Fatal("first boot succeeded with an unreadable bootstrap secret — the deferred read swallowed the error instead of refusing")
	}
	if !strings.Contains(err.Error(), "password_file") {
		t.Errorf("the failure does not name the password file the operator must fix: %v", err)
	}
}

func TestAnInstallationWithNoCompanyTurnsTheSurfaceUnavailable(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)

	// An installation with no company cannot serve. A server binding after that
	// point (fresh process, no cached proof) must answer 503 on every request,
	// an operator condition and never an auth failure.
	if _, err := e.Owner.Exec(context.Background(),
		`DELETE FROM installation_state WHERE key = 'installation_company'`); err != nil {
		t.Fatal(err)
	}
	// The row went away behind the pool's back, and a fresh process has no proof
	// cached on the fixture's shared pool.
	database.ForgetInstallationProof(e.Pool)
	fresh := httptest.NewServer(compose.New(e.Pool, slog.New(slog.NewTextHandler(io.Discard, nil)), nil))
	t.Cleanup(fresh.Close)

	resp, err := fresh.Client().Get(fresh.URL + "/v1/auth/capabilities")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { apptest.CloseBody(t, resp) })
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("a surface with no company answered %d, want 503 (availability, not auth)", resp.StatusCode)
	}
}
