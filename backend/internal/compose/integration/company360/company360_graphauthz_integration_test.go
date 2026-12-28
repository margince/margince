// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// What the connections card is NOT allowed to show. The graph's shape is
// pinned in company360_graph_integration_test.go; this file is only about the
// gates:
//
//   - a group the caller's grants refuse is absent and NAMED, never drawn as a
//     company with no contacts;
//   - every node carries its own object's read gate (capture privacy on
//     contacts and accounts), so the card cannot out-see the endpoint that owns
//     the record;
//   - an edge needs BOTH its ends visible — a stakeholder seat is withheld
//     when either the deal or the contact is;
//   - the signal route names the contact the warm room names, and stays quiet
//     rather than naming a different one.

import (
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TestRouteInEdgesRefusesWithoutTheContactGrant pins the gate at the ENTRY
// POINT rather than at the callers.
//
// Every row RouteInEdges returns names a contact, and its row-scope clause
// narrows WHICH contacts a caller sees, never whether they may see contacts at
// all — so the object grant has to be asked here, or each new caller has to
// remember to ask it and one eventually will not. The warm/cold join and the
// connections card are both callers today; when this read was gated only by
// its callers, reordering the graph's group list turned it into an ungated one.
func TestRouteInEdgesRefusesWithoutTheContactGrant(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1))
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	employ(t, e, contact, company.UUID, "cto")

	noContacts := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"company":               {Read: true},
			"signal":                {Read: true},
			"installation_settings": {Read: true},
		},
		RowScope: principal.RowScopeTeam,
	})
	err := database.WithTx(noContacts, e.Pool, func(tx pgx.Tx) error {
		_, err := signals.RouteInEdges(noContacts, tx, company)
		return err
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("RouteInEdges without the contact grant → %v, want ErrPermissionDenied", err)
	}

	// The positive control: the same call WITH the grant returns the contact, so
	// the gate refuses a missing grant rather than breaking the read.
	granted := e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms)
	var edges []signals.RouteInEdge
	if err := database.WithTx(granted, e.Pool, func(tx pgx.Tx) error {
		var err error
		edges, err = signals.RouteInEdges(granted, tx, company)
		return err
	}); err != nil {
		t.Fatalf("RouteInEdges with the contact grant: %v", err)
	}
	if len(edges) != 1 || edges[0].ContactID.UUID != contact {
		t.Errorf("route-in edges = %+v, want the account's one contact %v", edges, contact)
	}
}

