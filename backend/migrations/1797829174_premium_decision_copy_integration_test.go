// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

// A stored binding's Default decision model is copied onto the Premium tier
// once, and the real parser reads the result. A binding with no decision
// model, or with a Premium one already, is left as it was; null is no model.
func TestThePremiumDecisionTierStartsAsTheDefault(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()
	core, err := migrations.CoreHistory()
	if err != nil {
		t.Fatalf("loading core: %v", err)
	}
	through := namespaceThroughVersion(t, core, "1797829174")
	if _, err := dbmigrate.Up(ctx, conn, through); err != nil {
		t.Fatalf("up: %v", err)
	}
	upgrade := through.Migrations[len(through.Migrations)-1].UpSQL
	const tiers = `"profile":"cloud_frontier","tiers":{"premium":{"provider":"gemini","model":"gemini-3.8-flash"}},"embeddings":{"provider":"gemini","model":"gemini-embedding-001"}`
	jev := &ai.DecisionsConfig{Provider: "jev_compatible", Model: "typesafe/jev-1.13", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
	own := &ai.DecisionsConfig{Provider: "jev_compatible", Model: "typesafe/jev-2", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
	for name, c := range map[string]struct {
		stored  string
		premium *ai.DecisionsConfig
	}{
		"a Default decision model": {`{` + tiers + `,"decisions":` + asJSON(t, jev) + `}`, jev},
		"no decision model":        {`{` + tiers + `}`, nil},
		"a Premium model already":  {`{` + tiers + `,"decisions":` + asJSON(t, jev) + `,"premium_decisions":` + asJSON(t, own) + `}`, own},
		"a null Premium model":     {`{` + tiers + `,"decisions":` + asJSON(t, jev) + `,"premium_decisions":null}`, jev},
		"a null Default model":     {`{` + tiers + `,"decisions":null}`, nil},
	} {
		if _, err := conn.Exec(ctx, `INSERT INTO setting (key, value) VALUES ('ai.routing', $1::jsonb)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, c.stored); err != nil {
			t.Fatalf("%s: seeding: %v", name, err)
		}
		if _, err := conn.Exec(ctx, "BEGIN;\n"+upgrade+"\nCOMMIT;"); err != nil {
			t.Fatalf("%s: the upgrade failed: %v", name, err)
		}
		stored := readStoredRouting(t, conn)
		if !reflect.DeepEqual(stored.PremiumDecisions, c.premium) {
			t.Errorf("%s: Premium decision model %+v, want %+v", name, stored.PremiumDecisions, c.premium)
		}
		if _, err := ai.FromStored(stored, func(string) string { return "test" }); err != nil {
			t.Errorf("%s: the upgraded binding does not parse: %v", name, err)
		}
	}
}

func asJSON(t *testing.T, v *ai.DecisionsConfig) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func readStoredRouting(t *testing.T, conn *pgx.Conn) ai.RoutingConfig {
	t.Helper()
	var raw []byte
	if err := conn.QueryRow(context.Background(), `SELECT value FROM setting WHERE key = 'ai.routing'`).Scan(&raw); err != nil {
		t.Fatalf("reading the binding: %v", err)
	}
	var stored ai.RoutingConfig
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("decoding the binding: %v", err)
	}
	return stored
}
