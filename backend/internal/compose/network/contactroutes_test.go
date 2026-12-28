// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package network

import (
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
)

// The list and the single recommendation are one ranking. If they can diverge,
// the card recommends one colleague and lists a different one first — and the
// reader has no way to tell which is the product's actual advice.
func TestTheRecommendationIsTheHeadOfTheList(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	graph := graphWith(
		[]contactsapi.ContactGraphNode{
			colleague(1, "Thin but direct", contactsapi.ContactGraphNodeGroupDirect),
			colleague(2, "Busy Ben", contactsapi.ContactGraphNodeGroupAccount),
			contactNode(3, "Their colleague"),
		},
		[]contactsapi.ContactGraphEdge{
			{
				From: userNodeID(uuidFor(1)), To: anchor,
				Interactions90d: 2, Inbound90d: new(1), Outbound90d: new(1), LastAt: daysBefore(20),
			},
			{
				From: userNodeID(uuidFor(2)), To: contactNodeID(uuidFor(3)),
				Interactions90d: 40, Inbound90d: new(20), Outbound90d: new(20), LastAt: daysBefore(1),
			},
		})

	routes := chooseRoutes(graph, graphNow, time.UTC)
	route := chooseRoute(routes)
	if len(routes) != 2 {
		t.Fatalf("two askable routes produced %d candidates", len(routes))
	}
	if route == nil {
		t.Fatal("candidates were found and nothing was recommended")
	}
	if routes[0].ViaDisplayName != route.ViaDisplayName {
		t.Errorf("the list leads with %q and the card recommends %q",
			routes[0].ViaDisplayName, route.ViaDisplayName)
	}
}

// Two of their contacts talking to each other is a fact about the account, not a
// way into it: there is nobody on our side of that edge to ask. Before this
// rule the chooser walked such an edge and then returned NO route at all,
// which read on screen as "nobody here can reach them".
func TestAContactToContactEdgeIsNeverARoute(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	graph := graphWith(
		[]contactsapi.ContactGraphNode{
			contactNode(3, "Their colleague"),
			contactNode(4, "Their other colleague"),
			colleague(1, "Our quiet rep", contactsapi.ContactGraphNodeGroupDirect),
		},
		[]contactsapi.ContactGraphEdge{
			// Loud, recent, and entirely on their side of the wall.
			{
				From: contactNodeID(uuidFor(4)), To: contactNodeID(uuidFor(3)),
				Interactions90d: 90, Inbound90d: new(45), Outbound90d: new(45), LastAt: daysBefore(1),
			},
			{
				From: userNodeID(uuidFor(1)), To: anchor,
				Interactions90d: 3, Inbound90d: new(1), Outbound90d: new(2), LastAt: daysBefore(30),
			},
		})

	routes := chooseRoutes(graph, graphNow, time.UTC)
	if len(routes) != 1 {
		t.Fatalf("expected only the colleague's route, got %d", len(routes))
	}
	if routes[0].ViaDisplayName != "Our quiet rep" {
		t.Errorf("route goes via %q; a pair of their own contacts is not a door",
			routes[0].ViaDisplayName)
	}
	if route := chooseRoute(routes); route == nil {
		t.Error("a usable direct route existed and the card recommended nothing")
	}
}