// TestCompanyGraphOmitsAGroupTheCallerMayNotRead is the honesty rule the
// whole card rests on: a company with contacts the caller cannot read must not
// look like a company with no contacts.
func TestCompanyGraphOmitsAGroupTheCallerMayNotRead(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	employee := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	employ(t, e, employee, company, "cto")
	deal := e.SeedDeal(t, "Renewal", pipeline, stage, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'champion', 'manual', 'human:x')`, employee, deal)

	full, err := svc.Graph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph as a fully-granted rep: %v", err)
	}
	if kinds := graphNodeKinds(full); kinds[companiesapi.CompanyGraphNodeKindContact] != 1 {
		t.Errorf("contact nodes = %d for a granted rep, want 1", kinds[companiesapi.CompanyGraphNodeKindContact])
	}

	// Without the contact grant: no contacts, no stakeholder edges, and both
	// contacts and the signal route named as withheld.
	noContacts := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"company":               {Read: true},
			"deal":                  {Read: true},
			"signal":                {Read: true},
			"installation_settings": {Read: true},
		},
		RowScope: principal.RowScopeTeam,
	})
	graph, err := svc.Graph(noContacts, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph without the contact grant: %v", err)
	}
	if kinds := graphNodeKinds(graph); kinds[companiesapi.CompanyGraphNodeKindContact] != 0 {
		t.Errorf("contact nodes = %d without the contact grant, want 0", kinds[companiesapi.CompanyGraphNodeKindContact])
	}
	if edges := graphEdgeKinds(graph); edges[companiesapi.CompanyGraphEdgeKindDealStakeholder] != 0 {
		t.Error("a stakeholder edge was drawn without the contact grant — an edge names two records")
	}
	for _, want := range []companiesapi.CompanyGraphGroupsOmitted{"contacts", "signal_route"} {
		if !slices.Contains(graph.GroupsOmitted, want) {
			t.Errorf("groups_omitted = %v, want it to name %q", graph.GroupsOmitted, want)
		}
	}
	// The deal is still drawn: losing one grant narrows the card, it does not
	// blank it.
	if !graphHasNode(graph, deal) {
		t.Error("the open deal is missing for a caller who holds the deal grant")
	}

	// Without the deal grant: no deals, no stakeholder edges, contacts intact.
	noDeals := e.As(e.Rep1, []ids.UUID{e.Team1}, company360NoDealPerms)
	graph, err = svc.Graph(noDeals, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph without the deal grant: %v", err)
	}
	if graphHasNode(graph, deal) {
		t.Error("a deal was drawn for a caller who cannot read deals")
	}
	if !slices.Contains(graph.GroupsOmitted, "deals") {
		t.Errorf("groups_omitted = %v, want it to name deals", graph.GroupsOmitted)
	}
	if !graphHasNode(graph, employee) {
		t.Error("the contact is missing for a caller who holds the contact grant")
	}
}

// TestCompanyGraphPrunesNodesToTheCallersReadScope: the grant says which
// KINDS a caller may see, the per-row read gate says which ROWS. Contacts and
// accounts can be capture-private to another user; deals are readable by every
// seat. Every node kind is checked, because one unscoped arm is a side channel
// for the whole class.
func TestCompanyGraphPrunesNodesToTheCallersReadScope(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	mine := e.SeedContact(t, "My Contact", &e.Rep1)
	theirs := e.SeedContact(t, "Their Private Contact", &e.Rep3)
	e.MakeCapturePrivate(t, "contact", theirs, e.Rep3)
	employ(t, e, mine, company, "cto")
	employ(t, e, theirs, company, "cfo")

	myDeal := e.SeedDeal(t, "My Renewal", pipeline, stage, &e.Rep1)
	theirDeal := e.SeedDeal(t, "Their Renewal", pipeline, stage, &e.Rep3)
	for _, deal := range []ids.UUID{myDeal, theirDeal} {
		e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company)
	}

	myPartner := e.SeedCompany(t, "My Partner", &e.Rep1)
	theirPartner := e.SeedCompany(t, "Their Private Partner", &e.Rep3)
	e.MakeCapturePrivate(t, "company", theirPartner, e.Rep3)
	for _, partner := range []ids.UUID{myPartner, theirPartner} {
		e.WsExec(t, `INSERT INTO relationship (kind, company_id, counterparty_company_id, source, captured_by)
			VALUES ('referred_by', $1, $2, 'manual', 'human:x')`, partner, company)
	}

	// A seat on the caller's own deal held by a contact they cannot read: the
	// deal is visible, the contact is not, so the edge must not appear.
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'blocker', 'manual', 'human:x')`, theirs, myDeal)

	graph, err := svc.Graph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	// The other team's deal is drawn too: deals carry no capture privacy and
	// are readable across teams.
	for _, want := range []ids.UUID{mine, myDeal, theirDeal, myPartner} {
		if !graphHasNode(graph, want) {
			t.Errorf("node %v is missing — the caller may read it", want)
		}
	}
	for _, forbidden := range []ids.UUID{theirs, theirPartner} {
		if graphHasNode(graph, forbidden) {
			t.Errorf("node %v was drawn — it is capture-private to another user", forbidden)
		}
	}
	if edges := graphEdgeKinds(graph); edges[companiesapi.CompanyGraphEdgeKindDealStakeholder] != 0 {
		t.Error("a stakeholder edge was drawn for a capture-private contact the caller cannot read")
	}
	// referred_by is recorded on the PARTNER's row, so the edge starts there.
	// Counted as well as checked: a loop that only judges the edges it finds
	// passes just as happily when the edge went missing altogether.
	referrals := 0
	for _, edge := range graph.Edges {
		if edge.Kind != companiesapi.CompanyGraphEdgeKindReferredBy {
			continue
		}
		referrals++
		if ids.UUID(edge.From) != myPartner || ids.UUID(edge.To) != company {
			t.Errorf("referred_by edge runs %v -> %v, want %v -> %v", edge.From, edge.To, myPartner, company)
		}
	}
	if referrals != 1 {
		t.Errorf("referred_by edges = %d, want exactly 1 — the readable partner and only it", referrals)
	}
}

// TestCompanyGraphHidesACapturePrivateAccount: the root read is the whole
// graph's gate, and a capture-private account must be indistinguishable from a
// nonexistent one.
func TestCompanyGraphHidesACapturePrivateAccount(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	theirsRaw := e.SeedCompany(t, "Other Rep's Private Account", &e.Rep3)
	e.MakeCapturePrivate(t, "company", theirsRaw, e.Rep3)
	theirs := ids.From[ids.CompanyKind](theirsRaw)

	_, err := svc.Graph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms), theirs)
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("graph on a capture-private account → %v, want ErrNotFound (existence-hiding)", err)
	}
	mine := ids.From[ids.CompanyKind](e.SeedCompany(t, "My Account", &e.Rep1))
	if _, err := svc.Graph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms), mine); err != nil {
		t.Errorf("graph on the caller's own account: %v", err)
	}
}

