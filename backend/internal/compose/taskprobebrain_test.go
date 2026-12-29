// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// Two bindings disagree about what answers the call; none leaves nothing to
// answer it at all. Both are refused before anything is built.
func TestTaskProbeBrainWantsExactlyOneBinding(t *testing.T) {
	for _, tc := range []struct {
		name string
		spec string
		fake bool
	}{
		{"nothing at all", "", false},
		{"a pinned model and the fake", "p:m", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := TaskProbeBrain(tc.spec, tc.fake, ai.TaskRateExtract); err == nil {
				t.Fatal("want a refusal naming the two ways to bind a model")
			}
		})
	}
}

// The fake must be nameable in the banner: a run that spent nothing must never
// be mistaken for one that did.
func TestTaskProbeBrainServesTheOfflineFake(t *testing.T) {
	complete, banner, err := TaskProbeBrain("", true, ai.TaskRateExtract)
	if err != nil {
		t.Fatalf("the fake alone is a complete binding: %v", err)
	}
	if !strings.Contains(banner, "fake") {
		t.Errorf("banner = %q, want it to name the fake", banner)
	}
	resp, route, err := complete(context.Background(), model.Request{
		System:   "sys",
		Messages: []model.Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("the fake must answer: %v", err)
	}
	if resp.Text == "" {
		t.Error("the fake returned nothing, so the seam was never driven")
	}
	// The route travels with the reply — the plain completer seam hides it, and
	// reporting which model answered is the whole reason this one does not.
	if route.Provider == "" {
		t.Error("the route must name what served the call")
	}
}

func TestTaskProbeBrainRefusesAMalformedModelOverride(t *testing.T) {
	for _, spec := range []string{"justamodel", ":model", "provider:"} {
		if _, _, err := TaskProbeBrain(spec, false, ai.TaskRateExtract); err == nil {
			t.Errorf("--model %q is not provider:model and must be refused", spec)
		}
	}
}

// A pinned model reaches every rung the named task's ladder can ask for, and
// the banner names it.
//
// It used to say "binds ONE tier, and every task's ladder falls through to it".
// The second half was never true — a ladder names the tiers a task may use, it
// does not fall through — and the sentence is what kept the local-only verdict
// tasks unprobeable. TestAProbeBindsTheTiersItsTaskCanAskFor holds the general
// rule; this one keeps the cheap-cloud lane and the banner honest.
func TestTaskProbeBrainPinsOneModelForEveryLane(t *testing.T) {
	cfg, banner, err := taskProbeRouting("someprovider:some-model", ai.TaskRateExtract)
	if err != nil {
		t.Fatalf("taskProbeRouting: %v", err)
	}
	if !strings.Contains(banner, "some-model") {
		t.Errorf("banner = %q, want it to name the pinned model", banner)
	}
	bound := cfg.Tiers[ai.TierCheapCloud]
	if bound.Provider != "someprovider" || bound.Model != "some-model" {
		t.Errorf("tier binding = %+v, want the override", bound)
	}
	if cfg.Embeddings.Provider != ai.ProviderFake {
		t.Errorf("embeddings = %q; a chat override must not drag a real embedder in", cfg.Embeddings.Provider)
	}
}

// A cloud --model must reach the key sitting in the environment.
//
// This is the whole reason the lane still runs: --ai-routing used to bind the
// credential lookup on the way in (LoadRoutingFile called WithKeys), so when it
// was the alternative, a config with a nil lookup here went unnoticed. With
// --model the only way to bind these lanes, a nil lookup means cloudKey answers
// "" for every provider and SelectBrain fails closed with "BYOK key required" —
// while the key is right there, unread.
func TestAPinnedCloudModelReadsItsKeyFromTheEnvironment(t *testing.T) {
	const provider, key = "anthropic", "sk-ant-probe"
	t.Setenv("ANTHROPIC_API_KEY", key)

	// Through the real entry point, not pinnedModelRouting directly: the defect
	// this pins is a missing binding BETWEEN the two, and a test that called the
	// helper and then bound keys itself would prove nothing about the caller.
	if _, _, err := TaskProbeBrain(provider+":claude-probe-model", false, ai.TaskRateExtract); err != nil {
		t.Fatalf("a cloud --model with its key in the environment must build a router, got %v", err)
	}

	// The other arm, so this cannot pass by the router having stopped checking:
	// with the key absent it must still fail closed.
	t.Setenv("ANTHROPIC_API_KEY", "")
	if _, _, err := TaskProbeBrain(provider+":claude-probe-model", false, ai.TaskRateExtract); err == nil {
		t.Fatal("a cloud --model with NO key must fail closed — Margince provides no inference, so a missing BYOK key is a refusal")
	}
}

// A probe binds the tiers the TASK can ask for, not one fixed tier.
//
// The override used to bind cheap_cloud alone, on the assumption that every
// ladder falls through to it. A ladder does not fall through — it names the
// tiers a task may use, and a task whose ladder omits the bound one reaches no
// rung at all. That cost exactly the two tasks pinned to [local_small] because
// they read private mail: the sender verdict and the confidentiality verdict.
// Both were unprobeable, which is why a wrong sender verdict in the field had
// to be reproduced by hand.
//
// It asserts on the CONFIG rather than on a driven call, and that is the only
// place the defect is visible in-process: Router.Complete refuses a task
// "outside workspace context" before it resolves a tier at all, so a completer
// driven from a unit test returns the same error whether the ladder is bound or
// not. An end-to-end assertion here would pass under the broken binding — the
// exact way this gap survived — so the real outside proof is
// `worker aitask run --site capture_counterparty_verdict/verdict --model ...`,
// which reaches a rung now and reached none before.
func TestAProbeBindsTheTiersItsTaskCanAskFor(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "probe-key")

	for _, task := range []ai.Task{
		ai.TaskCaptureCounterpartyVerdict,
		ai.TaskRateExtract,
	} {
		ladder := ai.TaskLadder(task)
		if len(ladder) == 0 {
			t.Fatalf("%s declares no ladder, so this test cannot say what it should bind", task)
		}
		t.Setenv("GEMINI_BASE_URL", "https://example.test")
		cfg, err := pinnedModelRouting("gemini:probe-model", task)
		if err != nil {
			t.Fatalf("%s: %v", task, err)
		}
		for _, tier := range ladder {
			if got := cfg.Tiers[tier].BaseURL; got != "https://example.test" {
				t.Errorf("%s: tier %s reads host %q, want the one <PROVIDER>_BASE_URL names", task, tier, got)
			}
			if _, ok := cfg.Tiers[tier]; !ok {
				t.Errorf("%s: ladder names tier %s, which the probe left unbound — the call fails with \"no bound tier can serve\"", task, tier)
			}
		}
	}
}

