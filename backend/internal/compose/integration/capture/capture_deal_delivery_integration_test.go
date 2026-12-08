// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// The deal rule at a company that also delivers a project. Its one open deal
// is then in doubt for new mail, and a link made before stays.

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/projects"
)

// A company has a project in delivery and one open deal for something else.
// The project contact's mail is asked about instead of landing on the deal.
// The deal's stakeholder still files on it. A company whose project is not in
// delivery keeps its one open deal.
func TestCaptureAsksAboutTheOneOpenDealWhenTheCompanyAlsoDelivers(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "pat@acme.example", w.customer)
	bob := w.employee(t, "bob@acme.example", w.customer)
	renewal := w.deal(t, "Acme renewal")
	w.stakeholder(t, bob, renewal)
	w.projectIn(t, "Acme rollout", projects.PhaseDelivering)

	env.syncSent(t, map[string]bool{"dp1@myco.example": true},
		email(captureOwner, "", "pat@acme.example", "dp1@myco.example", ""))
	env.sync(t, mailFrom("bob@acme.example", "dp2@acme.example", "", "renewal terms"))

	wantDeals(t, e, "dp1@myco.example")
	wantDeals(t, e, "dp2@acme.example", renewal)
	if n, holders := whichDealQuestions(t, e); n != 1 || holders[0] != e.Rep1 {
		t.Fatalf("%d deal questions to %v, want one to the colleague who wrote the project mail (%s)", n, holders, e.Rep1)
	}

	beta := w.at(t, "Beta")
	beta.employee(t, "eve@beta.example", beta.customer)
	betaDeal := beta.deal(t, "Beta pilot")
	beta.projectIn(t, "Beta idea", projects.PhaseInitiative)
	env.sync(t, mailFrom("eve@beta.example", "dp3@beta.example", "", "pilot"))
	wantDeals(t, e, "dp3@beta.example", betaDeal)
}

// A link the rule wrote to a company's one open deal stays when the company
// later starts delivering a project. The doubt is about new mail only.
func TestTheDealRepairKeepsASoleDealLinkOnceTheCompanyDelivers(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "pat@acme.example", w.customer)
	renewal := w.deal(t, "Acme renewal")
	env.sync(t, mailFrom("pat@acme.example", "kept1@acme.example", "", "renewal"))
	wantDeals(t, e, "kept1@acme.example", renewal)

	w.projectIn(t, "Acme rollout", projects.PhaseDelivering)
	if changed := newRepairer(e, w).run(t); changed != 0 {
		t.Fatalf("the repair changed %d mails, want the sole-deal link kept", changed)
	}
	wantDeals(t, e, "kept1@acme.example", renewal)
}