// A route names the parts a write needs. Parsing the id back apart would make
// a display string load-bearing.
func TestARouteIdSaysWhichKindItIs(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	graph := graphWith(
		[]contactsapi.ContactGraphNode{
			colleague(1, "Direct Dana", contactsapi.ContactGraphNodeGroupDirect),
			colleague(2, "Busy Ben", contactsapi.ContactGraphNodeGroupAccount),
			contactNode(3, "Their colleague"),
		},
		[]contactsapi.ContactGraphEdge{
			{
				From: userNodeID(uuidFor(1)), To: anchor,
				Interactions90d: 8, Inbound90d: new(4), Outbound90d: new(4), LastAt: daysBefore(2),
			},
			{
				From: userNodeID(uuidFor(2)), To: contactNodeID(uuidFor(3)),
				Interactions90d: 4, Inbound90d: new(2), Outbound90d: new(2), LastAt: daysBefore(6),
			},
		})

	routes := chooseRoutes(graph, graphNow, time.UTC)
	if len(routes) != 2 {
		t.Fatalf("expected both routes, got %d", len(routes))
	}
	direct, indirect := routes[0], routes[1]
	if direct.RouteType != contactsapi.ContactGraphRouteTypeContactGraphRouteTypeDirect {
		t.Errorf("the direct route is typed %q", direct.RouteType)
	}
	if direct.ThroughContactId != nil {
		t.Error("a direct route named an intermediary")
	}
	if indirect.RouteType != contactsapi.ContactGraphRouteTypeContactGraphRouteTypeThroughContact {
		t.Errorf("the indirect route is typed %q", indirect.RouteType)
	}
	if indirect.ThroughContactId == nil {
		t.Fatal("an indirect route did not say who it goes through")
	}
	if indirect.ThroughDisplayName == nil || *indirect.ThroughDisplayName != "Their colleague" {
		t.Error("the indirect route did not name the intermediary a reader has to recognise")
	}
}

// Correspondence is disclosable as counts where the messages themselves are
// not. An indirect route carries the numbers and no rows — the same rule the
// edge itself obeys.
func TestOnlyADirectRouteCarriesReceipts(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	receipts := []contactsapi.ContactGraphReceipt{{Subject: new("Retrofit review")}}
	graph := graphWith(
		[]contactsapi.ContactGraphNode{
			colleague(1, "Direct Dana", contactsapi.ContactGraphNodeGroupDirect),
			colleague(2, "Busy Ben", contactsapi.ContactGraphNodeGroupAccount),
			contactNode(3, "Their colleague"),
		},
		[]contactsapi.ContactGraphEdge{
			{
				From: userNodeID(uuidFor(1)), To: anchor, Receipts: &receipts,
				Interactions90d: 8, Inbound90d: new(4), Outbound90d: new(4), LastAt: daysBefore(2),
			},
			{
				From: userNodeID(uuidFor(2)), To: contactNodeID(uuidFor(3)), Receipts: &receipts,
				Interactions90d: 4, Inbound90d: new(2), Outbound90d: new(2), LastAt: daysBefore(6),
			},
		})

	routes := chooseRoutes(graph, graphNow, time.UTC)
	if routes[0].Receipts == nil || len(*routes[0].Receipts) != 1 {
		t.Error("the direct route dropped the proof behind it")
	}
	if routes[1].Receipts != nil {
		t.Error("an indirect route disclosed correspondence it only has counts for")
	}
}

// The facts cross the wire; the sentence is the client's to write, because
// this server speaks English and the product speaks three languages.
func TestEvidenceCrossesTheWireAsFactsNotProse(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	graph := graphWith(
		[]contactsapi.ContactGraphNode{
			colleague(1, "Direct Dana", contactsapi.ContactGraphNodeGroupDirect),
		},
		[]contactsapi.ContactGraphEdge{{
			From: userNodeID(uuidFor(1)), To: anchor,
			Interactions90d: 6, Inbound90d: new(3), Outbound90d: new(3), LastAt: daysBefore(2),
		}})

	routes := chooseRoutes(graph, graphNow, time.UTC)
	ev := routes[0].Evidence
	if !ev.TwoWay {
		t.Error("three in and three out did not read as two-way")
	}
	if ev.Interactions90d != 6 {
		t.Errorf("the window count arrived as %d", ev.Interactions90d)
	}
	if ev.DaysSinceLast == nil || *ev.DaysSinceLast != 2 {
		t.Error("the client would have to re-derive today from a timestamp")
	}
}

