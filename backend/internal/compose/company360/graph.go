// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The connections card. What it is and why it is a second read is in doc.go;
// this file is the one-hop rule and the assembly that enforces it.
//
// One hop means one edge from the account. A contact's other employers, a
// deal's other accounts and a partner's own partners are NOT walked: the
// second hop is a different read with a different cost, and a card that
// sometimes went two hops would have no honest cap.
//
// The layout is the browser's work, never the server's — this returns the set,
// not a picture.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// The group names, spelled once. They are the contract's groups_omitted
// vocabulary and the keys the assembly reasons about, so a rename cannot
// leave the two halves disagreeing.
//
// There is no group for the parent, child and partner companies: they
// need no grant beyond the company read the whole endpoint demands, so
// they are row-scope pruned like every other node and can never be withheld
// wholesale. A value nothing can ever emit would be vocabulary a client had
// to handle and would never see.
const (
	graphGroupContacts    = companiesapi.CompanyGraphGroupsOmitted("contacts")
	graphGroupDeals       = companiesapi.CompanyGraphGroupsOmitted("deals")
	graphGroupSignalRoute = companiesapi.CompanyGraphGroupsOmitted("signal_route")
	graphGroupOurSide     = companiesapi.CompanyGraphGroupsOmitted("our_side")
)

// How many nodes of each capped group one graph carries. The card is a
// picture a rep reads at a glance, so the caps are what fits one; the
// endpoints that own each collection serve the whole list.
//
// Stakeholder contacts have no cap of their own: they arrive with the deals
// already capped above, so the deal cap bounds them.
// graphUserCap counts USERS, not edges: one teammate can have emailed five of
// the account's contacts, and a row budget would let them fill it while the
// nine other colleagues who touched the account went undrawn. It is chosen in
// SQL for the same reason graphCompanyCap is.
const (
	graphContactCap = 15
	graphDealCap    = 10
	graphCompanyCap = 10
	graphUserCap    = 10
)

// graphScanCap bounds the ONE read whose display order this code cannot push
// into SQL: contacts are ordered by the §4 score, which is resolved after the
// rows come back, so their slice cannot be a top-N LIMIT.
//
// What the cap bounds is the rows RETURNED and the work done per row — the §4
// fold in contacts.StrengthForContacts, which joins activity and activity_link per
// contact, and every node this package then builds. Both used to grow with the
// account.
//
// It does NOT bound the count: the headcount rides the same statement (see
// readEmployment for why it must), and counting means reading one account's
// employment rows through idx_rel_company_contacts. That cost is deliberate. An exact
// dropped_count is the contract's promise — a truncated graph reporting no
// count reads as the whole neighbourhood — and one index range scan per account
// is what keeping it exact costs.
//
// On an account past the bound the card shows the strongest of the first
// graphScanCap contacts by id rather than of all of them, which the contract
// states; at 500 against a display cap of 15 that is an account nobody has.
//
// The other two groups need no such bound. Deals are ordered in SQL, and the
// related companies are capped in SQL by COMPANY — a row bound there would
// let one company's many partner edges starve the others.
const graphScanCap = 500

// Graph reads the account's one-hop connections inside ONE workspace
// transaction. The company read is mandatory and its refusal is the
// whole read's refusal; every other group is attempted, and a group refused
// for lack of a grant is omitted and named rather than returned empty.
func (s *Service) Graph(ctx context.Context, companyID ids.CompanyID) (companiesapi.CompanyGraph, error) {
	// The account admission its siblings state. The per-group grants below are
	// a different question — which parts of the card this caller may see — and
	// answering those without first asking whether the account is readable at
	// all would draw a graph around a company they cannot open.
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return companiesapi.CompanyGraph{}, err
	}
	now := s.now().UTC()
	out := companiesapi.CompanyGraph{
		AsOf:          now,
		RootId:        openapi_types.UUID(companyID.UUID),
		Nodes:         []companiesapi.CompanyGraphNode{},
		Edges:         []companiesapi.CompanyGraphEdge{},
		GroupsOmitted: []companiesapi.CompanyGraphGroupsOmitted{},
	}
	// The custom-field catalog is read above the transaction, not inside it:
	// it opens one of its own, and this walk holds the only connection its
	// groups have for as long as it runs.
	active, err := s.contacts.ActiveCompanyColumns(ctx)
	if err != nil {
		return companiesapi.CompanyGraph{}, err
	}
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		company, err := s.contacts.GetCompanyTx(ctx, tx, companyID, storekit.LiveOnly, active)
		if err != nil {
			return err
		}
		g := &graphAssembly{
			ctx: ctx, tx: tx, companyID: companyID, now: now, out: &out,
			nodeIndex: map[ids.UUID]int{},
			strengths: map[ids.ContactID]contacts.RelationshipStrength{},
		}
		g.addNode(companiesapi.CompanyGraphNode{
			Id:      openapi_types.UUID(companyID.UUID),
			Kind:    companiesapi.CompanyGraphNodeKindCompany,
			Label:   company.DisplayName,
			Root:    true,
			LogoUrl: company.LogoUrl,
		})
		return g.build()
	})
	if err != nil {
		return companiesapi.CompanyGraph{}, err
	}
	return out, nil
}