// TestCompanyGraphSignalRouteNamesTheWarmRoomsContact is the no-drift
// claim, taken against real rows: the card marks the same contact
// GET /signals/{id}/intro-path would route through, and cites the signal.
func TestCompanyGraphSignalRouteNamesTheWarmRoomsContact(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	cold := e.SeedContact(t, "Cold Contact", &e.Rep1)
	warm := e.SeedContact(t, "Warm Contact", &e.Rep1)
	employ(t, e, cold, company, "cfo")
	employ(t, e, warm, company, "cto")
	// Only the warm contact has qualifying interactions inside the §4 window,
	// so the ranking has one answer rather than a tie. Their inbound
	// mail names them as its sender, as capture does: recency counts from the
	// contact's own part.
	for _, direction := range []string{"inbound", "outbound"} {
		activity := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
			VALUES ($1, 'email', 'terms', '2026-05-30T09:00:00Z', '`+direction+`', 'manual', 'human:x')`)
		recordfixture.LinkActivity(t, owner, activity, "contact", warm)
		if direction == "inbound" {
			recordfixture.LinkActivitySender(t, owner, activity, warm)
		}
	}
	signal := seedOpenSignal(t, owner, company)

	graph, err := svc.Graph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	if graph.SignalRoute == nil {
		t.Fatal("no signal route for an open resolved signal with a measured contact")
	}
	if ids.UUID(graph.SignalRoute.ContactId) != warm {
		t.Errorf("signal route routes through %v, want the strongest contact %v", graph.SignalRoute.ContactId, warm)
	}
	if ids.UUID(graph.SignalRoute.SignalId) != signal {
		t.Errorf("signal route cites signal %v, want %v", graph.SignalRoute.SignalId, signal)
	}
	marked := 0
	for _, node := range graph.Nodes {
		if node.OnSignalRoute != nil && *node.OnSignalRoute {
			marked++
			if ids.UUID(node.Id) != warm {
				t.Errorf("marked node %v as the route in, want %v", node.Id, warm)
			}
		}
	}
	if marked != 1 {
		t.Errorf("%d nodes carry signal_route, want exactly 1", marked)
	}

	// A caller without the signal grant gets the same contacts and no path,
	// named as withheld — advice absent is not advice that does not exist.
	blind := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	graph, err = svc.Graph(blind, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph without the signal grant: %v", err)
	}
	if graph.SignalRoute != nil {
		t.Errorf("signal route %+v served without the signal grant", *graph.SignalRoute)
	}
	if !slices.Contains(graph.GroupsOmitted, "signal_route") {
		t.Errorf("groups_omitted = %v, want it to name signal_route", graph.GroupsOmitted)
	}
	if !graphHasNode(graph, warm) {
		t.Error("the contact is missing for a caller who holds the contact grant")
	}
}

// TestCompanyGraphCitesACompanySubjectSignal: a signal created
// directly ABOUT the account carries the subject pair and no resolved_company_id at
// all, so a card that only looked at resolved_company_id would never cite one. The
// predicate comes from the signals module (signals.OfCompanyWhere), which
// is what keeps this card and GET /signals agreeing about what belongs to an
// account.
func TestCompanyGraphCitesACompanySubjectSignal(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	contact := e.SeedContact(t, "Warm Contact", &e.Rep1)
	employ(t, e, contact, company, "cto")
	activity := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
		VALUES ($1, 'email', 'terms', '2026-05-30T09:00:00Z', 'inbound', 'manual', 'human:x')`)
	recordfixture.LinkActivity(t, owner, activity, "contact", contact)
	signal := seedCompanySubjectSignal(t, owner, company)

	graph, err := svc.Graph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms),
		ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	if graph.SignalRoute == nil {
		t.Fatal("no signal route for a signal created about the account itself")
	}
	if ids.UUID(graph.SignalRoute.SignalId) != signal {
		t.Errorf("signal route cites signal %v, want the company-subject signal %v",
			graph.SignalRoute.SignalId, signal)
	}
}

// TestCompanyGraphReportsNoSignalRouteWithoutAnOpenSignal: the ranking is
// available whenever the account has contacts, so the absence has to come from
// the signal, not from the contacts.
func TestCompanyGraphReportsNoSignalRouteWithoutAnOpenSignal(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	contact := e.SeedContact(t, "Warm Contact", &e.Rep1)
	employ(t, e, contact, company, "cto")
	activity := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
		VALUES ($1, 'email', 'terms', '2026-05-30T09:00:00Z', 'inbound', 'manual', 'human:x')`)
	recordfixture.LinkActivity(t, owner, activity, "contact", contact)

	graph, err := svc.Graph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphRepPerms), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	if graph.SignalRoute != nil {
		t.Errorf("signal route %+v reported for an account with no open signal", *graph.SignalRoute)
	}
	if slices.Contains(graph.GroupsOmitted, "signal_route") {
		t.Error("groups_omitted names signal_route for a caller who HAS the signal grant — nothing was withheld")
	}
	if !graphHasNode(graph, contact) {
		t.Error("the contact is missing")
	}
}
