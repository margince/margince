// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// useNameTemplate sets the deal name template on the env's pipeline through
// the pipeline update the settings screen calls.
func (e *scoutEnv) useNameTemplate(t *testing.T, template string) {
	t.Helper()
	if _, err := e.Deals.UpdatePipeline(e.Admin(), e.pipeline, deals.UpdatePipelineInput{
		DealNameTemplate: &template, DealNameTemplateSet: true,
	}); err != nil {
		t.Fatalf("setting the deal name template: %v", err)
	}
}

func (e *scoutEnv) dealNameOf(t *testing.T, company ids.UUID) string {
	t.Helper()
	return e.WsScalar(t, `SELECT name FROM deal WHERE company_id = $1`, company)
}

func TestTheAutomaticOpenNamesTheDealByThePipelineTemplate(t *testing.T) {
	t.Parallel()
	e := setupScout(t)
	e.GrantRole(t, e.AdminUser, "admin")
	pipeline := e.WsScalar(t, `SELECT name FROM pipeline WHERE id = $1`, e.pipeline)
	acme := e.SeedCompany(t, "Acme GmbH", &e.AdminUser)
	e.buyerPair(t, acme, e.daysAgo(10))
	e.useNameTemplate(t, "{company} - {pipeline}")

	if opened := e.openScouted(t); opened != 1 {
		t.Fatalf("opened %d deals, want one", opened)
	}
	if got, want := e.dealNameOf(t, acme), "Acme GmbH - "+pipeline; got != want {
		t.Fatalf("deal name = %q, want %q", got, want)
	}
}

func TestTheAutomaticOpenKeepsTheCompanyNameWithoutATemplate(t *testing.T) {
	t.Parallel()
	e := setupScout(t)
	e.GrantRole(t, e.AdminUser, "admin")
	acme := e.SeedCompany(t, "Acme GmbH", &e.AdminUser)
	e.buyerPair(t, acme, e.daysAgo(10))
	e.useNameTemplate(t, "Partner {company}")
	e.useNameTemplate(t, "")

	if opened := e.openScouted(t); opened != 1 {
		t.Fatalf("opened %d deals, want one", opened)
	}
	if got := e.dealNameOf(t, acme); got != "Acme GmbH" {
		t.Fatalf("deal name = %q, want the company name", got)
	}
}

func TestAcceptingASuggestionUsesTheTemplateUnlessANameWasTyped(t *testing.T) {
	t.Parallel()
	e := setupScout(t)
	e.useNameTemplate(t, "Partner acquisition {company}")
	for _, tc := range []struct {
		company string
		typed   *string
		want    string
	}{
		{"Acme GmbH", nil, "Partner acquisition Acme GmbH"},
		{"Globex", new("   "), "Partner acquisition Globex"},
		{"Initech", new("Initech renewal"), "Initech renewal"},
	} {
		company := e.SeedCompany(t, tc.company, nil)
		e.buyerPair(t, company, e.daysAgo(6))
		e.pass(t)
		rep := e.rep(e.Rep1, e.Team1)
		owner := e.Rep1
		out, err := e.decider().AcceptSuggestion(rep, e.onlySuggestion(rep, t, company).ID, deals.AcceptSuggestionInput{Name: tc.typed, OwnerID: &owner})
		if err != nil {
			t.Fatalf("accepting %s: %v", tc.company, err)
		}
		if got := e.dealNameOf(t, company); got != tc.want {
			t.Errorf("deal for %s = %q, want %q (deal %s)", tc.company, got, tc.want, out.DealID)
		}
	}
}

func TestTheAutomaticOpenCutsALongCompanyNameWithoutATemplate(t *testing.T) {
	t.Parallel()
	e := setupScout(t)
	e.GrantRole(t, e.AdminUser, "admin")
	name := strings.Repeat("Acme ", 40)[:199]
	company := e.SeedCompany(t, "Acme GmbH", &e.AdminUser)
	e.WsExec(t, `UPDATE company SET display_name = $2 WHERE id = $1`, company, name)
	e.buyerPair(t, company, e.daysAgo(10))

	if opened := e.openScouted(t); opened != 1 {
		t.Fatalf("opened %d deals, want one", opened)
	}
	if got, want := e.dealNameOf(t, company), strings.TrimSpace(name[:120]); got != want {
		t.Fatalf("deal name = %q, want the company name cut to %q", got, want)
	}
}
