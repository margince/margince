// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

// A stored binding's Default decision model is copied onto the Premium tier
// once, and the real parser reads the result. A binding with no decision
// model, or with a Premium one already, is left as it was; null is no model.
func TestThePremiumDecisionTierStartsAsTheDefault(t *testing.T) {
	t.Parallel()
	core, err := migrations.Core()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(core.Migrations, func(m dbmigrate.Migration) bool { return m.Name == "the_premium_decision_tier_starts_as_the_default" })
	if at < 0 {
		t.Fatal("no core migration copies the Default decision model to Premium")
	}
	upgrade := core.Migrations[at].UpSQL
	owner := integration.FreshOwnerConn(t)
	const tiers = `"profile":"cloud_frontier","tiers":{"premium":{"provider":"gemini","model":"gemini-3.8-flash"}},"embeddings":{"provider":"gemini","model":"gemini-embedding-001"}`
	jev := &ai.DecisionsConfig{Provider: "jev_compatible", Model: "typesafe/jev-1.13", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
	own := &ai.DecisionsConfig{Provider: "jev_compatible", Model: "typesafe/jev-2", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
	for name, c := range map[string]struct {
		stored  string
		premium *ai.DecisionsConfig
	}{
		"a Default decision model": {`{` + tiers + `,"decisions":` + decisionsJSON(t, jev) + `}`, jev},
		"no decision model":        {`{` + tiers + `}`, nil},
		"a Premium model already":  {`{` + tiers + `,"decisions":` + decisionsJSON(t, jev) + `,"premium_decisions":` + decisionsJSON(t, own) + `}`, own},
		"a null Premium model":     {`{` + tiers + `,"decisions":` + decisionsJSON(t, jev) + `,"premium_decisions":null}`, jev},
		"a null Default model":     {`{` + tiers + `,"decisions":null}`, nil},
	} {
		stored := upgradedRouting(t, owner, upgrade, c.stored)
		if !reflect.DeepEqual(stored.PremiumDecisions, c.premium) {
			t.Errorf("%s: Premium decision model %+v, want %+v", name, stored.PremiumDecisions, c.premium)
		}
		if _, err := ai.FromStored(stored, func(string) string { return "test" }); err != nil {
			t.Errorf("%s: the upgraded binding does not parse: %v", name, err)
		}
	}
}

// upgradedRouting runs the upgrade over one stored binding inside a
// transaction it rolls back, so the shared database keeps its own binding.
func upgradedRouting(t *testing.T, owner *pgx.Conn, upgrade, binding string) ai.RoutingConfig {
	t.Helper()
	tx, err := owner.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(t.Context()); err != nil {
			t.Errorf("rolling back the upgrade: %v", err)
		}
	}()
	if _, err := tx.Exec(t.Context(), `INSERT INTO setting (key, value) VALUES ('ai.routing', $1::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, binding); err != nil {
		t.Fatalf("seeding the binding: %v", err)
	}
	if _, err := tx.Exec(t.Context(), upgrade); err != nil {
		t.Fatalf("the upgrade failed: %v", err)
	}
	var raw []byte
	if err := tx.QueryRow(t.Context(), `SELECT value FROM setting WHERE key = 'ai.routing'`).Scan(&raw); err != nil {
		t.Fatalf("reading the binding: %v", err)
	}
	var stored ai.RoutingConfig
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("decoding the binding: %v", err)
	}
	return stored
}

func decisionsJSON(t *testing.T, v *ai.DecisionsConfig) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