// A probe binding meets the endpoint rule a configured tier meets, on every
// lane that reads --model. So an http vendor host never receives the key.
func TestAProbeRefusesACleartextVendorHost(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "probe-key")
	t.Setenv("GEMINI_BASE_URL", "http://vendor.example")
	want := ai.ValidateTierBinding(ai.ProfileCloudFrontier, ai.TierCheapCloud,
		ai.ProviderConfig{Provider: "gemini", Model: "probe-model", BaseURL: "http://vendor.example"})
	if want == nil {
		t.Fatal("the configured-tier rule no longer refuses an http vendor host, so this test proves nothing")
	}
	lanes := map[string]func() error{
		"aitask": func() error {
			_, _, err := TaskProbeBrain("gemini:probe-model", false, ai.TaskRateExtract)
			return err
		},
		"embed": func() error {
			_, _, err := TaskProbeEmbedder("gemini:probe-model")
			return err
		},
	}
	for name, run := range lanes {
		if err := run(); err == nil || !strings.Contains(err.Error(), "must be https") {
			t.Errorf("%s lane: err = %v, want the cleartext refusal", name, err)
		}
	}

	t.Setenv("GEMINI_BASE_URL", "https://vendor.example")
	if _, _, err := TaskProbeBrain("gemini:probe-model", false, ai.TaskRateExtract); err != nil {
		t.Fatalf("an https override must still build a router: %v", err)
	}
}