// graphAssembly is one graph's working state.
//
// It reads in two passes on purpose. Every contact the graph touches is
// scored in ONE batch, and the score decides both the contact order and
// which contact the warm-intro path routes through — so every contact edge
// has to be known before any of them can be placed. Scoring per group would
// mean two passes over the same §4 inputs and a route-in ranking taken over
// a subset of the candidates the warm room ranks over, which is exactly how
// the card would come to name a different contact than the warm room.
type graphAssembly struct {
	ctx       context.Context
	tx        pgx.Tx
	companyID ids.CompanyID
	now       time.Time
	out       *companiesapi.CompanyGraph

	// nodeIndex maps a record id to its position in out.Nodes, so a contact
	// who is both an employee and a stakeholder is one node with two edges.
	nodeIndex map[ids.UUID]int

	employees []graphContactEdge
	openDeals []graphDeal
	seats     []graphSeat
	routeIn   []signals.RouteInEdge
	signalID  *ids.UUID
	strengths map[ids.ContactID]contacts.RelationshipStrength

	// Our side of the account: who owns it, and which colleagues have actually
	// been in contact with its contacts.
	accountOwner *graphUser
	ourSide      []ourSideEdge

	// The true size of each capped group, counted over the same predicate the
	// read used. dropped_count is derived from these rather than from the rows
	// in hand, so a read bounded by graphScanCap still reports the whole
	// remainder instead of only the part it happened to fetch.
	employeeTotal int
	openDealTotal int
	relatedTotal  int
	// ourSideTotal counts the colleagues WITH RECORDED CONTACT only. The
	// account owner is read separately and is never capped, so counting them
	// here would let dropped_count fall below zero once the owner is drawn.
	ourSideTotal int
}

// graphContactEdge is one employment edge: who, and what they do here.
type graphContactEdge struct {
	contactID ids.ContactID
	fullName  string
	title     *string
	role      *string
}

// graphDeal is one open deal of the account. The size it is ordered by stays
// in SQL: the card draws a name and a stage, and a figure read into Go here
// would be one the mask has no say over.
type graphDeal struct {
	dealID    ids.UUID
	name      string
	stageName *string
}

// graphSeat is one stakeholder seat: a contact on one of the account's deals.
type graphSeat struct {
	dealID  ids.UUID
	contact graphContactEdge
	role    *string
}

// graphUser is one member of THIS workspace — someone on our side of the
// account, carrying only the name a colleague is recognized by.
type graphUser struct {
	userID      ids.UUID
	displayName string
}

// ourSideEdge is one colleague's recorded contact with one of the account's
// contacts: who on our side, and whom they were in touch with.
type ourSideEdge struct {
	user      graphUser
	contactID ids.UUID
	// strength is this colleague's own relationship with this contact
	// (PO-F-3b), computed at read from the projection's exact counts. It is
	// per (colleague, contact) and NOT the contact's workspace-wide score:
	// the card shows both, and conflating them would tell a rep that a
	// colleague they have never met is their warmest route in.
	strength relstrength.Score
}

// build reads the account's own groups, scores the contacts once, places them,
// and only then reads our side of the account against the contacts it placed.
//
// Every gate is asked inside the read it belongs to, so the order below decides
// which group is NAMED first in groups_omitted and which rows our side is
// correlated against — never what a caller is allowed to see. The related
// companies are read outside the group loop, because they have no grant of
// their own to be refused for.
func (g *graphAssembly) build() error {
	for _, group := range []struct {
		name companiesapi.CompanyGraphGroupsOmitted
		read func() error
	}{
		{graphGroupContacts, g.readEmployment},
		{graphGroupDeals, g.readOpenDeals},
		{graphGroupSignalRoute, g.readRouteIn},
	} {
		if err := g.group(group.name, group.read); err != nil {
			return err
		}
	}
	related, err := g.readRelatedCompanies()
	if err != nil {
		return err
	}
	if err := g.scoreContacts(); err != nil {
		return err
	}
	g.placeContacts()
	g.placeDeals()
	g.placeRelated(related)
	// Our side reads LAST, after the contact nodes exist. Its user cap picks
	// distinct colleagues in SQL, so the set it picks over has to be final: run
	// against the contacts merely READ, the cap could spend a slot on a
	// colleague whose only contact the contact cap then dropped, and
	// placeOurSide would discard them again — leaving our_side and its
	// dropped_count describing contacts the graph does not show.
	if err := g.group(graphGroupOurSide, g.readOurSide); err != nil {
		return err
	}
	g.placeOurSide()
	// Peer edges after every node is final, because they are drawn only
	// between already-shown contacts — an edge is never the reason a node
	// exists, so the caps above stay the sole deciders of who is in the
	// picture.
	if err := g.placePeerEdges(); err != nil {
		return err
	}
	g.markSignalRoute()
	return nil
}

// group runs one group's read and NAMES it as omitted when the caller's grants
// refuse it. Any other error fails the whole graph, because a group that broke
// for a real reason must never be reported as one the caller may not see.
//
// The refusal is only ever reported here. No read decides its own gate from
// whether another group was refused — each asks auth.Require itself — so this
// records an outcome rather than holding state the reads consult.
func (g *graphAssembly) group(name companiesapi.CompanyGraphGroupsOmitted, read func() error) error {
	err := read()
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		g.out.GroupsOmitted = append(g.out.GroupsOmitted, name)
		return nil
	}
	return err
}