// A relationship that answers beats one that only sends, whatever the volume.
// The list has to agree with the recommendation on this, not just the head.
func TestAnExchangeOutranksAOneSidedRelationshipInTheList(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	graph := graphWith(
		[]contactsapi.ContactGraphNode{
			colleague(1, "Talks at them", contactsapi.ContactGraphNodeGroupDirect),
			colleague(2, "Actually converses", contactsapi.ContactGraphNodeGroupDirect),
		},
		[]contactsapi.ContactGraphEdge{
			{
				From: userNodeID(uuidFor(1)), To: anchor,
				Interactions90d: 30, Inbound90d: new(0), Outbound90d: new(30), LastAt: daysBefore(1),
			},
			{
				From: userNodeID(uuidFor(2)), To: anchor,
				Interactions90d: 6, Inbound90d: new(3), Outbound90d: new(3), LastAt: daysBefore(3),
			},
		})

	routes := chooseRoutes(graph, graphNow, time.UTC)
	if routes[0].ViaDisplayName != "Actually converses" {
		t.Errorf("the list leads with %q; thirty unanswered sends are not a relationship",
			routes[0].ViaDisplayName)
	}
}

// Nothing has been asked for until the introductions module says so. Until
// that seam is bound, offering every route is the honest answer — the opposite
// default would grey out doors that are in fact open.
func TestEveryRouteIsOfferableBeforeAnythingHasBeenAsked(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	graph := graphWith(
		[]contactsapi.ContactGraphNode{
			colleague(1, "Direct Dana", contactsapi.ContactGraphNodeGroupDirect),
		},
		[]contactsapi.ContactGraphEdge{{
			From: userNodeID(uuidFor(1)), To: anchor,
			Interactions90d: 6, Inbound90d: new(3), Outbound90d: new(3), LastAt: daysBefore(2),
		}})

	routes := chooseRoutes(graph, graphNow, time.UTC)
	if routes[0].Availability != contactsapi.ContactGraphRouteAvailabilityAvailable {
		t.Errorf("a route nobody has asked about reads as %q", routes[0].Availability)
	}
}

// Past a handful nobody is choosing a route, they are reading a company chart —
// and the tail is always the coldest.
func TestTheListStopsAtTheCap(t *testing.T) {
	anchor := contactNodeID(uuidFor(9))
	nodes := []contactsapi.ContactGraphNode{}
	edges := []contactsapi.ContactGraphEdge{}
	for i := range byte(routeCandidateCap + 3) {
		nodes = append(nodes, colleague(i+10, "Colleague", contactsapi.ContactGraphNodeGroupDirect))
		edges = append(edges, contactsapi.ContactGraphEdge{
			From: userNodeID(uuidFor(i + 10)), To: anchor,
			Interactions90d: int(i) + 1, Inbound90d: new(1), Outbound90d: new(1), LastAt: daysBefore(2),
		})
	}

	if got := len(chooseRoutes(graphWith(nodes, edges), graphNow, time.UTC)); got != routeCandidateCap {
		t.Errorf("the list offered %d routes; the cap is %d", got, routeCandidateCap)
	}
}

// A route whose last exchange names only a date counts its days from that
// date. Its noon-UTC anchor is already the next day at UTC+14.
func TestARouteCountsDaysFromADateOnlyLastExchange(t *testing.T) {
	kiritimati, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatal(err)
	}
	stored := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	now := time.Date(2026, 11, 25, 10, 30, 0, 0, time.UTC)
	for precision, want := range map[commonapi.OccurredPrecision]int{
		commonapi.OccurredPrecisionOccurredPrecisionDay:     6,
		commonapi.OccurredPrecisionOccurredPrecisionInstant: 5,
	} {
		edge := contactsapi.ContactGraphEdge{LastAt: &stored, LastPrecision: &precision}
		got := evidenceOf(&edge, now, kiritimati)
		if got.DaysSinceLast == nil || *got.DaysSinceLast != want {
			t.Errorf("a %s last exchange reads %v days ago, want %d", precision, got.DaysSinceLast, want)
		}
		if got.LastPrecision == nil || *got.LastPrecision != precision {
			t.Errorf("the route evidence dropped the %s precision: %v", precision, got.LastPrecision)
		}
	}
}
